package text_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/gridtest"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

// styled writes a line as its spans, each as its text and what it is drawn in, so
// a test can state what colour something came out.
func styled(l text.Line) string {
	var b strings.Builder
	for _, s := range l {
		b.WriteString("[")
		b.WriteString(s.Text)
		b.WriteString(" ")
		b.WriteString(look(s.Style))
		b.WriteString("]")
	}
	return b.String()
}

// attrNames are the six a cell carries, in the order a look reads them out.
var attrNames = []struct {
	bit  grid.Attr
	name string
}{
	{grid.Bold, "bold"},
	{grid.Dim, "dim"},
	{grid.Italic, "italic"},
	{grid.Underline, "underline"},
	{grid.Reverse, "reverse"},
	{grid.Strike, "strike"},
}

func look(s grid.Style) string {
	var b strings.Builder
	for _, attr := range attrNames {
		if s.Attr.Has(attr.bit) {
			b.WriteString(attr.name)
			b.WriteString(" ")
		}
	}
	b.WriteString(colour(s.FG))
	b.WriteString(" on ")
	b.WriteString(colour(s.BG))
	return b.String()
}

func colour(c grid.Color) string {
	if c.Default() {
		return "default"
	}
	rgb := c.RGB()
	return hex(rgb.R) + hex(rgb.G) + hex(rgb.B)
}

func hex(v uint8) string {
	const digits = "0123456789abcdef"
	return string([]byte{digits[v>>4], digits[v&0xf]})
}

func decode(t *testing.T, s string) []string {
	t.Helper()
	out := make([]string, 0, 4)
	for _, l := range text.Decode(s, grid.Style{}) {
		out = append(out, styled(l))
	}
	return out
}

func TestOutputIsReadBackAsTheColoursItWasWrittenIn(t *testing.T) {
	got := decode(t, "plain \x1b[31mred\x1b[0m again")
	want := []string{"[plain  default on default][red 800000 on default][ again default on default]"}
	if len(got) != 1 || got[0] != want[0] {
		t.Fatalf("read %q, want %q", got, want)
	}
}

func TestEveryWayOfNamingAColourReadsAsTheSameColour(t *testing.T) {
	// The three the wire has: one of the sixteen, an index into the palette, and
	// the channels themselves — in both the spelling the standard asks for and the
	// one everything actually writes.
	for _, seq := range []string{
		"\x1b[38;2;255;0;0m", "\x1b[38:2::255:0:0m", "\x1b[38:2:255:0:0m", "\x1b[38;5;9m", "\x1b[91m",
	} {
		lines := text.Decode(seq+"x", grid.Style{})
		if len(lines) != 1 || len(lines[0]) != 1 {
			t.Fatalf("%q came out as %v", seq, lines)
		}
		if got := lines[0][0].Style.FG; got.Default() || got.RGB() != (grid.RGB{R: 255}) {
			t.Errorf("%q is %v, want red", seq, colour(got))
		}
	}
}

func TestAMalformedColourTakesItsOwnParametersWithIt(t *testing.T) {
	// The channels of a colour that could not be read must not be left to be read
	// as attributes: "38;2;999;0;0;1" would otherwise turn the text bold, which is
	// a defect nobody would connect to the colour.
	lines := text.Decode("\x1b[38;2;999;0;0mx", grid.Style{})
	if got := lines[0][0].Style; got.Attr != 0 || !got.FG.Default() {
		t.Fatalf("a malformed colour left %v", look(got))
	}
}

func TestAnAttributeIsTurnedOffByTheParameterThatTurnsItOff(t *testing.T) {
	got := decode(t, "\x1b[1;3mboth\x1b[22mitalic\x1b[mplain")
	want := "[both bold italic default on default][italic italic default on default]" +
		"[plain default on default]"
	if got[0] != want {
		t.Fatalf("read %q, want %q", got[0], want)
	}
}

func TestTheStyleAnInterfaceChoseSurvivesTheOutputRecolouringItself(t *testing.T) {
	// Output drawn inside a themed pane is the pane's body style until something in
	// it says otherwise, and "default foreground" goes back to the pane's rather
	// than to the terminal's.
	base := grid.Style{FG: grid.RGBColor(0x11, 0x22, 0x33)}
	lines := text.Decode("a\x1b[32mb\x1b[39mc", base)
	line := lines[0]
	if len(line) != 3 {
		t.Fatalf("read %d spans, want 3: %s", len(line), styled(line))
	}
	if line[0].Style != base || line[2].Style != base {
		t.Fatalf("the base style did not survive: %s", styled(line))
	}
	if line[1].Style.FG.Default() {
		t.Fatal("the colour the output asked for was dropped")
	}
}

