package ptytest_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/uitest/ptytest"
)

func TestScreenAppliesFullFramesAndCellDiffs(t *testing.T) {
	renderer := grid.NewScreen(8, 2)
	var output bytes.Buffer
	frame := renderer.Frame()
	frame.Text(0, 0, "alpha", grid.Style{})
	frame.Text(0, 1, "beta", grid.Style{})
	if err := renderer.Flush(&output); err != nil {
		t.Fatal(err)
	}

	shown, err := ptytest.NewScreen(ptytest.Size{Cols: 8, Rows: 2})
	if err != nil {
		t.Fatal(err)
	}
	if got := shown.Size(); got != (ptytest.Size{Cols: 8, Rows: 2}) {
		t.Fatalf("screen size = %+v, want 8 columns by 2 rows", got)
	}
	if err := shown.Apply(output.Bytes()); err != nil {
		t.Fatal(err)
	}
	assertScreenRows(t, shown, "alpha   ", "beta    ")

	output.Reset()
	frame = renderer.Frame()
	frame.Text(0, 0, "alpha", grid.Style{})
	frame.Text(0, 1, "BETA", grid.Style{})
	if err := renderer.Flush(&output); err != nil {
		t.Fatal(err)
	}
	if err := shown.Apply(output.Bytes()); err != nil {
		t.Fatal(err)
	}
	assertScreenRows(t, shown, "alpha   ", "BETA    ")
}

func TestScreenAppliesInlineRepaintAndErasure(t *testing.T) {
	renderer := grid.NewInline(8, 3)
	shown, err := ptytest.NewScreen(ptytest.Size{Cols: 8, Rows: 3})
	if err != nil {
		t.Fatal(err)
	}

	flush := func(rows ...string) {
		t.Helper()
		frame := renderer.Frame()
		for y, row := range rows {
			frame.Text(0, y, row, grid.Style{})
		}
		var output bytes.Buffer
		if err := renderer.Flush(&output); err != nil {
			t.Fatal(err)
		}
		if err := shown.Apply(output.Bytes()); err != nil {
			t.Fatal(err)
		}
	}

	flush("one", "two")
	assertScreenRows(t, shown, "one     ", "two     ", "        ")
	flush("ONE")
	assertScreenRows(t, shown, "ONE     ", "        ", "        ")
}

