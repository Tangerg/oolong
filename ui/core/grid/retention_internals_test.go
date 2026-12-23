package grid

import (
	"errors"
	"io"
	"runtime"
	"strings"
	"testing"
	"unsafe"

	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

type scratchContent struct {
	result   string
	retained *View
}

func (scratchContent) HeightForWidth(int) int { return 1 }

func (c scratchContent) Draw(view View) {
	if c.retained != nil {
		*c.retained = view
	}
	view.Text(0, 0, "private", Style{})
	view.Link(0, 0, 7, "https://example.test/private")
	if c.result != "accepted" {
		view.Paint(Area(0, 0, 1, 1), 1, &retainedPainter{payload: []byte("private pixels")})
	}
	if c.result == "panic" {
		panic("drawing interrupted")
	}
	if c.result == "Goexit" {
		runtime.Goexit()
	}
}

func TestCaptureReleasesItsTemporaryDrawing(t *testing.T) {
	for _, result := range []string{"accepted", "refused", "panic", "Goexit"} {
		t.Run(result, func(t *testing.T) {
			var retained View
			var err error
			var panicked any
			returned := false
			done := make(chan struct{})
			go func() {
				defer close(done)
				defer func() { panicked = recover() }()
				_, err = Capture(CaptureConfig{Width: 20, Content: scratchContent{result: result, retained: &retained}})
				returned = true
			}()
			<-done
			if result == "refused" && !errors.Is(err, errors.ErrUnsupported) || result == "accepted" && err != nil {
				t.Fatalf("capture=%v", err)
			}
			if (panicked != nil) != (result == "panic") {
				t.Fatalf("panic=%v", panicked)
			}
			if returned != (result == "accepted" || result == "refused") {
				t.Fatalf("capture returned after %s: %v", result, returned)
			}
			for _, cell := range retained.surface.cells {
				if cell != (Cell{}) {
					t.Fatal("expired capture retained temporary payload")
				}
			}
			for _, region := range retained.surface.paints[:cap(retained.surface.paints)] {
				if region.by != nil {
					t.Fatal("expired capture retained native painter")
				}
			}
		})
	}
}

type retainedPainter struct{ payload []byte }

func (*retainedPainter) Paint(PaintContext) error { return nil }
func (*retainedPainter) Erase(PaintContext) error { return nil }

func TestReusableFrameStorageReleasesDiscardedPayloads(t *testing.T) {
	surface := NewSurface(2, 2)
	surface.cells[3] = Cell{content: "secret", Link: "https://example.test"}
	surface.Resize(1, 1)
	for i, cell := range surface.cells[:cap(surface.cells)] {
		if i >= len(surface.cells) && (cell.content != "" || cell.Link != "") {
			t.Fatalf("cell %d retained discarded content %+v", i, cell)
		}
	}

	painter := &retainedPainter{payload: []byte("pixels")}
	surface.paints = append(surface.paints,
		painted{by: painter}, painted{by: painter}, painted{by: painter},
	)
	surface.Reset()
	for i, region := range surface.paints[:cap(surface.paints)] {
		if region.by != nil {
			t.Fatalf("paint region %d retained a discarded painter", i)
		}
	}

	inline := NewInline(2, 1)
	frozen, err := Capture(CaptureConfig{Width: 2, Content: scratchContent{result: "accepted"}})
	testcheck.NoError(t, err)
	candidate, err := inline.Prepare(frozen)
	testcheck.NoError(t, err)
	candidate.Commit()
	if candidate.state.payload != nil || candidate.state.apply != nil || candidate.state.owner != nil {
		t.Fatal("settled output retains its payload or canvas")
	}
}

func TestCellsOwnTextAndLinksAtTheDrawingBoundary(t *testing.T) {
	for _, content := range []string{"k", "\u7ec8", "\U0001F600", "e\u0301", "\U0001F469\u200D\U0001F4BB"} {
		source := strings.Repeat("discarded ", 1<<12) + content + " destination"
		textAt := strings.LastIndex(source, content+" ")
		linkAt := strings.Index(source, "destination")
		surface := NewSurface(4, 1)
		view := surface.View()
		view.Text(0, 0, source[textAt:textAt+len(content)], Style{})
		view.Link(0, 0, 4, source[linkAt:])

		sourceStart := uintptr(unsafe.Pointer(unsafe.StringData(source))) //nolint:gosec // Test compares allocation identity and never dereferences the address.
		sourceEnd := sourceStart + uintptr(len(source))
		cell, _ := surface.CellAt(0, 0)
		if cell.Content() != content || cell.Link != "destination" {
			t.Fatalf("cell = %q linked to %q, want %q", cell.Content(), cell.Link, content)
		}
		for name, value := range map[string]string{"content": cell.Content(), "link": cell.Link} {
			at := uintptr(unsafe.Pointer(unsafe.StringData(value))) //nolint:gosec // Test compares allocation identity and never dereferences the address.
			if at >= sourceStart && at < sourceEnd {
				t.Errorf("cell %s of %q still shares the caller's source allocation", name, content)
			}
		}
	}
}

// A live frame that redraws what is on display takes the displayed copies, so an
// unchanged screen copies none of its text however often it is drawn.
func TestRedrawnCellsKeepTheDisplayedCopies(t *testing.T) {
	screen := NewScreen(4, 1)
	draw := func() Cell {
		view := screen.Frame()
		view.Text(0, 0, strings.Clone("\U0001F469\u200D\U0001F4BBe\u0301"), Style{})
		view.Link(0, 0, 4, strings.Clone("https://example.test"))
		testcheck.NoError(t, screen.Flush(io.Discard))
		cell, _ := screen.front.CellAt(0, 0)
		return cell
	}
	first, second := draw(), draw()
	//nolint:gosec // Allocation identity is compared without dereferencing either address.
	if unsafe.StringData(first.content) != unsafe.StringData(second.content) || unsafe.StringData(first.Link) != unsafe.StringData(second.Link) {
		t.Fatal("an unchanged cell copied its text again")
	}
}

func TestLinkWorkIsBoundedByTheVisibleSurface(t *testing.T) {
	maxInt := int(^uint(0) >> 1)
	surface := NewSurface(2, 1)
	surface.View().Link(0, 0, maxInt, "target")
	for x := range 2 {
		cell, _ := surface.CellAt(x, 0)
		if cell.Link != "target" {
			t.Fatalf("cell %d link = %q, want target", x, cell.Link)
		}
	}
}

func TestIsolatedMarkDoesNotRetainTheCallersAllocation(t *testing.T) {
	source := strings.Repeat("unrelated", 1<<12) + "\u0301"
	mark := source[len(source)-len("\u0301"):]
	s := NewSurface(3, 1)
	s.View().Text(1, 0, mark, Style{})
	cell, _ := s.CellAt(0, 0)
	//nolint:gosec // Allocation identity is compared without dereferencing either address.
	if cell.content != " "+mark || unsafe.StringData(cell.content[1:]) == unsafe.StringData(mark) {
		t.Fatal("isolated mark on a blank cell did not acquire its own storage")
	}
}
