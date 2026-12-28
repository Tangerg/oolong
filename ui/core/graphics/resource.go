package graphics

import (
	"errors"
	"image"
	"sync"
	"sync/atomic"

	"github.com/Tangerg/oolong/ui/core/grid"
)

var (
	ErrForeignImage   = errors.New("graphics: image belongs to another owner")
	ErrImageReleased  = errors.New("graphics: image is no longer live")
	ErrImageReleasing = errors.New("graphics: image release is in progress")
)

// ImageOwner keeps the images transmitted to one terminal. The zero value is ready. An
// ImageOwner must not be copied after first use.
type ImageOwner struct {
	ledger atomic.Pointer[imageLedger]
}

// imageLedger must never point back to the session that embeds ImageOwner: resources
// can outlive that session and would keep it alive.
type imageLedger struct {
	mu     sync.Mutex
	target grid.NativeTarget
	live   map[uint32]*imageRecord
}

// imageRecord is guarded by the lock of its ledger.
type imageRecord struct {
	ledger *imageLedger
	wire   Image
	state  imageState
}

type imageState uint8

const (
	imageLive imageState = iota
	imageReleasing
	imageRevokedDuringRelease
)

// Resource is one transmission of an image. Copies share its lifetime. The zero value
// is no image.
type Resource struct{ record *imageRecord }

// NativeTarget identifies the terminal on which these images can be placed.
func (o *ImageOwner) NativeTarget() grid.NativeTarget {
	return o.ensureLedger().target
}

func (o *ImageOwner) ensureLedger() *imageLedger {
	if ledger := o.ledger.Load(); ledger != nil {
		return ledger
	}
	ledger := &imageLedger{target: grid.NewNativeTarget()}
	if o.ledger.CompareAndSwap(nil, ledger) {
		return ledger
	}
	return o.ledger.Load()
}

func (o *ImageOwner) Contains(id uint32) bool {
	ledger := o.ledger.Load()
	if ledger == nil {
		return false
	}
	ledger.mu.Lock()
	defer ledger.mu.Unlock()
	_, found := ledger.live[id]
	return found
}

// Bind records a successful transmission. It panics for a zero ID and for one that is
// still bound.
func (o *ImageOwner) Bind(wire Image) Resource {
	ledger := o.ensureLedger()
	ledger.mu.Lock()
	defer ledger.mu.Unlock()
	if wire.ID == 0 || ledger.live[wire.ID] != nil {
		panic("graphics: image ID must be nonzero and unbound")
	}
	if ledger.live == nil {
		ledger.live = make(map[uint32]*imageRecord)
	}
	r := &imageRecord{ledger: ledger, wire: wire}
	ledger.live[wire.ID] = r
	return Resource{record: r}
}

// Release passes the image to send, which queues its deletion. If send fails, the image
// stays and can be released again. If send panics, it is gone, because the deletion may
// have been queued.
func (o *ImageOwner) Release(r Resource, send func(Image) error) error {
	if send == nil {
		return errors.New("graphics: image release requires transport admission")
	}
	record := r.record
	ledger := o.ledger.Load()
	if record == nil || record.ledger != ledger {
		return ErrForeignImage
	}
	ledger.mu.Lock()
	if err := record.availableLocked(); err != nil {
		ledger.mu.Unlock()
		return err
	}
	record.state = imageReleasing
	ledger.mu.Unlock()
	refused := false
	defer func() {
		ledger.mu.Lock()
		defer ledger.mu.Unlock()
		if refused && record.state == imageReleasing {
			record.state = imageLive
			return
		}
		delete(ledger.live, record.wire.ID)
	}()
	err := send(record.wire)
	refused = err != nil
	return err
}

// ReleaseAll releases every image bound at the time of the call. It stops at the first
// failure and keeps the rest.
func (o *ImageOwner) ReleaseAll(send func(Image) error) error {
	ledger := o.ledger.Load()
	if ledger == nil {
		return nil
	}
	ledger.mu.Lock()
	resources := make([]Resource, 0, len(ledger.live))
	for _, record := range ledger.live {
		resources = append(resources, Resource{record: record})
	}
	ledger.mu.Unlock()
	for _, resource := range resources {
		if err := o.Release(resource, send); err != nil {
			return err
		}
	}
	return nil
}

