package main

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/Tangerg/oolong/ui/core/program"

	"github.com/Tangerg/oolong/ui/core/graphics"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/term"
	"github.com/Tangerg/oolong/ui/uitest"
)

type imageHost struct {
	*uitest.Host
	images         graphics.ImageOwner
	mu             sync.Mutex
	sent, released uint32
	protocol       graphics.Protocol
	unknownCell    bool
	copied         string
	locale         string
}

func (h *imageHost) Locale() string { return h.locale }

func (h *imageHost) NativeTarget() grid.NativeTarget { return h.images.NativeTarget() }

func (h *imageHost) Graphics() graphics.Protocol   { return h.protocol }
func (h *imageHost) CellSize() (image.Point, bool) { return image.Pt(8, 16), !h.unknownCell }
func (h *imageHost) Transmit(_ context.Context, data []byte) (<-chan graphics.UploadResult, error) {
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.sent++
	result := make(chan graphics.UploadResult, 1)
	result <- graphics.UploadResult{Resource: h.images.Bind(graphics.Image{ID: h.sent, Size: img.Bounds().Size()})}
	close(result)
	return result, nil
}

func (h *imageHost) ReleaseImage(resource graphics.Resource) error {
	return h.images.Release(resource, func(graphics.Image) error {
		h.mu.Lock()
		defer h.mu.Unlock()
		h.released++
		return nil
	})
}

// The transport accepts the first upload but withholds its receipt until the
// source is replaced. A revoked worker still owns the resulting image.
type delayedHost struct {
	*imageHost
	accepted chan struct{}
	resume   chan struct{}
}

func (h *delayedHost) Transmit(ctx context.Context, data []byte) (<-chan graphics.UploadResult, error) {
	result, err := h.imageHost.Transmit(ctx, data)
	h.mu.Lock()
	first := h.sent == 1
	h.mu.Unlock()
	if err != nil || !first {
		return result, err
	}
	close(h.accepted)
	<-ctx.Done()
	<-h.resume
	return result, nil
}

func TestReplacementJoinsRevokedUpload(t *testing.T) {
	host := &delayedHost{imageHost: &imageHost{protocol: graphics.Kitty, Host: uitest.New(t, uitest.Config{Width: 90, Height: 25})}, accepted: make(chan struct{}), resume: make(chan struct{})}
	done := make(chan error, 1)
	go func() { done <- runScreen(t.Context(), host, flowchart) }()
	<-host.accepted
	host.Type("r")
	host.Shows(t, "sequenceDiagram")
	close(host.resume)
	host.Until(t, "new source uploaded", func() bool { host.mu.Lock(); defer host.mu.Unlock(); return host.sent == 2 && host.released == 1 })
	host.Type("t")
	host.Shows(t, "Prepare source")
	host.Type("q")
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if host.sent != 2 || host.released != 2 {
		t.Fatalf("sent=%d released=%d", host.sent, host.released)
	}
}

