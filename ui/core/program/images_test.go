package program_test

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"slices"
	"testing"

	"github.com/Tangerg/oolong/ui/core/graphics"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

type batchHost struct {
	*host
	uploads uint32
	send    func(graphics.Image) error
}

func (h *batchHost) ReleaseImage(r graphics.Resource) error {
	if h.send != nil {
		return h.imageOwner.Release(r, h.send)
	}
	return h.host.ReleaseImage(r)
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
				refused := errors.New("queue full")
				h.send = func(graphics.Image) error { return refused }
				if err := set.Close(); !errors.Is(err, refused) || !got[0].Resource.Live() {
					t.Fatalf("refused release = %v, live = %t", err, got[0].Resource.Live())
				}
				h.send = nil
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
	refused := errors.New("queue full")
	for _, tc := range []struct {
		name     string
		first    func() error
		wantErr  error
		disposal []uint32
		all      []uint32
	}{
		{"released", func() error { return nil }, nil, []uint32{1, 2}, []uint32{1, 2}},
		{"refused", func() error { return refused }, refused, []uint32{1, 2}, []uint32{1, 2, 1}},
		{"interrupted", func() error { panic(refused) }, program.ErrTaskAborted, []uint32{1}, []uint32{1, 2}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var attempts []uint32
			h := &batchHost{host: newHost(t), send: func(wire graphics.Image) error {
				attempts = append(attempts, wire.ID)
				if len(attempts) == 1 {
					return tc.first()
				}
				return nil
			}}
			var set *program.ImageSet
			app := program.ScreenConfig{Host: h, Build: func(r *program.Runtime) (scene.Element, error) {
				started := make(chan struct{})
				var err error
				set, err = r.PrepareImages(program.ImageBatch{
					Keys: []string{"first", "second", "pending"},
					PNG: func(ctx context.Context, key string) ([]byte, error) {
						if key != "pending" {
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
			}}
			if err := app.Run(t.Context()); !errors.Is(err, tc.wantErr) || !slices.Equal(attempts, tc.disposal) {
				t.Fatalf("disposal attempted %v, error %v", attempts, err)
			}
			testcheck.NoError(t, set.Close())
			testcheck.NoError(t, set.Close())
			if !slices.Equal(attempts, tc.all) || h.imageOwner.Contains(1) || h.imageOwner.Contains(2) {
				t.Fatalf("release attempts after Close = %v, want %v and no live images", attempts, tc.all)
			}
		})
	}
}