func TestASequenceNothingCanShowIsDroppedRatherThanPrinted(t *testing.T) {
	// A cursor movement, a title, a hyperlink, a charset selection and a sequence
	// that never ended. None of them is text, and none of them may reach a cell.
	got := decode(t, "a\x1b[2Kb\x1b]0;title\x07c\x1b(Bde\x1b[")
	if len(got) != 1 || got[0] != "[abcde default on default]" {
		t.Fatalf("read %q", got)
	}
}

// TestACarriageReturnStartsTheLineOver: progress output redraws one line, and
// keeping every redraw would run them together until the line budget refused
// the command's output.
func TestACarriageReturnStartsTheLineOver(t *testing.T) {
	for _, test := range []struct {
		source string
		want   []string
	}{
		{"progress 1\rprogress 2\rdone\n", []string{"[done default on default]"}},
		{"a long line\rshort\n", []string{"[short default on default]"}},
		{"one\r\ntwo\r\n", []string{"[one default on default]", "[two default on default]"}},
		{"kept\r", []string{"[kept default on default]"}},
		{"kept\r\x1b[31m\x00\nnext", []string{"[kept default on default]", "[next 800000 on default]"}},
		{"\x1b[31m10%\r\x1b[2K100%", []string{"[100% 800000 on default]"}},
	} {
		for split := 0; split <= len(test.source); split++ {
			var decoder text.Decoder
			var got []string
			for _, chunk := range []string{test.source[:split], test.source[split:]} {
				lines := feedDecoder(t, &decoder, chunk)
				for _, line := range lines {
					got = append(got, styled(line))
				}
			}
			lines, err := decoder.Flush()
			if err != nil {
				t.Fatal(err)
			}
			for _, line := range lines {
				got = append(got, styled(line))
			}
			if !slices.Equal(got, test.want) {
				t.Fatalf("%q split at %d read %q, want %q", test.source, split, got, test.want)
			}
		}
	}
}

func TestALineEndsWhereTheOutputSaidItDoes(t *testing.T) {
	got := decode(t, "one\ntwo\n")
	if len(got) != 2 {
		t.Fatalf("read %d lines, want 2: %q", len(got), got)
	}
	// A trailing newline ends the last line and does not start another: a stream
	// that stopped there has nothing open.
	if got := decode(t, "one\n\nthree"); len(got) != 3 || got[1] != "" {
		t.Fatalf("a blank line came out as %q", got)
	}
}

func TestAStreamIsReadTheSameWayHoweverItArrives(t *testing.T) {
	// The whole point of the decoder over the function: a chunk boundary can fall
	// anywhere, including inside a sequence, and none of it changes the answer.
	whole := "中 \x1b[1mbold\x1b[0m and \x1b[38;5;33m蓝色\x1b[0m\nsecond line\n"
	want := text.Decode(whole, grid.Style{})

	for size := 1; size <= len(whole); size++ {
		var d text.Decoder
		var got []text.Line
		for i := 0; i < len(whole); i += size {
			got = append(got, feedDecoder(t, &d, whole[i:min(i+size, len(whole))])...)
		}
		got = append(got, flushDecoder(t, &d)...)
		if len(got) != len(want) {
			t.Fatalf("in chunks of %d: %d lines, want %d", size, len(got), len(want))
		}
		for i := range got {
			if styled(got[i]) != styled(want[i]) {
				t.Fatalf("in chunks of %d, line %d is %s, want %s",
					size, i, styled(got[i]), styled(want[i]))
			}
		}
	}
}

func TestMalformedUTF8BecomesReplacementText(t *testing.T) {
	lines := text.Decode("before \xff after", grid.Style{})
	if got := lines[0].String(); got != "before \ufffd after" {
		t.Fatalf("malformed UTF-8 decoded as %q", got)
	}
}

