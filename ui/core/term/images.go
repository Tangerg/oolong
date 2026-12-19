package term

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"math"
	"sync"
	"time"

	"github.com/Tangerg/oolong/ui/core/graphics"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
)

var (
	ErrImageNumbersExhausted  = errors.New("term: image request numbers exhausted")
	ErrImageUploadCapacity    = errors.New("term: too many pending image operations")
	ErrImageResponseTimeout   = errors.New("term: image creation was not acknowledged")
	ErrImageCleanupIncomplete = errors.New("term: image cleanup is incomplete")
)

const (
	// Pending deletions retain capacity until the writer accepts them, so
	// an unresponsive terminal cannot admit unbounded further uploads.
	maxImageUploads      = 32
	imageResponseTimeout = 10 * time.Second
)

// Request numbers correlate replies across successive sessions in this process.
// A wrapped number could match a late reply from an earlier session.
var graphicsRequests graphicsRequestSequence

type graphicsRequestSequence struct {
	mu   sync.Mutex
	last uint32
}

func (s *graphicsRequestSequence) next() (uint32, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.last == math.MaxUint32 {
		return 0, ErrImageNumbersExhausted
	}
	s.last++
	return s.last, nil
}

// Result delivery and allocation ownership end independently: cancellation must
// leave a reply correlation until the terminal's allocation can be released.
type imageUpload struct {
	ctx    context.Context //nolint:containedctx // The request owns cancellation eligibility until its asynchronous terminal reply settles.
	until  time.Time
	size   image.Point
	result chan uploadResult
	done   chan struct{}
}

// A cancelled allocation and an explicitly retired resource both reserve their
// physical ID until the ordered writer takes the deletion.
type imageDeletion struct {
	wire graphics.Image
	done chan struct{}
}

type uploadResult struct {
	resource graphics.Resource
	err      error
}

// Transmit waits for the terminal to acknowledge a PNG and returns its live resource.
// Call it from a worker so the UI owner can consume input while the terminal replies.
// The byte limit applies to the whole encoded frame, including each chunk header.
// Cancellation observed before queue admission leaves no pending request.
// After admission it ends the wait and the terminal deletes a late allocation.
// Exhausting the nonzero request numbers returns [ErrImageNumbersExhausted].
func (t *Terminal) Transmit(ctx context.Context, png []byte) (graphics.Resource, error) {
	upload, err := t.startUpload(ctx, png)
	if err != nil {
		return graphics.Resource{}, err
	}
	result := t.waitUpload(ctx, upload)
	return result.resource, result.err
}

func (t *Terminal) startUpload(ctx context.Context, png []byte) (*imageUpload, error) {
	if ctx == nil {
		return nil, errors.New("term: image upload context is required")
	}
	if !t.Graphics().Supports(graphics.Live) {
		return nil, errors.ErrUnsupported
	}
	t.modeMu.Lock()
	defer t.modeMu.Unlock()
	if err := context.Cause(ctx); err != nil {
		return nil, err
	}
	if err := t.imageAdmission(); err != nil {
		return nil, err
	}
	number, err := graphicsRequests.next()
	if err != nil {
		return nil, err
	}
	payload, size, err := graphics.UploadFrame(number, png, t.writer.MaxFrameBytes())
	if errors.Is(err, graphics.ErrFrameTooLarge) {
		return nil, ErrPayloadTooLarge
	}
	if err != nil {
		return nil, err
	}
	// Preparing a frame can take longer than the request's remaining
	// lifetime. Once queued, even a cancelled upload needs a reply.
	if err := context.Cause(ctx); err != nil {
		return nil, err
	}
	if _, err := t.writer.Queue(payload); err != nil {
		return nil, err
	}
	if t.uploads == nil {
		t.uploads = make(map[uint32]*imageUpload)
	}
	upload := &imageUpload{
		ctx: ctx, until: time.Now().Add(imageResponseTimeout), size: size,
		result: make(chan uploadResult, 1), done: make(chan struct{}),
	}
	t.uploads[number] = upload
	return upload, nil
}

func (t *Terminal) imageAdmission() error {
	if t.stopped() {
		return ErrClosed
	}
	select {
	case <-t.readerDone:
		return io.EOF
	default:
	}
	if len(t.uploads)+len(t.deletions) >= maxImageUploads {
		return ErrImageUploadCapacity
	}
	return nil
}

