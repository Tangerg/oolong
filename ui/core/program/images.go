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

// ImagePNG prepares encoded image data for an ImageBatch on a worker.
// The caller registers accepted decoders and supplies a positive pixel limit.
// An existing PNG is borrowed after its header is checked. Otherwise only
// the first image is decoded and encoded.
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

// LiveCell reports whether the current terminal can place live images with
// known positive pixel dimensions for each cell.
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

// ImageBatch describes ordered occurrences. Equal keys share the PNG work
// and transmission, even on failure. PNG runs on a worker. Ready runs on the
// UI owner and receives results in input order, or a batch-level error.
type ImageBatch struct {
	Keys  []string
	PNG   func(context.Context, string) ([]byte, error)
	Ready func([]PreparedImage, error)
}

// PreparedImage borrows its resource from an ImageSet. Repeated occurrences
// have independent placement identities.
type PreparedImage struct {
	Resource  graphics.Resource
	Placement uint32
	Err       error
}

// ImageSet owns the lifetime of one admitted batch. Close it on the UI owner
// after removing its placements, or earlier to revoke delivery. An ImageSet
// must not be copied.
type ImageSet struct {
	scope *Scope
	// The worker owns its uploads until delivery or disposal. A refused
	// disposal can hand back the remaining resources after Close returns.
	resources atomic.Pointer[imageResources]
}

type imageResources struct {
	host ImageHost
	live []graphics.Resource
}

func (s *ImageSet) release(r *imageResources) error {
	// Only the host knows whether a deletion was admitted. If it panics,
	// keep refused and unattempted uploads without replaying a retired one.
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

// Close revokes pending delivery without waiting for the worker. After
// delivery it releases each remaining resource. A refused release remains
// retryable, even when Run reports the refusal from a revoked worker.
// Call Close again after Run to retry those releases on a caller-owned host.
func (s *ImageSet) Close() error {
	// Claim before revocation. This call must not immediately replay a
	// refusal made by the disposal it just triggered.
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

// PrepareImages admits a cancellable image batch on the UI owner. The host
// binding stays with the batch so revoked work can release completed uploads
// while the program is draining its workers.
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
