package grid_test

import (
	"bytes"
	"errors"
	"image"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

type drawable struct {
	rows int
	draw func(grid.View)
}

func (d drawable) HeightForWidth(int) int { return d.rows }

func (d drawable) Draw(view grid.View) {
	if d.draw != nil {
		d.draw(view)
	}
}

func content(rows int, draw func(grid.View)) grid.Drawable {
	return drawable{rows: rows, draw: draw}
}

func inline(t *testing.T, i *grid.Inline, cursor grid.Cursor, draw func(grid.View), contents ...grid.Frozen) string {
	t.Helper()
	v := i.Frame()
	if cursor.Visible {
		v.PlaceCursor(cursor.Pos.X, cursor.Pos.Y, cursor.Style)
	}
	if draw != nil {
		draw(v)
	}
	var buf bytes.Buffer
	if err := i.Flush(&buf, contents...); err != nil {
		t.Fatalf("Flush: %v", err)
	}
	out := buf.String()
	if out == "" {
		return ""
	}
	if !strings.HasPrefix(out, "\x1b[?2026h") || !strings.HasSuffix(out, "\x1b[?2026l") {
		t.Fatalf("frame is not wrapped for atomic application: %q", out)
	}
	return strings.TrimSuffix(strings.TrimPrefix(out, "\x1b[?2026h"), "\x1b[?2026l")
}

func lines(rows ...string) func(grid.View) {
	return func(v grid.View) {
		for y, row := range rows {
			v.Text(0, y, row, grid.Style{})
		}
	}
}

func TestAnInlineBlockIsAsTallAsWhatWasDrawn(t *testing.T) {
	i := grid.NewInline(10, 10)
	got := inline(t, i, grid.Cursor{}, lines("ab", "cd"))
	want := "\x1b]8;;\x1b\\\x1b[0m\r\x1b[K" + strings.Repeat(" ", 20) +
		"\r\x1b[1Aab        \r\x1b[1Bcd        \r\x1b[?25l"
	if got != want {
		t.Fatalf("frame  = %q\nwant   = %q", got, want)
	}
}

func TestAnInlineFrameNeverAddressesTheTerminalAbsolutely(t *testing.T) {
	i := grid.NewInline(10, 6)
	var all strings.Builder
	all.WriteString(inline(t, i, grid.Cursor{}, lines("one")))
	all.WriteString(inline(t, i, grid.Cursor{}, lines("one", "two", "three")))
	frozen := captureInline(t, i, content(1, func(v grid.View) { v.Text(0, 0, "done", grid.Style{}) }))
	all.WriteString(inline(t, i, grid.Cursor{Visible: true}, lines("one", "two"), frozen))
	all.WriteString(inline(t, i, grid.Cursor{}, lines("one")))
	all.WriteString(inline(t, i, grid.Cursor{}, nil))

	forbidden := map[byte]string{
		'H': "absolute cursor position",
		'f': "absolute cursor position",
		'J': "erase display",
		'r': "a scrolling region",
		'S': "scroll up",
		'T': "scroll down",
	}
	for _, final := range csiFinals(all.String()) {
		if what, bad := forbidden[final]; bad {
			t.Errorf("an inline frame used %s (CSI %c), which assumes it knows where it is",
				what, final)
		}
	}
}

func csiFinals(s string) []byte {
	var out []byte
	for i := 0; i+1 < len(s); i++ {
		if s[i] != 0x1b || s[i+1] != '[' {
			continue
		}
		j := i + 2
		for j < len(s) && s[j] >= 0x20 && s[j] <= 0x3f {
			j++
		}
		if j < len(s) {
			out = append(out, s[j])
		}
		i = j
	}
	return out
}

func TestAnIdleInlineFrameIsSilent(t *testing.T) {
	i := grid.NewInline(10, 4)
	inline(t, i, grid.Cursor{}, lines("ab"))
	if got := inline(t, i, grid.Cursor{}, lines("ab")); got != "" {
		t.Fatalf("an unchanged frame wrote %q", got)
	}
}

func TestOnlyTheRowsThatChangedAreRewritten(t *testing.T) {
	i := grid.NewInline(10, 4)
	inline(t, i, grid.Cursor{}, lines("keep", "change"))

	got := inline(t, i, grid.Cursor{}, lines("keep", "changed"))
	want := "\x1b]8;;\x1b\\\x1b[0m" + "\r" + "\x1b[1A\x1b[1B" + "changed   " + "\r"
	if got != want {
		t.Fatalf("frame  = %q\nwant   = %q", got, want)
	}
	if strings.Contains(got, "keep") {
		t.Error("a row that did not change was rewritten")
	}
}

func TestEveryFrameStartsFromTheTopOfTheBlock(t *testing.T) {
	i := grid.NewInline(10, 6)
	inline(t, i, grid.Cursor{}, lines("a", "b", "c", "d"))
	got := inline(t, i, grid.Cursor{}, lines("a", "b", "c", "D"))
	if !strings.HasPrefix(got, "\x1b]8;;\x1b\\\x1b[0m"+"\r"+"\x1b[3A") {
		t.Fatalf("frame = %q, want it to climb the three rows back to the block's top", got)
	}
}

func TestABlockThatGotShorterErasesTheRowsItGaveUp(t *testing.T) {
	i := grid.NewInline(10, 4)
	inline(t, i, grid.Cursor{}, lines("ab", "cd"))

	got := inline(t, i, grid.Cursor{}, lines("ab"))
	want := "\x1b]8;;\x1b\\\x1b[0m" + "\r" + "\x1b[1A" + "\r\n" + "\x1b[K" + "\x1b[1A"
	if got != want {
		t.Fatalf("frame  = %q\nwant   = %q", got, want)
	}
	if got := inline(t, i, grid.Cursor{}, lines("AB")); !strings.HasPrefix(got, "\x1b]8;;\x1b\\\x1b[0m"+"\rAB") {
		t.Fatalf("the frame after a shrink = %q, want it to start at the block's one row", got)
	}
}

func TestABlockThatEmptiedGivesUpEveryRow(t *testing.T) {
	i := grid.NewInline(10, 4)
	inline(t, i, grid.Cursor{}, lines("ab", "cd"))
	got := inline(t, i, grid.Cursor{}, nil)
	want := "\x1b]8;;\x1b\\\x1b[0m" + "\r" + "\x1b[1A" + "\x1b[K" + "\r\n" + "\x1b[K" + "\x1b[1A"
	if got != want {
		t.Fatalf("frame  = %q\nwant   = %q", got, want)
	}
}

func TestABlockIsTallEnoughToHoldTheCursor(t *testing.T) {
	i := grid.NewInline(10, 6)
	got := inline(t, i, grid.Cursor{Visible: true, Pos: image.Pt(0, 2)}, lines("ab"))
	want := "\x1b]8;;\x1b\\\x1b[0m\r\x1b[K" + strings.Repeat(" ", 30) +
		"\r\x1b[2Aab        \r" + strings.Repeat("\x1b[1B          \r", 2) + "\x1b[0 q\x1b[?25h"
	if got != want {
		t.Fatalf("frame  = %q\nwant   = %q", got, want)
	}
}

func TestTheCursorIsPlacedRelativeToTheBlock(t *testing.T) {
	i := grid.NewInline(10, 6)
	got := inline(t, i, grid.Cursor{Visible: true, Pos: image.Pt(2, 1)}, lines("ab", "cdef"))
	if !strings.HasSuffix(got, "\r"+"\x1b[0 q"+"\x1b[2C"+"\x1b[?25h") {
		t.Fatalf("frame = %q, want the caret placed by moving across the block's last row", got)
	}
}

func TestAnUnmovedCursorIsNotRestated(t *testing.T) {
	i := grid.NewInline(10, 6)
	at := grid.Cursor{Visible: true, Pos: image.Pt(2, 0)}
	inline(t, i, at, lines("abcd"))
	if got := inline(t, i, at, lines("abcd")); got != "" {
		t.Fatalf("a still caret wrote %q", got)
	}
	got := inline(t, i, grid.Cursor{Visible: true, Pos: image.Pt(3, 0)}, lines("abcd"))
	if got != "\x1b]8;;\x1b\\\x1b[0m"+"\r"+"\x1b[3C" {
		t.Fatalf("frame = %q, want just the move", got)
	}
}

func TestInlineCursorStyleIsDiffedWithoutRestartingAnIdleCursor(t *testing.T) {
	i := grid.NewInline(10, 2)
	bar := grid.Cursor{
		Visible: true, Pos: image.Pt(1, 0),
		Style: grid.CursorStyle{Shape: grid.CursorBar, Blink: true},
	}
	if first := inline(t, i, bar, lines("ab")); !strings.Contains(first, "\x1b[5 q") {
		t.Fatalf("first frame = %q, want a blinking bar", first)
	}
	if idle := inline(t, i, bar, lines("ab")); idle != "" {
		t.Fatalf("unchanged cursor wrote %q", idle)
	}
	bar.Style.Blink = false
	if changed := inline(t, i, bar, lines("ab")); changed != "\x1b]8;;\x1b\\\x1b[0m"+"\r"+"\x1b[6 q"+"\x1b[1C" {
		t.Fatalf("blink change = %q, want only style and re-anchor", changed)
	}
}

func TestWritingCellsReAnchorsTheCursor(t *testing.T) {
	i := grid.NewInline(10, 6)
	at := grid.Cursor{Visible: true, Pos: image.Pt(1, 0)}
	inline(t, i, at, lines("ab"))
	got := inline(t, i, at, lines("xy"))
	want := "\x1b]8;;\x1b\\\x1b[0m" + "\r" + "xy        " + "\r" + "\x1b[1C"
	if got != want {
		t.Fatalf("frame  = %q\nwant   = %q", got, want)
	}
}

func TestPrintedRowsGoAboveTheBlock(t *testing.T) {
	i := grid.NewInline(10, 6)
	inline(t, i, grid.Cursor{}, lines("prompt"))

	frozen := captureInline(t, i, content(1, func(v grid.View) { v.Text(0, 0, "done", grid.Style{}) }))
	got := inline(t, i, grid.Cursor{}, lines("prompt"), frozen)
	want := "\x1b]8;;\x1b\\\x1b[0m" + "\r" + "done" + "\x1b[K" +
		"\r\n\x1b[K          \rprompt    \r"
	if got != want {
		t.Fatalf("frame  = %q\nwant   = %q", got, want)
	}
}

func TestPrintedRowsEndAtTheDefaultStyleWithNoLinkOpen(t *testing.T) {
	i := grid.NewInline(10, 6)
	inline(t, i, grid.Cursor{}, lines("prompt"))
	frozen := captureInline(t, i, content(1, func(v grid.View) {
		v.Text(0, 0, "said", grid.Style{BG: grid.RGBColor(0x20, 0x40, 0x60)})
		v.Link(0, 0, 4, "https://example.test/said")
	}))
	got := inline(t, i, grid.Cursor{}, lines("prompt"), frozen)
	if want := "said" + "\x1b]8;;\x1b\\" + "\x1b[0m" + "\x1b[K"; !strings.Contains(got, want) {
		t.Fatalf("frame = %q, want the printed row to end with %q", got, want)
	}
}

func TestPrintedRowsAreWrittenOnce(t *testing.T) {
	i := grid.NewInline(10, 6)
	inline(t, i, grid.Cursor{}, lines("prompt"))
	frozen := captureInline(t, i, content(1, func(v grid.View) { v.Text(0, 0, "done", grid.Style{}) }))
	inline(t, i, grid.Cursor{}, lines("prompt"), frozen)

	if got := inline(t, i, grid.Cursor{}, lines("prompt")); got != "" {
		t.Fatalf("the frame after a print wrote %q", got)
	}
}

func TestPrintingRewritesTheBlockItPushedDown(t *testing.T) {
	i := grid.NewInline(10, 6)
	inline(t, i, grid.Cursor{}, lines("one", "two"))

	frozen := captureInline(t, i, content(1, func(v grid.View) { v.Text(0, 0, "said", grid.Style{}) }))
	got := inline(t, i, grid.Cursor{}, lines("one", "two"), frozen)
	if !strings.Contains(got, "one") || !strings.Contains(got, "two") {
		t.Fatalf("frame = %q, want the whole block rewritten below the printed row", got)
	}
}

func TestPrintingTakesTheRowsTheBlockNoLongerReaches(t *testing.T) {
	i := grid.NewInline(10, 8)
	inline(t, i, grid.Cursor{}, lines("a", "b", "c"))

	frozen := captureInline(t, i, content(1, func(v grid.View) { v.Text(0, 0, "said", grid.Style{}) }))
	got := inline(t, i, grid.Cursor{}, lines("a"), frozen)
	want := "\x1b]8;;\x1b\\\x1b[0m" + "\r" + "\x1b[2A" +
		"said" + "\x1b[K" + "\r\n" +
		"\x1b[K          \ra         \r\r\n\x1b[K" +
		"\x1b[1A"
	if got != want {
		t.Fatalf("frame  = %q\nwant   = %q", got, want)
	}
}

func TestEveryPrintedRowIsPrinted(t *testing.T) {
	i := grid.NewInline(10, 4)
	frozen := captureInline(t, i, content(3, func(v grid.View) {
		v.Text(0, 0, "first", grid.Style{})
		v.Text(0, 2, "third", grid.Style{})
	}))
	got := inline(t, i, grid.Cursor{}, nil, frozen)
	want := "\x1b]8;;\x1b\\\x1b[0m" + "\r" +
		"first" + "\x1b[K" + "\r\n" +
		"\x1b[K" + "\r\n" +
		"third" + "\x1b[K" + "\r\n" +
		"\x1b[?25l"
	if got != want {
		t.Fatalf("frame  = %q\nwant   = %q", got, want)
	}
}

func TestPrintingNothingIsNotAFrame(t *testing.T) {
	i := grid.NewInline(10, 4)
	inline(t, i, grid.Cursor{}, lines("ab"))
	frozen := captureInline(t, i, content(0, func(v grid.View) { v.Text(0, 0, "never", grid.Style{}) }))
	if got := inline(t, i, grid.Cursor{}, lines("ab"), frozen); got != "" {
		t.Fatalf("printing no rows wrote %q", got)
	}
}

func TestPrintedRowsAreClippedToTheBlocksWidth(t *testing.T) {
	i := grid.NewInline(6, 4)
	frozen := captureInline(t, i, content(1, func(v grid.View) { v.Text(0, 0, "far too long", grid.Style{}) }))
	got := inline(t, i, grid.Cursor{}, nil, frozen)
	if !strings.Contains(got, "far to"+"\r\n") {
		t.Fatalf("frame = %q, want the printed row clipped to six columns", got)
	}
	if strings.Contains(got, "far to"+"\x1b[K") {
		t.Fatalf("frame = %q erases the rightmost cell after filling the row", got)
	}
	if strings.Contains(got, "long") {
		t.Fatalf("frame = %q, want nothing past the block's width", got)
	}
}

func TestAnInlineBlockCannotOutgrowTheRoomItWasGiven(t *testing.T) {
	i := grid.NewInline(10, 2)
	got := inline(t, i, grid.Cursor{}, lines("one", "two", "three", "four"))
	if strings.Contains(got, "three") || strings.Contains(got, "four") {
		t.Fatalf("frame = %q, want nothing past the two rows there was room for", got)
	}
	if !strings.Contains(got, "one       \r\x1b[1Btwo       ") {
		t.Fatalf("frame = %q, want exactly two full-width rows", got)
	}
}

func TestAResizeRewritesTheWholeBlock(t *testing.T) {
	i := grid.NewInline(10, 4)
	inline(t, i, grid.Cursor{}, lines("ab", "cd"))
	i.Resize(12, 4)
	got := inline(t, i, grid.Cursor{}, lines("ab", "cd"))
	if !strings.Contains(got, "ab") || !strings.Contains(got, "cd") {
		t.Fatalf("frame = %q, want the whole block rewritten after a resize", got)
	}
}

func TestFinishLeavesTheCursorBelowTheBlock(t *testing.T) {
	i := grid.NewInline(10, 4)
	inline(t, i, grid.Cursor{Visible: true, Pos: image.Pt(1, 0)}, lines("ab", "cd"))

	var buf bytes.Buffer
	if err := i.Finish(&buf); err != nil {
		t.Fatalf("Finish: %v", err)
	}
	want := "\r\n\r\n" + "\x1b]8;;\x1b\\\x1b[0m" + "\x1b[0 q" + "\x1b[?25h"
	if got := buf.String(); got != want {
		t.Fatalf("Finish  = %q\nwant    = %q", got, want)
	}
}

func TestFinishingAnEmptyBlockJustHandsTheCursorBack(t *testing.T) {
	i := grid.NewInline(10, 4)
	var buf bytes.Buffer
	if err := i.Finish(&buf); err != nil {
		t.Fatalf("Finish: %v", err)
	}
	if got := buf.String(); got != "\x1b]8;;\x1b\\\x1b[0m"+"\x1b[0 q"+"\x1b[?25h" {
		t.Fatalf("Finish = %q", got)
	}
}

func TestFinishingABlockThatIsAlreadyFinishedWritesNothing(t *testing.T) {
	i := grid.NewInline(10, 4)
	v := i.Frame()
	v.Text(0, 0, "prompt", grid.Style{})
	var frame bytes.Buffer
	if err := i.Flush(&frame); err != nil {
		t.Fatalf("Flush: %v", err)
	}

	var first bytes.Buffer
	if err := i.Finish(&first); err != nil {
		t.Fatalf("Finish: %v", err)
	}
	if first.Len() == 0 {
		t.Fatal("finishing a live block wrote nothing")
	}
	var second bytes.Buffer
	if err := i.Finish(&second); err != nil {
		t.Fatalf("Finish again: %v", err)
	}
	if second.Len() != 0 {
		t.Fatalf("finishing an already finished block wrote %q", second.String())
	}
}

func TestFailedInlineFinishEndsTheSession(t *testing.T) {
	i := grid.NewInline(10, 4)
	inline(t, i, grid.Cursor{Visible: true, Pos: image.Pt(1, 0)}, lines("ab", "cd"))
	if err := i.Finish(&failWriter{}); !errors.Is(err, errWrite) {
		t.Fatalf("Finish = %v", err)
	}
	var out bytes.Buffer
	if err := i.Finish(&out); !errors.Is(err, errWrite) || out.Len() != 0 {
		t.Fatalf("Finish resumed: %v %q", err, out.String())
	}
	i.Invalidate()
	i.Frame().Text(0, 0, "next", grid.Style{})
	if err := i.Flush(&out); !errors.Is(err, errWrite) || out.Len() != 0 {
		t.Fatalf("Flush resumed: %v %q", err, out.String())
	}
}

func TestFailedInlineFlushCannotReuseAnUncertainAnchor(t *testing.T) {
	i := grid.NewInline(10, 8)
	inline(t, i, grid.Cursor{}, lines("live"))
	v := i.Frame()
	v.PlaceCursor(0, 3, grid.CursorStyle{})
	v.Text(0, 0, "live", grid.Style{})
	if err := i.Flush(&failWriter{}); !errors.Is(err, errWrite) {
		t.Fatalf("Flush = %v", err)
	}
	var out bytes.Buffer
	if err := i.Flush(&out); !errors.Is(err, errWrite) || out.Len() != 0 {
		t.Fatalf("anchor reused: %v %q", err, out.String())
	}
}

func TestABlockDrawnAgainCanBeFinishedAgain(t *testing.T) {
	i := grid.NewInline(10, 4)
	v := i.Frame()
	v.Text(0, 0, "prompt", grid.Style{})
	var frame bytes.Buffer
	if err := i.Flush(&frame); err != nil {
		t.Fatalf("Flush: %v", err)
	}
	if err := i.Finish(&bytes.Buffer{}); err != nil {
		t.Fatalf("Finish: %v", err)
	}

	v = i.Frame()
	v.Text(0, 0, "again", grid.Style{})
	var redrawn bytes.Buffer
	if err := i.Flush(&redrawn); err != nil {
		t.Fatalf("Flush after finishing: %v", err)
	}
	if redrawn.Len() == 0 {
		t.Fatal("the block drew nothing after being finished and drawn again")
	}
	var last bytes.Buffer
	if err := i.Finish(&last); err != nil {
		t.Fatalf("Finish after redrawing: %v", err)
	}
	if last.Len() == 0 {
		t.Fatal("a block that was drawn again was not finished again")
	}
}

func TestFailedInlinePrintReportsFailureWithoutRetry(t *testing.T) {
	i := grid.NewInline(10, 4)
	frozen := captureInline(t, i, content(1, func(v grid.View) { v.Text(0, 0, "said", grid.Style{}) }))
	i.Frame().Text(0, 0, "prompt", grid.Style{})
	if err := i.Flush(failing{}, frozen); !errors.Is(err, errNope) {
		t.Fatalf("Flush = %v", err)
	}
	var out bytes.Buffer
	if err := i.Flush(&out); !errors.Is(err, errNope) || out.Len() != 0 {
		t.Fatalf("Print retried: %v %q", err, out.String())
	}
}

type failing struct{}

func (failing) Write([]byte) (int, error) { return 0, errNope }

var errNope = errors.New("no")

func TestInlineStyleAndLinksSurviveARow(t *testing.T) {
	i := grid.NewInline(20, 3)
	got := inline(t, i, grid.Cursor{}, func(v grid.View) {
		v.Text(0, 0, "plain", grid.Style{})
		v.Text(5, 0, "loud", grid.Style{Attr: grid.Bold})
	})
	if !strings.Contains(got, "plain") || !strings.Contains(got, "loud") {
		t.Fatalf("frame = %q", got)
	}
	if !strings.Contains(got, "\x1b[0;1m") {
		t.Fatalf("frame = %q, want the bold run stated", got)
	}
	if !strings.Contains(got, "loud"+"\x1b[0m") {
		t.Fatalf("frame = %q, want the row to end at the default style", got)
	}
}

func TestInlineSizeIsTheRoomItWasGiven(t *testing.T) {
	i := grid.NewInline(30, 5)
	if w, h := i.Size(); w != 30 || h != 5 {
		t.Fatalf("Size = %d, %d", w, h)
	}
	i.Resize(20, 3)
	if w, h := i.Size(); w != 20 || h != 3 {
		t.Fatalf("Size after a resize = %d, %d", w, h)
	}
}

func TestFullWidthInlineRowsKeepTheirRightmostCell(t *testing.T) {
	// After the last column the cursor still stands on it, so an erase would remove that
	// cell.
	i := grid.NewInline(4, 3)
	got := inline(t, i, grid.Cursor{}, lines("abcd", "efgh"))
	if strings.Contains(got, "abcd"+"\x1b[K") || strings.Contains(got, "efgh"+"\x1b[K") {
		t.Fatalf("frame = %q erases a rightmost cell after filling its row", got)
	}
	if !strings.Contains(got, "abcd\r\x1b[1Befgh\r") {
		t.Fatalf("frame = %q, want both complete rows with a cursor barrier between them", got)
	}
	for at := range got {
		if got[at] == '\n' && (at == 0 || got[at-1] != '\r') {
			t.Fatalf("frame = %q has a newline at %d with no carriage return before it", got, at)
		}
	}
}

func TestFullWidthInlineRowsUseCellGeometryWithStylesAndLinks(t *testing.T) {
	i := grid.NewInline(4, 2)
	got := inline(t, i, grid.Cursor{}, func(v grid.View) {
		v.Text(0, 0, "ab", grid.Style{})
		v.Text(2, 0, "cd", grid.Style{Attr: grid.Bold})
		v.Link(0, 0, 4, "https://example.test/full")
	})
	start := strings.Index(got, "ab")
	if start < 0 {
		t.Fatalf("frame = %q, want the complete row", got)
	}
	if strings.Contains(got[start:], "\x1b[K") {
		t.Fatalf("frame = %q erases a styled, linked row after filling its cells", got)
	}
	if !strings.Contains(got, "https://example.test/full") || !strings.Contains(got, "cd") {
		t.Fatalf("frame = %q, want the complete linked and styled row", got)
	}
}

func captureInline(tb testing.TB, canvas *grid.Inline, body grid.Drawable) grid.Frozen {
	tb.Helper()
	width, _ := canvas.Size()
	frozen, err := grid.Capture(grid.CaptureConfig{Width: width, Content: body})
	testcheck.NoError(tb, err)
	return frozen
}