func TestScreenModelsEraseAtAPendingWrapMargin(t *testing.T) {
	shown, err := ptytest.NewScreen(ptytest.Size{Cols: 4, Rows: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err := shown.Apply([]byte("abcd\x1b[K")); err != nil {
		t.Fatal(err)
	}
	assertScreenRows(t, shown, "abc ")
}

func TestInlineKeepsFullWidthASCIIAndWideText(t *testing.T) {
	const width = 8
	renderer := grid.NewInline(width, 2)
	frame := renderer.Frame()
	frame.Text(0, 0, "running!", grid.Style{})
	frame.Text(0, 1, "done中文", grid.Style{})

	var output bytes.Buffer
	if err := renderer.Flush(&output); err != nil {
		t.Fatal(err)
	}
	shown, err := ptytest.NewScreen(ptytest.Size{Cols: width, Rows: 2})
	if err != nil {
		t.Fatal(err)
	}
	if err := shown.Apply(output.Bytes()); err != nil {
		t.Fatal(err)
	}
	assertScreenRows(t, shown, "running!", "done中文")
}

func TestScreenCarriesSplitSequencesAndUTF8(t *testing.T) {
	shown, err := ptytest.NewScreen(ptytest.Size{Cols: 6, Rows: 1})
	if err != nil {
		t.Fatal(err)
	}
	for _, chunk := range [][]byte{
		[]byte("\x1b[1;"),
		[]byte("2H\xe4\xb8"),
		[]byte("\xad"),
	} {
		if err := shown.Apply(chunk); err != nil {
			t.Fatal(err)
		}
	}
	if err := shown.Flush(); err != nil {
		t.Fatal(err)
	}
	if got := shown.At(1, 0); got != "中" {
		t.Fatalf("cell (1,0) = %q, want 中", got)
	}
	if got := shown.At(2, 0); got != "" {
		t.Fatalf("wide-character trailing cell = %q, want empty", got)
	}
}

func TestScreenIgnoresSessionTrafficThatPaintsNoCells(t *testing.T) {
	shown, err := ptytest.NewScreen(ptytest.Size{Cols: 6, Rows: 1})
	if err != nil {
		t.Fatal(err)
	}
	output := "\x1bP$q q\x1b\\\x1b[>31u\x1b[>0q\x1b[5 q\x1b[c\x1b[22;0t\x1b]10;?\x07\x1b_Gi=5,a=q,t=d,f=100;xyz\x1b\\text"
	if err := shown.Apply([]byte(output)); err != nil {
		t.Fatal(err)
	}
	if got := shown.Rows()[0]; got != "text  " {
		t.Fatalf("row = %q, want only painted text", got)
	}
}

func TestScreenReadsShellMetadataBetweenCells(t *testing.T) {
	for _, body := range []string{
		"1;icon", "2;window", "4;0;?", "7;file://host/path", "9;4;1;25", "9;9;C:\\work",
		"5;0;rgb:f/0/0", "6;0;1", "10;?", "11;?", "12;?", "13;?", "14;?", "15;?", "16;?",
		"17;rgb:11/22/33", "18;?", "19;?", "52;c;?", "104", "105;0", "106;0;0",
		"110", "111", "112", "113", "114", "115", "116", "117", "118", "119",
		"133;P;k=i", "133;B", "133;C", "133;D;42", "633;E;an example", "633;P;Cwd=/work",
		"1337;CurrentDir=/work", "1337;SetMark",
	} {
		for _, end := range []string{"\a", "\x1b\\"} {
			shown, err := ptytest.NewScreen(ptytest.Size{Cols: 3, Rows: 1})
			if err != nil {
				t.Fatal(err)
			}
			// A shell's write and a PTY read can split the selector or terminator.
			wire := "a\x1b]" + body + end + "b"
			for i := range len(wire) {
				if err := shown.Apply([]byte(wire[i : i+1])); err != nil {
					t.Fatalf("body %q at byte %d: %v", body, i, err)
				}
			}
			if row := shown.Rows()[0]; row != "ab " {
				t.Fatalf("body %q: row %q", body, row)
			}
		}
	}
}

func TestShellPromptStartRequiresAKnownLeftMargin(t *testing.T) {
	const prompt = "\x1b]133;A\a"
	for _, before := range []string{"", "a\r", "a", "ab", "abc"} {
		shown, err := ptytest.NewScreen(ptytest.Size{Cols: 3, Rows: 2})
		if err != nil {
			t.Fatal(err)
		}
		err = shown.Apply([]byte(before + prompt + ">"))
		if before == "" || before == "a\r" {
			if err != nil || shown.Rows()[0] != ">  " {
				t.Fatalf("prompt at margin after %q: %v, %q", before, err, shown.Rows())
			}
		} else if !errors.Is(err, ptytest.ErrUnsupportedOutput) {
			t.Errorf("prompt inside row after %q: %v", before, err)
		}
	}
}

func TestScreenAppliesRendererScrollOptimization(t *testing.T) {
	const width, height = 20, 6
	renderer := grid.NewScreen(width, height)
	shown, err := ptytest.NewScreen(ptytest.Size{Cols: width, Rows: height})
	if err != nil {
		t.Fatal(err)
	}
	rows := []string{"alpha", "bravo", "charlie", "delta", "echo", "foxtrot"}

	flush := func(lines []string) string {
		t.Helper()
		frame := renderer.Frame()
		for y, line := range lines {
			frame.Text(0, y, line, grid.Style{})
		}
		var output bytes.Buffer
		if err := renderer.Flush(&output); err != nil {
			t.Fatal(err)
		}
		if err := shown.Apply(output.Bytes()); err != nil {
			t.Fatal(err)
		}
		return output.String()
	}

	flush(rows)
	second := append(append([]string(nil), rows[1:]...), "golf")
	if output := flush(second); !strings.Contains(output, "\x1b[1S") {
		t.Fatalf("renderer did not exercise the scroll path: %q", output)
	}
	for y, want := range second {
		if got := strings.TrimRight(shown.Rows()[y], " "); got != want {
			t.Fatalf("row %d = %q, want %q", y, got, want)
		}
	}
}

func TestScreenAppliesBothDirectionsInsideRendererScrollMargins(t *testing.T) {
	const width, height = 20, 6
	renderer := grid.NewScreen(width, height)
	shown, err := ptytest.NewScreen(ptytest.Size{Cols: width, Rows: height})
	if err != nil {
		t.Fatal(err)
	}

	flush := func(lines []string) string {
		t.Helper()
		frame := renderer.Frame()
		for y, line := range lines {
			frame.Text(0, y, line, grid.Style{})
		}
		var output bytes.Buffer
		if err := renderer.Flush(&output); err != nil {
			t.Fatal(err)
		}
		if err := shown.Apply(output.Bytes()); err != nil {
			t.Fatal(err)
		}
		return output.String()
	}

	before := []string{"fixed top", "alpha", "bravo", "charlie", "delta", "fixed bottom"}
	up := []string{"fixed top", "bravo", "charlie", "delta", "echo", "fixed bottom"}
	flush(before)
	if output := flush(up); !strings.Contains(output, "\x1b[2;5r") ||
		!strings.Contains(output, "\x1b[1S") || !strings.Contains(output, "\x1b[r") {
		t.Fatalf("upward region shift was not exercised: %q", output)
	}
	assertTrimmedScreenRows(t, shown, up)

	if output := flush(before); !strings.Contains(output, "\x1b[2;5r") ||
		!strings.Contains(output, "\x1b[1T") || !strings.Contains(output, "\x1b[r") {
		t.Fatalf("downward region shift was not exercised: %q", output)
	}
	assertTrimmedScreenRows(t, shown, before)
}

func TestScreenAppliesEveryDisplayErasureMode(t *testing.T) {
	for _, tc := range []struct {
		name string
		seq  string
		want []string
	}{
		{
			name: "from cursor",
			seq:  "\x1b[2;3H\x1b[J",
			want: []string{"abcd", "ef", ""},
		},
		{
			name: "through cursor",
			seq:  "\x1b[2;3H\x1b[1J",
			want: []string{"", "   h", "ijkl"},
		},
		{
			name: "whole display",
			seq:  "\x1b[2J",
			want: []string{"", "", ""},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			shown, err := ptytest.NewScreen(ptytest.Size{Cols: 4, Rows: 3})
			if err != nil {
				t.Fatal(err)
			}
			if err := shown.Apply([]byte("abcd\x1b[2;1Hefgh\x1b[3;1Hijkl" + tc.seq)); err != nil {
				t.Fatal(err)
			}
			assertTrimmedScreenRows(t, shown, tc.want)
		})
	}
}

func TestScreenClearsAWholeWideGlyphWhenAddressedThroughItsTrail(t *testing.T) {
	shown, err := ptytest.NewScreen(ptytest.Size{Cols: 4, Rows: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err := shown.Apply([]byte("中a\x1b[1;2Hx")); err != nil {
		t.Fatal(err)
	}
	assertScreenRows(t, shown, " xa ")
}

func TestScreenModelsAtomsWiderThanTwoColumns(t *testing.T) {
	shown, err := ptytest.NewScreen(ptytest.Size{Cols: 4, Rows: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err := shown.Apply([]byte("あﾞz")); err != nil {
		t.Fatal(err)
	}
	assertScreenRows(t, shown, "あﾞz")

	// Addressing either continuation clears the complete atom before writing.
	if err := shown.Apply([]byte("\x1b[1;3Hx")); err != nil {
		t.Fatal(err)
	}
	assertScreenRows(t, shown, "  xz")
}

// DECSTBM homes the cursor, including when it restores the full-height region.
func TestMarginsHomeTheCursorAndClearPendingWrap(t *testing.T) {
	for _, sequence := range []string{"\x1b[2;3r", "\x1b[r"} {
		shown, err := ptytest.NewScreen(ptytest.Size{Cols: 4, Rows: 3})
		if err != nil {
			t.Fatal(err)
		}
		if err := shown.Apply([]byte("\x1b[2;1HABCD" + sequence + "X")); err != nil {
			t.Fatal(err)
		}
		assertTrimmedScreenRows(t, shown, []string{"X", "ABCD", ""})
	}
}

func TestScreenRejectsInvalidErasureAndScrollMargins(t *testing.T) {
	shown, err := ptytest.NewScreen(ptytest.Size{Cols: 4, Rows: 3})
	if err != nil {
		t.Fatal(err)
	}
	for _, sequence := range []string{"\x1b[3J", "\x1b[3K", "\x1b[3;2r", "\x1b[1;4r", "\x1b[2;2r", "\x1b[1;2;3r", "\x1b[1:2;3r"} {
		if err := shown.Apply([]byte(sequence)); !errors.Is(err, ptytest.ErrUnsupportedOutput) {
			t.Fatalf("sequence %q gave %v, want ErrUnsupportedOutput", sequence, err)
		}
	}
}

func TestScreenRejectsMalformedControlParametersBeforeActingOnThem(t *testing.T) {
	for _, sequence := range []string{
		"\x1b[xA",
		"\x1b[99999999999C",
		"\x1b[1:xH",
		"\x1b[1:2H", "\x1b[1;2;3f", "\x1b[1;2A", "\x1b[2;1J", "\x1b[2:1S",
	} {
		shown, err := ptytest.NewScreen(ptytest.Size{Cols: 4, Rows: 3})
		if err != nil {
			t.Fatal(err)
		}
		if err := shown.Apply([]byte(sequence)); !errors.Is(err, ptytest.ErrUnsupportedOutput) {
			t.Errorf("sequence %q gave %v, want ErrUnsupportedOutput", sequence, err)
		}
	}
}

func TestScreenRejectsOutputOutsideItsCellSubset(t *testing.T) {
	shown, err := ptytest.NewScreen(ptytest.Size{Cols: 8, Rows: 2})
	if err != nil {
		t.Fatal(err)
	}
	for _, seq := range []string{
		"\x1b]9;8;NAME\a", "\x1b]133;unknown\a", "\x1b]633;unknown\a", "\x1b]50;change-font\a", "\x1b]107;opaque\a", "\x1b]120;opaque\a", "\x1b]7777;opaque\a", "\x1b]+8;;invalid\a", "\x1bPimage payload\x1b\\", "\x1b[?6h", "\x1b[?7l", "\x1b[4h", "\x1b[8;1;1t", "\x1b(0",
		"\x1b]1337;File=inline=1:AAAA\x07", "\x1b_Ga=q,a=T;AAAA\x1b\\", "\x1b_Ga=p,i=1;\x1b\\",
	} {
		if err := shown.Apply([]byte(seq)); !errors.Is(err, ptytest.ErrUnsupportedOutput) {
			t.Fatalf("%q gave %v, want ErrUnsupportedOutput", seq, err)
		}
	}
}

func TestScreenRejectsInvalidSizesAndIncompleteOutput(t *testing.T) {
	if _, err := ptytest.NewScreen(ptytest.Size{}); err == nil {
		t.Fatal("NewScreen accepted a zero size")
	}
	// An in-memory canvas can exceed an ioctl's 16-bit width within the cell budget.
	virtual, err := ptytest.DecodeScreen(ptytest.Size{Cols: 1 << 16, Rows: 1}, "X")
	if err != nil || virtual.At(0, 0) != "X" {
		t.Fatalf("valid virtual geometry: %v", err)
	}
	shown, err := ptytest.NewScreen(ptytest.Size{Cols: 8, Rows: 2})
	if err != nil {
		t.Fatal(err)
	}
	if err := shown.Apply([]byte("\x1b[")); err != nil {
		t.Fatal(err)
	}
	if err := shown.Flush(); !errors.Is(err, ptytest.ErrUnsupportedOutput) {
		t.Fatalf("incomplete output gave %v, want ErrUnsupportedOutput", err)
	}
}

func assertScreenRows(t *testing.T, screen *ptytest.Screen, want ...string) {
	t.Helper()
	got := screen.Rows()
	if len(got) != len(want) {
		t.Fatalf("rows = %d, want %d", len(got), len(want))
	}
	for y := range want {
		if got[y] != want[y] {
			t.Errorf("row %d = %q, want %q", y, got[y], want[y])
		}
	}
}

func assertTrimmedScreenRows(t *testing.T, screen *ptytest.Screen, want []string) {
	t.Helper()
	got := screen.Rows()
	if len(got) != len(want) {
		t.Fatalf("rows = %d, want %d", len(got), len(want))
	}
	for y := range want {
		if trimmed := strings.TrimRight(got[y], " "); trimmed != want[y] {
			t.Errorf("row %d = %q, want %q", y, trimmed, want[y])
		}
	}
}

func TestTabStopsAtTheLastColumnOfItsRow(t *testing.T) {
	// With no further tab stop the cursor belongs at the last column, not one past
	// it: one past is where the next character wraps onto a row nothing moved to.
	screen, err := ptytest.NewScreen(ptytest.Size{Cols: 8, Rows: 2})
	if err != nil {
		t.Fatal(err)
	}
	if err := screen.Apply([]byte("\x1b[1;7H\tX")); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	rows := screen.Rows()
	if len(rows) != 2 {
		t.Fatalf("rows = %q", rows)
	}
	if strings.TrimRight(rows[1], " ") != "" {
		t.Fatalf("tab wrapped onto the next row: %q", rows)
	}
	if want := "       X"; rows[0] != want {
		t.Fatalf("row 0 = %q, want %q", rows[0], want)
	}
}

func TestScreenBoundsItsCellStoreBeforeAllocation(t *testing.T) {
	const cols = 1024
	_, err := ptytest.NewScreen(ptytest.Size{Cols: cols, Rows: grid.MaxTerminalCells/cols + 1})
	if !errors.Is(err, grid.ErrInvalidTerminalSize) {
		t.Fatalf("oversized screen: %v", err)
	}
}

func TestScreenBoundsEachGraphemeIndependentlyOfReadBoundaries(t *testing.T) {
	const limit = 64 << 10
	prefix := "ab" + strings.Repeat("\u0301", limit/2-1)
	// The cluster starting at b fits before the final combining mark and then
	// exceeds the bound. The complete a stays visible either way.
	for _, chunks := range [][]string{{prefix + "\u0301"}, {prefix, "\u0301"}} {
		shown, err := ptytest.NewScreen(ptytest.Size{Cols: 4, Rows: 1})
		if err != nil {
			t.Fatal(err)
		}
		for _, chunk := range chunks {
			err = shown.Apply([]byte(chunk))
			if err != nil {
				break
			}
		}
		if !errors.Is(err, ptytest.ErrUnsupportedOutput) || shown.At(0, 0) != "a" {
			t.Fatalf("in %d chunks, oversized grapheme error=%v, prefix=%q", len(chunks), err, shown.At(0, 0))
		}
	}
}
