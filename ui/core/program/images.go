package program

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"slices"

	"github.com/Tangerg/oolong/ui/core/graphics"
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
	host, err := i.runtime.capability[ImageHost]()
	if err != nil || !host.Graphics().Supports(graphics.Live) {
		return image.Point{}, false
	}
	cell, ok := host.CellSize()
	return cell, ok && cell.X > 0 && cell.Y > 0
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
// after removing its placements, or earlier to revoke delivery.
type ImageSet struct {
	scope     *Scope
	resources *imageResources
}

type imageResources struct {
	host ImageHost
	live []graphics.Resource
}

func (r *imageResources) release() error {
	var err error
	remaining := r.live[:0]
	for _, resource := range r.live {
		if !resource.Live() {
			continue
		}
		if e := r.host.ReleaseImage(resource); e != nil {
			err = errors.Join(err, e)
			remaining = append(remaining, resource)
		}
	}
	clear(r.live[len(remaining):])
	r.live = remaining
	return err
}

// Close is idempotent after success. A refused release remains retryable.
// The program joins disposal of revoked work before returning its host.
func (s *ImageSet) Close() error {
	if s.scope != nil {
		s.scope.Close()
		s.scope = nil
	}
	if s.resources == nil {
		return nil
	}
	if err := s.resources.release(); err != nil {
		return err
	}
	s.resources = nil
	return nil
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
	host, err := r.capability[ImageHost]()
	if err != nil {
		return nil, err
	}
	if _, live := r.Images().LiveCell(); !live {
		return nil, errors.ErrUnsupported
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
			set.resources = uploads
			cfg.Ready(results, err)
		},
		Discard: func([]PreparedImage, error) error { return uploads.release() },
	})
	if err != nil {
		scope.Close()
		return nil, err
	}
	return set, nil
}