func TestTheLineStillArrivingIsThereToBeDrawn(t *testing.T) {
	var d text.Decoder
	if lines := feedDecoder(t, &d, "half a li"); len(lines) != 0 {
		t.Fatalf("a line nothing ended was handed over: %q", lines)
	}
	if got := d.Open().String(); got != "half a li" {
		t.Fatalf("the open line is %q", got)
	}
	if lines := feedDecoder(t, &d, "ne\n"); len(lines) != 1 || lines[0].String() != "half a line" {
		t.Fatalf("the line finished as %q", lines)
	}
	if got := d.Open(); len(got) != 0 {
		t.Fatalf("something was left open: %q", got.String())
	}

	// Output that stopped without a newline is still output, and Flush is what says
	// nothing more is coming.
	feedDecoder(t, &d, "no newline")
	if lines := flushDecoder(t, &d); len(lines) != 1 || lines[0].String() != "no newline" {
		t.Fatalf("flushed %q", lines)
	}
	if lines := flushDecoder(t, &d); len(lines) != 0 {
		t.Fatal("flushing twice invented a line")
	}
}

func TestDecoderResetStartsAFreshStreamWithItsConfiguredBase(t *testing.T) {
	base := grid.Style{FG: grid.RGBColor(0x11, 0x22, 0x33)}
	decoder := text.Decoder{Base: base}
	feedDecoder(t, &decoder, "\x1b[31mold")
	decoder.Reset()
	if open := decoder.Open(); len(open) != 0 {
		t.Fatalf("reset decoder retained %q", open.String())
	}
	lines := feedDecoder(t, &decoder, "new\n")
	if len(lines) != 1 || len(lines[0]) != 1 || lines[0][0].Text != "new" || lines[0][0].Style != base {
		t.Fatalf("fresh stream = %#v, want one line in the configured base style", lines)
	}
}

func TestASequenceThatNeverEndsIsNotHeldForEver(t *testing.T) {
	var d text.Decoder
	feedDecoder(t, &d, "\x1b]0;"+strings.Repeat("x", 1<<17))
	// Dropped rather than held: the decoder is reading again rather than sitting on
	// a buffer that only grows. It is still reading that sequence, though, because
	// that is what the bytes say — a control string's body does not become text
	// because a read ended in the middle of it.
	if lines := feedDecoder(t, &d, "still the title\n"); len(lines) != 0 {
		t.Fatalf("a refused command's body read as %q", lines)
	}
	if lines := feedDecoder(t, &d, "\x07after\n"); len(lines) != 1 || lines[0].String() != "after" {
		t.Fatalf("after the sequence ended the stream read as %q", lines)
	}
}

// TestWhereTheReadSplitCannotTurnACommandsBodyIntoText.
//
// The scanner refuses a sequence longer than any may be and the decoder drops what
// it cannot use, which is right. Forgetting where that sequence ended at the same
// time was not: the decoder was back in ordinary text at whatever byte the next read
// happened to begin with, so the same bytes showed nothing when they arrived whole
// and showed the command's body when they arrived in pieces.
func TestWhereTheReadSplitCannotTurnACommandsBodyIntoText(t *testing.T) {
	body := strings.Repeat("s", 1<<17) + "SECRET"
	for name, tc := range map[string]struct{ sequence, after string }{
		"a command that ends at a bell":      {"\x1b]0;" + body + "\x07", "OK\n"},
		"a command that ends at ST":          {"\x1b]0;" + body + "\x1b\\", "OK\n"},
		"a string the terminal began":        {"\x1bP" + body + "\x1b\\", "OK\n"},
		"a control sequence that is not one": {"\x1b[" + strings.Repeat(" ", 1<<17), "1mOK\n"},
	} {
		t.Run(name, func(t *testing.T) { sameHoweverItArrives(t, tc.sequence, tc.after) })
	}
}