func (t *Terminal) waitUpload(ctx context.Context, upload *imageUpload) uploadResult {
	timer := time.NewTimer(time.Until(upload.until))
	defer timer.Stop()
	var cause error
	for cause == nil {
		advanced := t.writer.advanceSignal()
		if cause = t.writer.Err(); cause != nil {
			break
		}
		select {
		case result := <-upload.result:
			return result
		case <-ctx.Done():
			cause = context.Cause(ctx)
		case <-timer.C:
			cause = ErrImageResponseTimeout
		case <-advanced:
		}
	}
	// A reply may have won before cancellation acquired the lock.
	t.modeMu.Lock()
	upload.settle(graphics.Resource{}, cause)
	t.modeMu.Unlock()
	return <-upload.result
}

func (u *imageUpload) settle(resource graphics.Resource, err error) {
	if u.ctx != nil {
		u.ctx = nil
		u.result <- uploadResult{resource: resource, err: err}
	}
}

func (u *imageUpload) expire() {
	if u.ctx == nil {
		return
	}
	if u.ctx.Err() != nil {
		u.settle(graphics.Resource{}, context.Cause(u.ctx))
	} else if !time.Now().Before(u.until) {
		u.settle(graphics.Resource{}, ErrImageResponseTimeout)
	}
}

// Cancelling a result cannot retire its physical allocation obligation. A late
// acknowledgement must still be deleted while this session owns the terminal.
func (t *Terminal) cancelUploads(cause error) {
	if cause == nil {
		cause = io.EOF
	}
	t.modeMu.Lock()
	defer t.modeMu.Unlock()
	for _, upload := range t.uploads {
		upload.settle(graphics.Resource{}, cause)
	}
}

// Ordinary writer admission must be sealed before this snapshot: no later
// upload may cross the boundary after its outstanding obligations were checked.
// Input stays owned and active until every request has a resource or deletion.
func (t *Terminal) awaitImageCleanup() error {
	t.modeMu.Lock()
	pending := make([]<-chan struct{}, 0, len(t.uploads)+len(t.deletions))
	for _, deletion := range t.deletions {
		pending = append(pending, deletion.done)
	}
	for _, upload := range t.uploads {
		pending = append(pending, upload.done)
	}
	t.modeMu.Unlock()
	if len(pending) == 0 {
		return nil
	}
	grace := time.NewTimer(DrainGrace)
	defer grace.Stop()
	for _, done := range pending {
		select {
		case <-done:
		case <-grace.C:
			return t.imageCleanupError()
		case <-t.stop:
			return ErrClosed
		}
	}
	return nil
}

func (t *Terminal) imageCleanupError() error {
	t.modeMu.Lock()
	pending := len(t.uploads) + len(t.deletions)
	t.modeMu.Unlock()
	if pending == 0 {
		return nil
	}
	return fmt.Errorf("%w: %d pending image operation(s)", ErrImageCleanupIncomplete, pending)
}

func (t *Terminal) retireUpload(number uint32) {
	close(t.uploads[number].done)
	delete(t.uploads, number)
}

func (t *Terminal) revokePendingImages() {
	for id := range t.deletions {
		t.retireDeletion(id)
	}
	for number := range t.uploads {
		t.retireUpload(number)
	}
}

func (t *Terminal) takeImageReply(event input.Event) (bool, error) {
	apc, ok := event.(input.APC)
	if !ok {
		return false, nil
	}
	reply, parseErr := graphics.ParseReply(apc.Body)
	t.modeMu.Lock()
	defer t.modeMu.Unlock()
	upload := t.uploads[reply.Number]
	if upload == nil {
		return false, nil
	}
	upload.expire()
	if parseErr != nil || reply.Placement != 0 {
		upload.settle(graphics.Resource{}, graphics.ErrMalformedReply)
		return true, nil
	}
	if err := reply.Err(); err != nil {
		upload.settle(graphics.Resource{}, err)
		t.retireUpload(reply.Number)
		return true, nil
	}
	return true, t.acceptImage(reply, upload)
}

