package program_test

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"testing"

	"github.com/Tangerg/oolong/ui/core/graphics"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

type batchHost struct {
	*host
	uploads uint32
}

func (h *batchHost) Graphics() graphics.Protocol   { return graphics.Kitty }
func (h *batchHost) CellSize() (image.Point, bool) { return image.Pt(8, 16), true }
func (h *batchHost) Transmit(context.Context, []byte) (graphics.Resource, error) {
	h.uploads++
	return h.imageOwner.Bind(graphics.Image{ID: h.uploads}), nil
}

func TestImagePNGRespectsDecodedDimensions(t *testing.T) {
	var buf bytes.Buffer
	testcheck.NoError(t, jpeg.Encode(&buf, image.NewGray(image.Rect(0, 0, 2, 3)), nil))
	if _, err := program.ImagePNG(buf.Bytes(), 5); err == nil {
		t.Fatal("decoded image exceeded its budget")
	}
	data, err := program.ImagePNG(buf.Bytes(), 6)
	testcheck.NoError(t, err)
	pic, err := png.Decode(bytes.NewReader(data))
	testcheck.NoError(t, err)
	if pic.Bounds().Size() != image.Pt(2, 3) {
		t.Fatal("dimensions changed")
	}
	again, err := program.ImagePNG(data, 6)
	testcheck.NoError(t, err)
	if !bytes.Equal(data, again) {
		t.Fatal("PNG was re-encoded")
	}
	if _, err := program.ImagePNG([]byte("bad data"), 6); err == nil {
		t.Fatal("unknown format accepted")
	}
}

func TestImageBatchSharesUploadsAndSeparatesPlacements(t *testing.T) {
	h := &batchHost{host: newHost(t)}
	failed := errors.New("invalid data")
	calls := 0
	err := (program.ScreenConfig{Host: h, Build: func(r *program.Runtime) (scene.Element, error) {
		if cell, ok := r.Images().LiveCell(); !ok || cell.X != 8 {
			t.Fatal("live terminal unavailable")
		}
		var set *program.ImageSet
		var start error
		set, start = r.PrepareImages(program.ImageBatch{
			Keys: []string{"a", "bad", "a", "bad"},
			PNG: func(_ context.Context, key string) ([]byte, error) {
				calls++
				if key == "bad" {
					return nil, failed
				}
				return []byte(key), nil
			},
			Ready: func(got []program.PreparedImage, err error) {
				defer r.Quit()
				testcheck.NoError(t, err)
				if len(got) != 4 || !got[0].Resource.Live() || got[0].Resource != got[2].Resource || got[0].Placement == got[2].Placement || !errors.Is(got[3].Err, failed) {
					t.Fatalf("images=%+v", got)
				}
				testcheck.NoError(t, set.Close())
				testcheck.NoError(t, set.Close())
				if got[0].Resource.Live() {
					t.Fatal("released resource still usable")
				}
			},
		})
		return fixtureElement(&printer{}), start
	}}).Run(t.Context())
	testcheck.NoError(t, err)
	if calls != 2 || h.uploads != 1 || len(h.releasedImages) != 1 {
		t.Fatalf("prepared=%d uploaded=%d released=%d", calls, h.uploads, len(h.releasedImages))
	}
}

func TestRevokedImageBatchDisposesItsCompletedPrefix(t *testing.T) {
	h := &batchHost{host: newHost(t)}
	err := (program.ScreenConfig{Host: h, Build: func(r *program.Runtime) (scene.Element, error) {
		started := make(chan struct{})
		set, err := r.PrepareImages(program.ImageBatch{
			Keys: []string{"first", "second"},
			PNG: func(ctx context.Context, key string) ([]byte, error) {
				if key == "first" {
					return []byte(key), nil
				}
				close(started)
				<-ctx.Done()
				return nil, ctx.Err()
			},
			Ready: func([]program.PreparedImage, error) { t.Error("revoked delivery") },
		})
		if err != nil {
			return scene.Element{}, err
		}
		select {
		case <-started:
		case <-t.Context().Done():
			t.Fatal("worker did not start")
		}
		testcheck.NoError(t, set.Close())
		r.Quit()
		return fixtureElement(&printer{}), nil
	}}).Run(t.Context())
	testcheck.NoError(t, err)
	if len(h.releasedImages) != 1 {
		t.Fatalf("released=%v", h.releasedImages)
	}
}