// sameHoweverItArrives reads one refused sequence and what follows it at several
// chunk boundaries and requires one answer.
//
// The boundary that matters most is the one between the two: that is where a scanner
// that had given up on the sequence and forgotten it would be reading ordinary text,
// while one reading the same bytes whole is still inside the sequence. Uniform chunk
// sizes hardly ever land there.
func sameHoweverItArrives(t *testing.T, sequence, after string) {
	t.Helper()
	stream := sequence + after
	read := func(chunks ...string) string {
		var d text.Decoder
		var out strings.Builder
		for _, chunk := range chunks {
			for _, line := range feedDecoder(t, &d, chunk) {
				out.WriteString(line.String() + "\n")
			}
		}
		for _, line := range flushDecoder(t, &d) {
			out.WriteString(line.String() + "\n")
		}
		return out.String()
	}

	whole := read(stream)
	if strings.Contains(whole, "SECRET") {
		t.Fatalf("the whole stream read as %q, which is the refused sequence's body", whole)
	}
	if got := read(sequence, after); got != whole {
		t.Errorf("split where the sequence ends, the stream read as %q, want %q", got, whole)
	}
	for _, chunk := range []int{1, 7, 31, 4096, 1 << 16} {
		var pieces []string
		for at := 0; at < len(stream); at += chunk {
			pieces = append(pieces, stream[at:min(at+chunk, len(stream))])
		}
		if got := read(pieces...); got != whole {
			t.Errorf("in %d-byte chunks the stream read as %q, want %q", chunk, got, whole)
		}
	}
}

func TestATabIsLaidOutAndEverythingElseInItsBlockIsNot(t *testing.T) {
	lines := text.Decode("a\tb\x07\x08c", grid.Style{})
	if got := lines[0].String(); got != "a\tbc" {
		t.Fatalf("read %q", got)
	}
	// Which means the width the wrap measures is the width the tab takes.
	if got := lines[0].Width(); got != text.TabStop+2 {
		t.Fatalf("the line measured %d columns", got)
	}
}

func TestWhereTheOutputSaidItsWordsPointIsKept(t *testing.T) {
	// The one thing in the stream that is about the text rather than about the
	// terminal. Without it a command's own hyperlinks are lost between the pipe and
	// the screen, which is the whole point of them.
	lines := text.Decode("see \x1b]8;;http://x/y\x1b\\the docs\x1b]8;;\x1b\\ now", grid.Style{})
	line := lines[0]
	if len(line) != 3 {
		t.Fatalf("read %d spans, want three: %s", len(line), styled(line))
	}
	if line[0].Link != "" || line[2].Link != "" {
		t.Fatalf("text outside the link points at %q and %q", line[0].Link, line[2].Link)
	}
	if line[1].Text != "the docs" || line[1].Link != "http://x/y" {
		t.Fatalf("the linked words are %q pointing at %q", line[1].Text, line[1].Link)
	}

	// And it reaches the cells, which is what a terminal is actually told.
	s := grid.NewSurface(20, 1)
	line.Draw(s.View(), 0, 0)
	if got := gridtest.CellAt(s, 4, 0).Link; got != "http://x/y" {
		t.Fatalf("the cell under the linked words points at %q", got)
	}
	if got := gridtest.CellAt(s, 0, 0).Link; got != "" {
		t.Fatalf("a cell outside the link points at %q", got)
	}
}

func TestAPrivateCommandEndingInMIsNotStyle(t *testing.T) {
	// XTerm's modifyOtherKeys is CSI > Ps m. Reading its numbers as select-graphic-
	// rendition would underline and dim the text that follows it by accident.
	for _, source := range []string{"\x1b[>4;2mX", "\x1b[?4mX", "\x1b[<1mX"} {
		lines := text.Decode(source, grid.Style{})
		if len(lines) != 1 || len(lines[0]) != 1 {
			t.Fatalf("Decode(%q) = %+v, want one span", source, lines)
		}
		if got := lines[0][0]; got.Text != "X" || got.Style.Attr != 0 {
			t.Errorf("Decode(%q) = %q attr %v, want unstyled X", source, got.Text, got.Style.Attr)
		}
	}
	// The ordinary form still styles.
	lines := text.Decode("\x1b[4mX", grid.Style{})
	if lines[0][0].Style.Attr&grid.Underline == 0 {
		t.Fatalf("Decode of plain SGR lost its attribute: %+v", lines[0][0])
	}
}

func TestMalformedStreamTextIsIndependentOfReadBoundaries(t *testing.T) {
	const source = "a\xff\xfe\x1b[1m好\ufffd\xf0\x80z\n"
	want := text.Decode(source, grid.Style{})
	for split := 0; split <= len(source); split++ {
		var d text.Decoder
		got := feedDecoder(t, &d, source[:split])
		got = append(got, feedDecoder(t, &d, source[split:])...)
		got = append(got, flushDecoder(t, &d)...)
		if len(got) != 1 || styled(got[0]) != styled(want[0]) {
			t.Fatalf("split at byte %d: got %v, want %v", split, got, want)
		}
	}
}

