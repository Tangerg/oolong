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
	"strings"
	"sync"
	"testing"

	"github.com/Tangerg/oolong/ui/core/graphics"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/term"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/uitest"
)

type imageHost struct {
	*uitest.Host
	images         graphics.ImageOwner
	mu             sync.Mutex
	sent, released uint32
	protocol       graphics.Protocol
	unknownCell    bool
	locale         string
}

func (h *imageHost) Locale() string { return h.locale }

func (h *imageHost) NativeTarget() grid.NativeTarget { return h.images.NativeTarget() }

func (h *imageHost) Graphics() graphics.Protocol   { return h.protocol }
func (h *imageHost) CellSize() (image.Point, bool) { return image.Pt(8, 16), !h.unknownCell }
func (h *imageHost) Transmit(_ context.Context, data []byte) (graphics.Resource, error) {
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return graphics.Resource{}, err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.sent++
	return h.images.Bind(graphics.Image{ID: h.sent, Size: img.Bounds().Size()}), nil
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
	accepted, resume, discarded chan struct{}
	returnRelease               chan struct{}
}

func (h *delayedHost) Transmit(ctx context.Context, data []byte) (graphics.Resource, error) {
	result, err := h.imageHost.Transmit(ctx, data)
	if err != nil || result.ID() != 1 {
		return result, err
	}
	close(h.accepted)
	<-ctx.Done()
	<-h.resume
	return result, nil
}

func (h *delayedHost) ReleaseImage(resource graphics.Resource) error {
	err := h.imageHost.ReleaseImage(resource)
	if err == nil && resource.ID() == 1 {
		close(h.discarded)
		<-h.returnRelease
	}
	return err
}

func startDiagram(t *testing.T, host program.Host, source string) *uitest.Run {
	t.Helper()
	return uitest.Start(t, func(ctx context.Context) error { return runScreen(ctx, host, source) })
}

func TestReplacementJoinsRevokedUpload(t *testing.T) {
	host := &delayedHost{
		imageHost: &imageHost{protocol: graphics.Kitty, Host: uitest.New(t, uitest.Config{Width: 90, Height: 25})},
		accepted:  make(chan struct{}), resume: make(chan struct{}), discarded: make(chan struct{}),
		returnRelease: make(chan struct{}),
	}
	session := startDiagram(t, host, flowchart)
	resume := sync.OnceFunc(func() { close(host.resume) })
	defer resume()
	finishRelease := sync.OnceFunc(func() { close(host.returnRelease) })
	defer finishRelease()
	uitest.Await(session, "the first upload", host.accepted)
	host.Type("r")
	host.Until(t, "replacement image placement", func() bool {
		return strings.Contains(host.Frames(), "a=p,i=2,")
	})
	if !strings.Contains(host.Frames(), "sequenceDiagram") {
		t.Fatal("replacement source was missing while its image was pending")
	}
	resume()
	uitest.Await(session, "release of the revoked image", host.discarded)
	if host.images.Contains(1) || !host.images.Contains(2) {
		t.Fatal("only the replacement image should remain live")
	}
	host.Type("t")
	host.Shows(t, "Prepare source")
	if host.images.Contains(2) {
		t.Fatal("text mode retained the replacement image during worker disposal")
	}
	finishRelease()
	host.Type("q")
	session.Wait()
	if host.sent != 2 || host.released != 2 {
		t.Fatalf("sent=%d released=%d", host.sent, host.released)
	}
}

func TestParseErrorKeepsTheSourceVisible(t *testing.T) {
	host := uitest.New(t, uitest.Config{Width: 100, Height: 20})
	session := startDiagram(t, host, "unrecognized diagram")
	host.Shows(t, "No diagram type detected")
	host.Shows(t, "unrecognized diagram")
	host.Type("q")
	session.Wait()
}

// Two paths can have the same visible prefix, so a frame write cannot
// acknowledge clipboard delivery.
type exportHost struct {
	*imageHost
	copied chan string
}