func (t *Terminal) acceptImage(reply graphics.Reply, upload *imageUpload) error {
	if _, pending := t.deletions[reply.ID]; pending || t.imageOwner.Contains(reply.ID) {
		upload.settle(graphics.Resource{}, graphics.ErrMalformedReply)
		return nil
	}
	wire := graphics.Image{ID: reply.ID, Size: upload.size}
	if upload.ctx != nil {
		upload.settle(t.imageOwner.Bind(wire), nil)
		t.retireUpload(reply.Number)
		return nil
	}

	// Transfer the existing completion signal so a handover already waiting
	// for this upload cannot miss the deletion.
	delete(t.uploads, reply.Number)
	accepted, err := t.tryDeleteImage(wire, true)
	if accepted {
		close(upload.done)
		return nil
	}
	t.retainDeletion(wire, upload.done, err == nil)
	if err != nil {
		return fmt.Errorf("term: release cancelled image: %w", err)
	}
	return nil
}

func (t *Terminal) retainDeletion(wire graphics.Image, done chan struct{}, retry bool) {
	if t.deletions == nil {
		t.deletions = make(map[uint32]imageDeletion)
	}
	t.deletions[wire.ID] = imageDeletion{wire: wire, done: done}
	if len(t.deletions) == 1 && retry {
		go t.retryImageDeletes()
	}
}

func (t *Terminal) retireDeletion(id uint32) {
	close(t.deletions[id].done)
	delete(t.deletions, id)
}

// One worker shares the writer's progress broadcast. The interface loop
// remains the only consumer of Writer.Changes.
func (t *Terminal) retryImageDeletes() {
	for {
		advanced := t.writer.advanceSignal()
		t.modeMu.Lock()
		var blocked <-chan struct{}
		for id, deletion := range t.deletions {
			if accepted, err := t.tryDeleteImage(deletion.wire, true); !accepted {
				if err == nil {
					blocked = deletion.done
				}
				break
			}
			t.retireDeletion(id)
		}
		t.modeMu.Unlock()
		if blocked == nil {
			return
		}
		select {
		case <-advanced:
		case <-blocked:
			return
		}
	}
}

// Graphics is the richest way this terminal will take an image.
//
// An answered direct-transfer probe takes precedence over terminal name hints. A
// session that did not ask — see [Features.Probe] — gets the answer
// [graphics.Detect] derives from its environment alone.
func (t *Terminal) Graphics() graphics.Protocol {
	return t.imageProtocol
}

func (t *Terminal) NativeTarget() grid.NativeTarget { return t.imageOwner.NativeTarget() }

// CellSize can remain unknown because cell counts do not determine pixel
// dimensions. Image fitting must respect the boolean instead of inventing an
// aspect ratio.
func (t *Terminal) CellSize() (image.Point, bool) {
	return cellSize(t.outFD)
}

// ReleaseImage queues deletion of transmitted image data and all its placements.
// The caller must stop drawing the image before releasing it. On success the
// handle is retired, including when the terminal must wait for output capacity.
// Refused admission during handover or closure leaves the handle with the caller.
func (t *Terminal) ReleaseImage(resource graphics.Resource) error {
	t.modeMu.Lock()
	defer t.modeMu.Unlock()
	return t.imageOwner.Release(resource, func(img graphics.Image) error {
		accepted, err := t.tryDeleteImage(img, false)
		if !accepted && err == nil {
			t.retainDeletion(img, make(chan struct{}), true)
		}
		return err
	})
}

func (t *Terminal) tryDeleteImage(img graphics.Image, control bool) (bool, error) {
	var payload bytes.Buffer
	if err := img.Release(&payload); err != nil {
		return false, err
	}
	seq, err := t.writer.tryQueue(payload.Bytes(), control)
	return seq != 0, err
}

// Never delete by ID after the child takes over. Draining between admissions
// keeps cleanup inside the writer's fixed control budget for any image count.
func (t *Terminal) releaseImages() error {
	release := func(img graphics.Image) error {
		if err := t.writer.Drain(DrainGrace); err != nil {
			return err
		}
		accepted, err := t.tryDeleteImage(img, true)
		if _, failed := errors.AsType[*deliveryError](err); failed {
			// The following mode restoration owns the transport result.
			return fmt.Errorf("%w: image %d", ErrImageCleanupIncomplete, img.ID)
		}
		if !accepted && err == nil {
			return ErrQueueFull
		}
		return err
	}
	for id, deletion := range t.deletions {
		if err := release(deletion.wire); err != nil {
			return err
		}
		t.retireDeletion(id)
	}
	return t.imageOwner.ReleaseAll(release)
}
