package program

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"slices"
	"sync/atomic"

	"github.com/Tangerg/oolong/ui/core/graphics"
	"github.com/Tangerg/oolong/ui/internal/retention"
)

// ImagePNG returns an image as a PNG for an [ImageBatch]. It does not copy one that
// already is a PNG. Other formats need a registered decoder, and only their first image
// counts. More than maxPixels fails.
func ImagePNG(data []byte, maxPixels int) ([]byte, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("program: read image dimensions: %w", err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > maxPixels/cfg.Height {
		return nil, errors.New("program: image exceeds pixel budget")
	}
	if format == "png" {
		return data, nil
	}
	decoded, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("program: decode image: %w", err)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, decoded); err != nil {
		return nil, fmt.Errorf("program: encode PNG: %w", err)
	}
	return buf.Bytes(), nil
}

// LiveCell returns the size of a cell in pixels, if live images can be placed.
func (i Images) LiveCell() (image.Point, bool) {
	_, cell, err := i.liveHost()
	return cell, err == nil
}

func (i Images) liveHost() (ImageHost, image.Point, error) {
	host, err := i.runtime.capability[ImageHost]()
	if err != nil {
		return nil, image.Point{}, err
	}
	if !host.Graphics().Supports(graphics.Live) {
		return nil, image.Point{}, errors.ErrUnsupported
	}
	cell, ok := host.CellSize()
	if !ok || cell.X <= 0 || cell.Y <= 0 {
		return nil, image.Point{}, errors.ErrUnsupported
	}
	return host, cell, nil
}

// ImageBatch lists images in the order they occur. Equal keys share one PNG and one
// transmission, also if it fails. PNG runs on a worker. Ready runs on the UI goroutine with
// the results in the same order, or with an error for the whole batch.
type ImageBatch struct {
	Keys  []string
	PNG   func(context.Context, string) ([]byte, error)
	Ready func([]PreparedImage, error)
}

// PreparedImage borrows its resource from the [ImageSet]. Every occurrence has a placement
// of its own.
type PreparedImage struct {
	Resource  graphics.Resource
	Placement uint32
	Err       error
}

// ImageSet keeps the images of one batch. Close it on the UI goroutine, after removing
// their placements or earlier to give the batch up. An ImageSet must not be copied.
type ImageSet struct {
	scope *Scope
	// The worker has its uploads until they are delivered or disposed of. A refused disposal
	// can hand some back after Close returned.
	resources atomic.Pointer[imageResources]
}

type imageResources struct {
	host ImageHost
	live []graphics.Resource
}

func (s *ImageSet) release(r *imageResources) error {
	// Only the host knows whether a deletion was queued. After a panic, keep the uploads it
	// refused or never saw.
	defer func() {
		r.live = slices.DeleteFunc(r.live, func(img graphics.Resource) bool { return !img.Live() })
		if len(r.live) != 0 {
			r.live = retention.Trim(r.live)
			s.resources.Store(r)
		}
	}()
	var failures []error
	for _, img := range r.live {
		if !img.Live() {
			continue
		}
		if err := r.host.ReleaseImage(img); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

// Close gives up a batch that was not delivered yet, without waiting for its worker, and
// releases the images of one that was. If the host refuses a release, call Close again to
// retry it, also after Run returned.
func (s *ImageSet) Close() error {
	// Take the resources first, or this call would at once repeat a release that the
	// revocation just had refused.
	held := s.resources.Swap(nil)
	if s.scope != nil {
		s.scope.Close()
		s.scope = nil
	}
	if held == nil {
		return nil
	}
	return s.release(held)
}

func (r *imageResources) prepare(ctx context.Context, cfg ImageBatch) ([]PreparedImage, error) {
	results := make([]PreparedImage, 0, len(cfg.Keys))
	seen := make(map[string]PreparedImage)
	for _, key := range cfg.Keys {
		if err := context.Cause(ctx); err != nil {
			return nil, err
		}
		item, ok := seen[key]
		if !ok {
			data, err := cfg.PNG(ctx, key)
			item.Err = err
			if err == nil {
				if err := context.Cause(ctx); err != nil {
					return nil, err
				}
				item.Resource, item.Err = r.host.Transmit(ctx, data)
				if item.Err == nil {
					r.live = append(r.live, item.Resource)
				}
			}
		}
		item.Placement++
		if item.Placement == 0 {
			return nil, errors.New("program: image placement space exhausted")
		}
		seen[key] = item
		results = append(results, item)
	}
	return results, nil
}

// PrepareImages starts a batch on a worker. A batch that is given up still releases what
// it uploaded while the program ends.
func (r *Runtime) PrepareImages(cfg ImageBatch) (*ImageSet, error) {
	if cfg.PNG == nil || cfg.Ready == nil || len(cfg.Keys) == 0 {
		return nil, errors.New("program: images require keys, PNG and Ready")
	}
	host, _, err := r.Images().liveHost()
	if err != nil {
		return nil, err
	}
	scope, err := r.NewScope(ScopeConfig{})
	if err != nil {
		return nil, err
	}
	set := &ImageSet{scope: scope}
	uploads := &imageResources{host: host}
	cfg.Keys = slices.Clone(cfg.Keys)
	_, err = scope.Start(Work[[]PreparedImage]{
		Run: func(ctx context.Context) ([]PreparedImage, error) { return uploads.prepare(ctx, cfg) },
		Apply: func(results []PreparedImage, err error) {
			defer scope.Close()
			set.scope = nil
			set.resources.Store(uploads)
			cfg.Ready(results, err)
		},
		Discard: func([]PreparedImage, error) error { return set.release(uploads) },
	})
	if err != nil {
		scope.Close()
		return nil, err
	}
	return set, nil
}