func TestEndOfStreamDistinguishesTruncatedTextFromAnEscape(t *testing.T) {
	for _, tc := range []struct{ tail, want string }{{"\xe2\x82", "x\ufffd\ufffd"}, {"\x1b[31", "x"}, {"\x1b]8;;unfinished", "x"}} {
		for split := 0; split <= len(tc.tail); split++ {
			var d text.Decoder
			feedDecoder(t, &d, "x"+tc.tail[:split])
			feedDecoder(t, &d, tc.tail[split:])
			lines := flushDecoder(t, &d)
			if len(lines) != 1 || lines[0].String() != tc.want {
				t.Fatalf("tail %q split %d: %v, want %q", tc.tail, split, lines, tc.want)
			}
		}
	}
}

func TestOpenLineCannotRewriteCompletedOutput(t *testing.T) {
	var d text.Decoder
	feedDecoder(t, &d, "original")
	read := d.Open()
	feedDecoder(t, &d, " tail\x1b[1m!")
	if read.String() != "original" {
		t.Fatalf("append rewrote an earlier snapshot: %q", read.String())
	}
	read[0].Text = "changed"
	completed := flushDecoder(t, &d)[0]
	d.Reset()
	feedDecoder(t, &d, "next")
	if got := completed.String(); got != "original tail!" {
		t.Fatalf("completed output changed: %q", got)
	}
}

func TestInvalidOSC8DestinationClearsPreviousLinkWithoutRewriting(t *testing.T) {
	for _, invalid := range []string{"https://one\x00two.test", "https://one\ttwo.test", "https://one\u009ctwo.test", "https://one\xfftwo.test"} {
		lines := text.Decode("\x1b]8;;https://old.test\x07a\x1b]8;;"+invalid+"\x07b", grid.Style{})
		if len(lines) != 1 || len(lines[0]) != 2 || lines[0][1].Text != "b" || lines[0][1].Link != "" {
			t.Errorf("invalid target %q produced %+v", invalid, lines)
		}
	}
}

func TestNamedAndIndexedColoursStayPaletteEntries(t *testing.T) {
	for _, tc := range []struct {
		seq   string
		index uint8
	}{{"\x1b[31m", 1}, {"\x1b[91m", 9}, {"\x1b[38;5;200m", 200}} {
		lines := text.Decode(tc.seq+"x", grid.Style{})
		if index, ok := lines[0][0].Style.FG.Palette(); !ok || index != tc.index {
			t.Errorf("%q read as %v, want palette entry %d", tc.seq, colour(lines[0][0].Style.FG), tc.index)
		}
	}
	lines := text.Decode("\x1b[38;2;255;0;0mx", grid.Style{})
	if _, ok := lines[0][0].Style.FG.Palette(); ok {
		t.Error("a truecolor value became a palette entry")
	}
}

func feedDecoder(t *testing.T, decoder *text.Decoder, chunk string) []text.Line {
	t.Helper()
	lines, err := decoder.Feed(chunk)
	testcheck.NoError(t, err)
	return lines
}

func flushDecoder(t *testing.T, decoder *text.Decoder) []text.Line {
	t.Helper()
	lines, err := decoder.Flush()
	testcheck.NoError(t, err)
	return lines
}

func TestOSC8SelectorAndParametersSurviveNumericSpellingAndReadSplits(t *testing.T) {
	const link = "https://example.org/a;b"
	wire := "a\x1b]00008;id=part;" + link + "\x1b\\b\x1b]08;;\ac"
	for split := range len(wire) + 1 {
		var decoder text.Decoder
		lines := feedDecoder(t, &decoder, wire[:split])
		lines = append(lines, feedDecoder(t, &decoder, wire[split:])...)
		lines = append(lines, flushDecoder(t, &decoder)...)
		if len(lines) != 1 || len(lines[0]) != 3 || lines[0][1].Text != "b" || lines[0][1].Link != link || lines[0][2].Link != "" {
			t.Fatalf("split %d: linked spans = %+v", split, lines)
		}
	}
}