func newExportHost(t *testing.T, cfg uitest.Config) *exportHost {
	t.Helper()
	return &exportHost{imageHost: &imageHost{Host: uitest.New(t, cfg)}, copied: make(chan string, 1)}
}

func (h *exportHost) Copy(value string) error {
	select {
	case h.copied <- value:
		return nil
	default:
		return term.ErrQueueFull
	}
}

func (h *exportHost) copiedPath(t *testing.T, session *uitest.Run, ext string) string {
	t.Helper()
	path := uitest.Await(session, ext+" path copied", h.copied)
	if !filepath.IsAbs(path) || filepath.Ext(path) != ext {
		t.Fatalf("copied %q, want an absolute %s path", path, ext)
	}
	t.Cleanup(func() {
		if err := os.Remove(path); err != nil {
			t.Error(err)
		}
	})
	return path
}

func exportFixture(t *testing.T) (string, uitest.Config) {
	t.Helper()
	dir := t.TempDir()
	for _, key := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(key, dir)
	}
	// The path fits on its own row but not beside the clipboard status.
	return dir, uitest.Config{Width: text.Width(dir) + 36, Height: 25}
}

func TestTextPreviewAndExports(t *testing.T) {
	_, cfg := exportFixture(t)
	const source = "flowchart LR\n A[Parse 中文] --> B[Display]"
	for _, tt := range []struct {
		name     string
		protocol graphics.Protocol
		unknown  bool
	}{{"plain", graphics.None, false}, {"printed pictures only", graphics.ITerm2, false}, {"sixel", graphics.Sixel, false}, {"unknown geometry", graphics.Kitty, true}} {
		t.Run(tt.name, func(t *testing.T) {
			host := newExportHost(t, cfg)
			host.protocol, host.unknownCell = tt.protocol, tt.unknown
			session := startDiagram(t, host, source)
			host.Shows(t, "│ Parse 中文 │")
			host.Type("c")
			host.Shows(t, "Source copy queued")
			if copied := uitest.Await(session, "source copied", host.copied); copied != source {
				t.Fatalf("copied %q", copied)
			}
			for _, ext := range []string{".svg", ".png"} {
				key := "p"
				if ext == ".png" {
					key = "n"
				}
				host.Type(key)
				path := host.copiedPath(t, session, ext)
				host.Shows(t, "Image path copy queued")
				host.Shows(t, path)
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
			session.Wait()
			if host.sent != 0 {
				t.Fatalf("%d image uploads", host.sent)
			}
		})
	}
}

func TestExportWithoutClipboardShowsTheSavedPath(t *testing.T) {
	dir, cfg := exportFixture(t)
	host := &imageHost{Host: uitest.New(t, cfg)}
	session := startDiagram(t, host, flowchart)
	host.Shows(t, "│ Sketch │")
	host.Type("p")
	host.Shows(t, "Clipboard unavailable")
	files, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || filepath.Ext(files[0].Name()) != ".svg" {
		t.Fatalf("want one exported SVG, got %v", files)
	}
	host.Shows(t, filepath.Join(dir, files[0].Name()))
	host.Type("q")
	session.Wait()
}

func TestASCIILocaleShowsSourceAndKeepsExportAvailable(t *testing.T) {
	host := newExportHost(t, uitest.Config{Width: 100, Height: 15})
	host.locale = "C"
	session := startDiagram(t, host, flowchart)
	host.Shows(t, "Showing source for this locale")
	host.Shows(t, "flowchart LR")
	host.Type("p")
	host.copiedPath(t, session, ".svg")
	host.Shows(t, "Image path copy queued")
	host.Type("q")
	session.Wait()
}

func TestTextPreviewReflowsAfterResize(t *testing.T) {
	const src = "flowchart LR\n A[Plan] --> B[Build] --> C[Test] --> D[Review] --> E[Ship]"
	host := uitest.New(t, uitest.Config{Width: 110, Height: 32})
	session := startDiagram(t, host, src)
	host.Shows(t, "─►│")
	host.Resize(22, 32)
	host.Shows(t, "▼")
	host.Shows(t, "Ship")
	host.Resize(110, 32)
	host.Shows(t, "─►│")
	host.Type("q")
	session.Wait()
}

func TestViewerUsesCopiedSVGAndToolbarUsesCurrentBinding(t *testing.T) {
	host := newExportHost(t, uitest.Config{Width: 110, Height: 15})
	opened := make(chan string, 1)
	var screen *diagramScreen
	app := program.ScreenConfig{Host: host, Build: func(r *program.Runtime) (scene.Element, error) {
		screen = newDiagramScreen(r, host)
		screen.open = func(_ context.Context, path string) error { opened <- path; return nil }
		screen.keys.Unbind(input.Chord{Rune: 'o'})
		screen.keys.Bind(openDiagram, input.Ctrl.Rune('o'))
		screen.show(flowchart)
		return screen.Element(), r.SetFramePreparation(screen.prepareFrame)
	}}
	session := uitest.Start(t, app.Run)
	host.Shows(t, "│ Sketch │")
	host.Shows(t, "[Open SVG (ctrl+o)]")
	host.Type("p")
	copied := host.copiedPath(t, session, ".svg")
	host.Shows(t, "Image path copy queued")
	host.Pointer(input.Mouse{Pos: image.Pt(3, 0), Action: input.MouseDown, Button: input.ButtonLeft})
	host.Shows(t, "Opened image: "+filepath.Base(copied))
	host.Type("q")
	session.Wait()
	if err := screen.close(); err != nil {
		t.Fatal(err)
	}
	if path := uitest.Await(session, "opened SVG", opened); path != copied {
		t.Fatalf("opened %q, copied %q", path, copied)
	}
}

func TestRevokedUploadReportsRefusalEvenWhenCloseReleasesIt(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	host := &refusingImageHost{cancellingImageHost: &cancellingImageHost{
		imageHost: &imageHost{protocol: graphics.Kitty, Host: uitest.New(t, uitest.Config{Width: 50, Height: 10})},
		cancel:    cancel,
	}}
	err := runScreen(ctx, host, flowchart)
	if !errors.Is(err, term.ErrQueueFull) || host.sent != 1 || host.released != 1 || host.images.Contains(1) {
		t.Fatalf("run error %v, uploads %d, releases %d, image retained %t", err, host.sent, host.released, host.images.Contains(1))
	}
}

type refusingImageHost struct {
	*cancellingImageHost
	refused bool
}

func (h *refusingImageHost) ReleaseImage(resource graphics.Resource) error {
	if !h.refused {
		h.refused = true
		return term.ErrQueueFull
	}
	return h.imageHost.ReleaseImage(resource)
}

type resizingImageHost struct{ *imageHost }

func (h *resizingImageHost) CellSize() (image.Point, bool) {
	width, _, _ := h.Size()
	if width > 90 {
		return image.Pt(16, 16), true
	}
	return h.imageHost.CellSize()
}

func TestPictureResizePreservesTheConfirmedUpload(t *testing.T) {
	host := &resizingImageHost{&imageHost{protocol: graphics.Kitty, Host: uitest.New(t, uitest.Config{Width: 90, Height: 25})}}
	session := startDiagram(t, host, flowchart)
	host.Until(t, "initial placement", func() bool {
		return strings.Contains(host.Frames(), "a=p,i=1,p=1,c=")
	})
	first := host.Frames()
	host.Resize(100, 25)
	host.Until(t, "resized placement", func() bool {
		return strings.Contains(strings.TrimPrefix(host.Frames(), first), "a=p,i=")
	})
	host.Type("q")
	session.Wait()
	if host.sent != 1 || host.released != 1 {
		t.Fatalf("cell resize sent %d images and released %d, want one each", host.sent, host.released)
	}
	if !strings.Contains(strings.TrimPrefix(host.Frames(), first), "a=p,i=1,p=1,c=") {
		t.Fatal("resize lost the confirmed image")
	}
}