func TestParseErrorKeepsTheSourceVisible(t *testing.T) {
	host := uitest.New(t, uitest.Config{Width: 100, Height: 20})
	done := make(chan error, 1)
	go func() { done <- runScreen(t.Context(), host, "unrecognized diagram") }()
	host.Shows(t, "No diagram type detected")
	host.Shows(t, "unrecognized diagram")
	host.Type("q")
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func (h *imageHost) Copy(value string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.copied = value
	return nil
}

func TestTextPreviewAndExports(t *testing.T) {
	const source = "flowchart LR\n A[Parse 中文] --> B[Display]"
	for _, tt := range []struct {
		name     string
		protocol graphics.Protocol
		unknown  bool
	}{{"plain", graphics.None, false}, {"printed pictures only", graphics.ITerm2, false}, {"sixel", graphics.Sixel, false}, {"unknown geometry", graphics.Kitty, true}} {
		t.Run(tt.name, func(t *testing.T) {
			host := &imageHost{Host: uitest.New(t, uitest.Config{Width: 100, Height: 25}), protocol: tt.protocol, unknownCell: tt.unknown}
			done := make(chan error, 1)
			go func() { done <- runScreen(t.Context(), host, source) }()
			host.Shows(t, "│ Parse 中文 │")
			host.Type("c")
			host.Shows(t, "Source copied")
			host.mu.Lock()
			copied := host.copied
			host.mu.Unlock()
			if copied != source {
				t.Fatalf("copied %q", copied)
			}
			for _, ext := range []string{".svg", ".png"} {
				key := "p"
				if ext == ".png" {
					key = "n"
				}
				host.Type(key)
				host.Until(t, ext+" path copied", func() bool { host.mu.Lock(); defer host.mu.Unlock(); return filepath.Ext(host.copied) == ext })
				host.mu.Lock()
				path := host.copied
				host.mu.Unlock()
				t.Cleanup(func() {
					if err := os.Remove(path); err != nil {
						t.Error(err)
					}
				})
				data, err := os.ReadFile(path) //nolint:gosec // The application's copied export is the subject of this check.
				if err != nil {
					t.Fatal(err)
				}
				if ext == ".svg" {
					var root struct{ XMLName xml.Name }
					if err = xml.Unmarshal(data, &root); err != nil || root.XMLName.Local != "svg" || !bytes.Contains(data, []byte("Parse 中文")) {
						t.Fatalf("SVG export: %v", err)
					}
				} else if _, err = png.Decode(bytes.NewReader(data)); err != nil {
					t.Fatal(err)
				}
			}
			host.Type("q")
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			if host.sent != 0 {
				t.Fatalf("%d image uploads", host.sent)
			}
		})
	}
}

func TestASCIILocaleShowsSourceAndKeepsExportAvailable(t *testing.T) {
	host := &imageHost{Host: uitest.New(t, uitest.Config{Width: 100, Height: 15}), locale: "C"}
	done := make(chan error, 1)
	go func() { done <- runScreen(t.Context(), host, flowchart) }()
	host.Shows(t, "Showing source for this locale")
	host.Shows(t, "flowchart LR")
	host.Type("p")
	host.Shows(t, "Image path copied")
	host.Type("q")
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(host.copied); err != nil {
		t.Fatal(err)
	}
}

func TestTextPreviewReflowsAfterResize(t *testing.T) {
	const src = "flowchart LR\n A[Plan] --> B[Build] --> C[Test] --> D[Review] --> E[Ship]"
	host := uitest.New(t, uitest.Config{Width: 110, Height: 32})
	done := make(chan error, 1)
	go func() { done <- runScreen(t.Context(), host, src) }()
	host.Shows(t, "─►│")
	host.Resize(22, 32)
	host.Shows(t, "▼")
	host.Shows(t, "Ship")
	host.Resize(110, 32)
	host.Shows(t, "─►│")
	host.Type("q")
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestViewerUsesCopiedSVGAndToolbarUsesCurrentBinding(t *testing.T) {
	host := &imageHost{Host: uitest.New(t, uitest.Config{Width: 110, Height: 15})}
	opened := make(chan string, 1)
	var screen *diagramScreen
	app, err := program.NewScreen(program.ScreenConfig{Host: host, Build: func(r *program.Runtime) (scene.Element, error) {
		screen = newDiagramScreen(r, host)
		screen.open = func(_ context.Context, path string) error { opened <- path; return nil }
		screen.keys.Unbind(input.Chord{Rune: 'o'})
		screen.keys.Bind(openDiagram, input.Ctrl.Rune('o'))
		screen.show(flowchart)
		return screen.Element(), r.SetFramePreparation(screen.prepareFrame)
	}})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- app.Run(t.Context()) }()
	host.Shows(t, "│ Sketch │")
	host.Shows(t, "[Open SVG (ctrl+o)]")
	host.Type("p")
	host.Shows(t, "Image path copied")
	host.Pointer(input.Mouse{Pos: image.Pt(3, 0), Action: input.MouseDown, Button: input.ButtonLeft})
	host.Shows(t, "Opened image")
	host.Type("q")
	if err = <-done; err != nil {
		t.Fatal(err)
	}
	if err = screen.close(); err != nil {
		t.Fatal(err)
	}
	path := <-opened
	if path != host.copied {
		t.Fatalf("opened %q, copied %q", path, host.copied)
	}
	if err = os.Remove(path); err != nil {
		t.Fatal(err)
	}
}

func TestRevokedUploadKeepsARefusedReleaseForLater(t *testing.T) {
	host := &refusingImageHost{imageHost: &imageHost{protocol: graphics.Kitty}}
	resource := host.images.Bind(graphics.Image{ID: 41, Size: image.Pt(80, 32)})
	result := make(chan graphics.UploadResult, 1)
	result <- graphics.UploadResult{Resource: resource}
	close(result)
	ledger := &imageLedger{host: host}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := ledger.receive(ctx, result); !errors.Is(err, term.ErrQueueFull) || !errors.Is(err, context.Canceled) {
		t.Fatalf("revoked release outcome = %v", err)
	}
	if !resource.Live() || len(ledger.live) != 1 {
		t.Fatal("refused release discarded its resource owner")
	}
	if err := ledger.releaseAll(); err != nil {
		t.Fatal(err)
	}
	if resource.Live() || len(ledger.live) != 0 {
		t.Fatal("a later release did not retry the retained image")
	}
}

type refusingImageHost struct {
	*imageHost
	refused bool
}

func (h *refusingImageHost) ReleaseImage(resource graphics.Resource) error {
	if !h.refused {
		h.refused = true
		return term.ErrQueueFull
	}
	return h.imageHost.ReleaseImage(resource)
}