// RevokeAll retires every image because the terminal is gone. An ID whose deletion is
// still inside send stays reserved until send returns, or that deletion could hit a new
// image.
func (o *ImageOwner) RevokeAll() {
	ledger := o.ledger.Load()
	if ledger == nil {
		return
	}
	ledger.mu.Lock()
	defer ledger.mu.Unlock()
	for id, record := range ledger.live {
		if record.state == imageLive {
			delete(ledger.live, id)
		} else {
			record.state = imageRevokedDuringRelease
		}
	}
	if len(ledger.live) == 0 {
		ledger.live = nil
	}
}

// ID is the wire ID. Other terminals use the same numbers.
func (r Resource) ID() uint32 {
	if r.record == nil {
		return 0
	}
	return r.record.wire.ID
}

// Size is in pixels.
func (r Resource) Size() image.Point {
	if r.record == nil {
		return image.Point{}
	}
	return r.record.wire.Size
}

func (r Resource) Live() bool { return r.availability() == nil }

func (r Resource) availability() error {
	if r.record == nil {
		return ErrImageReleased
	}
	ledger := r.record.ledger
	ledger.mu.Lock()
	defer ledger.mu.Unlock()
	return r.record.availableLocked()
}

func (r *imageRecord) availableLocked() error {
	if r.ledger.live[r.wire.ID] != r || r.state == imageRevokedDuringRelease {
		return ErrImageReleased
	}
	if r.state == imageReleasing {
		return ErrImageReleasing
	}
	return nil
}

// Placement names a placement of the image. It panics for an empty Resource and for a
// zero ID.
func (r Resource) Placement(id uint32) ResourcePlacement {
	if r.record == nil || id == 0 {
		panic("graphics: placement requires an image and a nonzero ID")
	}
	return ResourcePlacement{resource: r, id: id}
}

type ResourcePlacement struct {
	resource Resource
	id       uint32
	// Source selects pixels of the image, half open. The zero value is the whole image.
	Source image.Rectangle
}

func (p ResourcePlacement) SourceBounds() image.Rectangle {
	return sourceBounds(p.resource.Size(), p.Source)
}

func (p ResourcePlacement) Draw(v grid.View, area image.Rectangle) {
	const placementBits = 32
	id := uint64(p.resource.ID())<<placementBits | uint64(p.id)
	v.Paint(area, id, p)
}

// SamePlacement compares transmissions, because a terminal can reuse a wire ID.
func (p ResourcePlacement) SamePlacement(other grid.Painter) bool {
	q, ok := other.(ResourcePlacement)
	return ok && p == q
}

// CheckTarget fails for a released image and for one of another terminal.
func (p ResourcePlacement) CheckTarget(target grid.NativeTarget) error {
	if err := p.resource.availability(); err != nil {
		return err
	}
	if p.target() != target {
		return grid.ErrForeignPaint
	}
	return nil
}

func (p ResourcePlacement) target() grid.NativeTarget {
	if p.resource.record == nil {
		return grid.NativeTarget{}
	}
	return p.resource.record.ledger.target
}

// Paint fails for a released image.
func (p ResourcePlacement) Paint(context grid.PaintContext) error {
	if err := p.resource.availability(); err != nil {
		return err
	}
	if !p.target().Accepts(context) {
		return grid.ErrForeignPaint
	}
	wire := p.resource.record.wire.Placement(p.id)
	wire.Source = p.Source
	return wire.Paint(context, context.Size(), context.Layer())
}

// Erase does nothing for a released image, whose placements went with it.
func (p ResourcePlacement) Erase(context grid.PaintContext) error {
	if err := p.resource.availability(); err != nil {
		if errors.Is(err, ErrImageReleased) {
			return nil
		}
		return err
	}
	if !p.target().Accepts(context) {
		return grid.ErrForeignPaint
	}
	return p.resource.record.wire.Placement(p.id).Erase(context)
}
