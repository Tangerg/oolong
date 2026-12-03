package main

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/Tangerg/oolong/ui/core/graphics"
	"github.com/Tangerg/oolong/ui/core/term"
	"github.com/Tangerg/oolong/ui/uitest"
)

type cancellingImageHost struct {
	*imageHost
	cancel     context.CancelFunc
	releaseErr error
	releases   int
}

func (h *cancellingImageHost) Transmit(ctx context.Context, data []byte) (graphics.Resource, error) {
	result, err := h.imageHost.Transmit(ctx, data)
	h.cancel()
	return result, err
}

func (h *cancellingImageHost) ReleaseImage(resource graphics.Resource) error {
	h.releases++
	if h.releaseErr != nil {
		return h.releaseErr
	}
	return h.imageHost.ReleaseImage(resource)
}

func TestRevokedUploadSettlesOnCallerHost(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
	}{{"released", nil}, {"refused", term.ErrQueueFull}} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			host := &cancellingImageHost{
				imageHost:  &imageHost{Host: uitest.New(t, uitest.Config{Width: 40, Height: 12})},
				cancel:     cancel,
				releaseErr: tc.err,
			}
			defer host.resources.RevokeAll()
			err := run(ctx, filepath.Join("../..", samplePNG), host)
			if !errors.Is(err, tc.err) || host.releases != 1 || host.image.Live() != (tc.err != nil) {
				t.Fatalf("run error %v, releases %d, resource live %t", err, host.releases, host.image.Live())
			}
		})
	}
}
