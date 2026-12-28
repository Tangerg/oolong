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
	// A deletion counts until the writer accepts it, so a terminal that does not answer
	// cannot pile up uploads.
	maxImageUploads      = 32
	imageResponseTimeout = 10 * time.Second
)

// graphicsRequests numbers the requests of all sessions in this process. A late reply
// to an earlier session must not match a new request.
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

// imageUpload outlives a canceled Transmit, because the terminal may still create the
// image, which then has to be deleted. The terminal's modeMu guards it.
type imageUpload struct {
	ctx    context.Context //nolint:containedctx // The request owns cancellation eligibility until its asynchronous terminal reply settles.
	until  time.Time
	size   image.Point
	result chan uploadResult
	done   chan struct{}
}

// imageDeletion keeps the image's ID reserved until the writer accepts the deletion.
type imageDeletion struct {
	wire graphics.Image
	done chan struct{}
}

type uploadResult struct {
	resource graphics.Resource
	err      error
}

// Transmit sends a PNG and waits until the terminal confirms it. Call it from a
// worker, because the UI goroutine has to go on reading for the reply to arrive. The
// encoded image has to fit in one frame. Canceling ctx ends the wait, and an image
// that is confirmed later is deleted. [ErrImageNumbersExhausted] is permanent.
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
	if err := t.imageAdmissionLocked(); err != nil {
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
	// Encoding can take longer than ctx allows. Once queued, even a canceled upload needs
	// a reply.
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

func (t *Terminal) imageAdmissionLocked() error {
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
	// A reply may have come first.
	t.modeMu.Lock()
	upload.settleLocked(graphics.Resource{}, cause)
	t.modeMu.Unlock()
	return <-upload.result
}

func (u *imageUpload) settleLocked(resource graphics.Resource, err error) {
	if u.ctx != nil {
		u.ctx = nil
		u.result <- uploadResult{resource: resource, err: err}
	}
}

func (u *imageUpload) expireLocked() {
	if u.ctx == nil {
		return
	}
	if u.ctx.Err() != nil {
		u.settleLocked(graphics.Resource{}, context.Cause(u.ctx))
	} else if !time.Now().Before(u.until) {
		u.settleLocked(graphics.Resource{}, ErrImageResponseTimeout)
	}
}

// cancelUploads ends the waits and keeps the uploads: an image that is confirmed late
// still has to be deleted.
func (t *Terminal) cancelUploads(cause error) {
	if cause == nil {
		cause = io.EOF
	}
	t.modeMu.Lock()
	defer t.modeMu.Unlock()
	for _, upload := range t.uploads {
		upload.settleLocked(graphics.Resource{}, cause)
	}
}

// awaitImageCleanup expects sealed or paused admission, so that no upload starts after
// the snapshot. Reading goes on, because it brings the replies.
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

func (t *Terminal) retireUploadLocked(number uint32) {
	close(t.uploads[number].done)
	delete(t.uploads, number)
}

func (t *Terminal) revokePendingImagesLocked() {
	for id := range t.deletions {
		t.retireDeletionLocked(id)
	}
	for number := range t.uploads {
		t.retireUploadLocked(number)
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
	upload.expireLocked()
	if parseErr != nil || reply.Placement != 0 {
		upload.settleLocked(graphics.Resource{}, graphics.ErrMalformedReply)
		return true, nil
	}
	if err := reply.Err(); err != nil {
		upload.settleLocked(graphics.Resource{}, err)
		t.retireUploadLocked(reply.Number)
		return true, nil
	}
	return true, t.acceptImageLocked(reply, upload)
}

func (t *Terminal) acceptImageLocked(reply graphics.Reply, upload *imageUpload) error {
	if _, pending := t.deletions[reply.ID]; pending || t.imageOwner.Contains(reply.ID) {
		upload.settleLocked(graphics.Resource{}, graphics.ErrMalformedReply)
		return nil
	}
	wire := graphics.Image{ID: reply.ID, Size: upload.size}
	if upload.ctx != nil {
		upload.settleLocked(t.imageOwner.Bind(wire), nil)
		t.retireUploadLocked(reply.Number)
		return nil
	}

	// Keep the upload's channel, because a handover may already wait for it.
	delete(t.uploads, reply.Number)
	accepted, err := t.tryDeleteImage(wire, true)
	if accepted {
		close(upload.done)
		return nil
	}
	t.retainDeletionLocked(wire, upload.done, err == nil)
	if err != nil {
		return fmt.Errorf("term: release cancelled image: %w", err)
	}
	return nil
}

func (t *Terminal) retainDeletionLocked(wire graphics.Image, done chan struct{}, retry bool) {
	if t.deletions == nil {
		t.deletions = make(map[uint32]imageDeletion)
	}
	t.deletions[wire.ID] = imageDeletion{wire: wire, done: done}
	if len(t.deletions) == 1 && retry {
		go t.retryImageDeletes()
	}
}

func (t *Terminal) retireDeletionLocked(id uint32) {
	close(t.deletions[id].done)
	delete(t.deletions, id)
}

// retryImageDeletes waits for the broadcast, because the UI loop is the only consumer
// of Writer.Changes.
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
			t.retireDeletionLocked(id)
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

// Graphics returns the best image protocol the terminal supports. An answer to
// [Features.Probe] counts more than a name. Without a probe, only the environment is
// known.
func (t *Terminal) Graphics() graphics.Protocol {
	return t.imageProtocol
}

func (t *Terminal) NativeTarget() grid.NativeTarget { return t.imageOwner.NativeTarget() }

// ReleaseImage deletes an image and all its placements. Stop drawing it first. On
// success the resource is spent, even if the deletion still waits for room in the
// queue. During a handover and after Close it fails and the resource stays valid.
func (t *Terminal) ReleaseImage(resource graphics.Resource) error {
	t.modeMu.Lock()
	defer t.modeMu.Unlock()
	return t.imageOwner.Release(resource, func(img graphics.Image) error {
		accepted, err := t.tryDeleteImage(img, false)
		if !accepted && err == nil {
			t.retainDeletionLocked(img, make(chan struct{}), true)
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

// releaseImagesLocked has to finish before a child takes over, which may use the same IDs.
// Draining before each deletion keeps any number of them within the control budget.
func (t *Terminal) releaseImagesLocked() error {
	release := func(img graphics.Image) error {
		if err := t.writer.Drain(DrainGrace); err != nil {
			return err
		}
		accepted, err := t.tryDeleteImage(img, true)
		if _, failed := errors.AsType[*deliveryError](err); failed {
			// The mode sequence that follows reports the transport failure.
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
		t.retireDeletionLocked(id)
	}
	return t.imageOwner.ReleaseAll(release)
}
