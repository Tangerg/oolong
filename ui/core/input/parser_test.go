package input_test

import (
	"image"
	"slices"
	"strconv"
	"testing"

	"github.com/Tangerg/oolong/ui/core/input"
)

func feed(s string) []input.Event {
	var p input.Parser
	return p.Feed([]byte(s))
}

func one(t *testing.T, s string) input.Event {
	t.Helper()
	events := feed(s)
	if len(events) != 1 {
		t.Fatalf("decoding %q produced %d events, want 1: %+v", s, len(events), events)
	}
	return events[0]
}

func TestPlainCharacters(t *testing.T) {
	events := feed("ab中")
	want := []input.Key{
		{Code: input.Character, Rune: 'a'},
		{Code: input.Character, Rune: 'b'},
		{Code: input.Character, Rune: '中'},
	}
	if len(events) != len(want) {
		t.Fatalf("Feed gave %d events, want %d: %+v", len(events), len(want), events)
	}
	for i, w := range want {
		if got := events[i].(input.Key); got != w {
			t.Errorf("event %d = %+v, want %+v", i, got, w)
		}
	}
}

func TestNamedKeysAndControlChords(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want input.Key
	}{
		{"\r", input.Key{Code: input.Enter}},
		{"\t", input.Key{Code: input.Tab}},
		{"\x7f", input.Key{Code: input.Backspace}},
		{"\x08", input.Key{Code: input.Backspace}},
		{"\x03", input.Key{Code: input.Character, Rune: 'c', Mods: input.Ctrl}},
		{"\x01", input.Key{Code: input.Character, Rune: 'a', Mods: input.Ctrl}},
		{"\x0a", input.Key{Code: input.Character, Rune: 'j', Mods: input.Ctrl}},
		{"\x00", input.Key{Code: input.Character, Rune: ' ', Mods: input.Ctrl}},
		{"\x1c", input.Key{Code: input.Character, Rune: '\\', Mods: input.Ctrl}},
		{"\x1d", input.Key{Code: input.Character, Rune: ']', Mods: input.Ctrl}},
		{"\x1e", input.Key{Code: input.Character, Rune: '^', Mods: input.Ctrl}},
		{"\x1f", input.Key{Code: input.Character, Rune: '_', Mods: input.Ctrl}},
	} {
		if got := one(t, tc.in).(input.Key); got != tc.want {
			t.Errorf("%q = %+v, want %+v", tc.in, got, tc.want)
		}
	}
}

func TestAltChords(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want input.Key
	}{
		{"\x1bx", input.Key{Code: input.Character, Rune: 'x', Mods: input.Alt}},
		{"\x1b中", input.Key{Code: input.Character, Rune: '中', Mods: input.Alt}},
		{"\x1b\r", input.Key{Code: input.Enter, Mods: input.Alt}},
	} {
		if got := one(t, tc.in).(input.Key); got != tc.want {
			t.Errorf("%q = %+v, want %+v", tc.in, got, tc.want)
		}
	}
}

func TestCursorAndFunctionKeys(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want input.Key
	}{
		{"\x1b[A", input.Key{Code: input.Up}},
		{"\x1b[B", input.Key{Code: input.Down}},
		{"\x1b[C", input.Key{Code: input.Right}},
		{"\x1b[D", input.Key{Code: input.Left}},
		{"\x1b[H", input.Key{Code: input.Home}},
		{"\x1b[F", input.Key{Code: input.End}},
		{"\x1b[1;5A", input.Key{Code: input.Up, Mods: input.Ctrl}},
		{"\x1b[1;2D", input.Key{Code: input.Left, Mods: input.Shift}},
		{"\x1b[1;3B", input.Key{Code: input.Down, Mods: input.Alt}},
		{"\x1b[1;8C", input.Key{Code: input.Right, Mods: input.Shift | input.Alt | input.Ctrl}},
		{"\x1b[Z", input.Key{Code: input.Tab, Mods: input.Shift}},
		{"\x1b[3~", input.Key{Code: input.Delete}},
		{"\x1b[5~", input.Key{Code: input.PageUp}},
		{"\x1b[6~", input.Key{Code: input.PageDown}},
		{"\x1b[2~", input.Key{Code: input.Insert}},
		{"\x1b[1~", input.Key{Code: input.Home}},
		{"\x1b[4~", input.Key{Code: input.End}},
		{"\x1b[15~", input.Key{Code: input.F5}},
		{"\x1b[24~", input.Key{Code: input.F12}},
		{"\x1b[15;5~", input.Key{Code: input.F5, Mods: input.Ctrl}},
		{"\x1bOP", input.Key{Code: input.F1}},
		{"\x1bOA", input.Key{Code: input.Up}},
		{"\x1b[P", input.Key{Code: input.F1}},
		{"\x1b[S", input.Key{Code: input.F4}},
	} {
		if got := one(t, tc.in).(input.Key); got != tc.want {
			t.Errorf("%q = %+v, want %+v", tc.in, got, tc.want)
		}
	}
}

func TestExtendedKeyReports(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   string
		want input.Key
	}{
		{"plain letter", "\x1b[97u", input.Key{Code: input.Character, Rune: 'a'}},
		{"with modifier", "\x1b[97;5u", input.Key{Code: input.Character, Rune: 'a', Mods: input.Ctrl}},
		{"repeat", "\x1b[97;1:2u", input.Key{Code: input.Character, Rune: 'a', Transition: input.Repeat}},
		{"release", "\x1b[97;1:3u", input.Key{Code: input.Character, Rune: 'a', Transition: input.Release}},
		{"named key", "\x1b[57352u", input.Key{Code: input.Up}},
		{"function key", "\x1b[57364u", input.Key{Code: input.F1}},
		{"keypad digit", "\x1b[57400;1;49u", input.Key{Code: input.Keypad1, Text: "1"}},
		{"keypad decimal", "\x1b[57409;1;44u", input.Key{Code: input.KeypadDecimal, Text: ","}},
		{"keypad enter", "\x1b[57414u", input.Key{Code: input.KeypadEnter}},
		{"keypad left", "\x1b[57417u", input.Key{Code: input.KeypadLeft}},
		{"keypad begin", "\x1b[1;2E", input.Key{Code: input.KeypadBegin, Mods: input.Shift}},
		{"numbered keypad begin", "\x1b[57427~", input.Key{Code: input.KeypadBegin}},
		{"legacy F3", "\x1bOR", input.Key{Code: input.F3}},
		{"modified F3", "\x1b[13;5~", input.Key{Code: input.F3, Mods: input.Ctrl}},
		{"super modifier", "\x1b[97;9u", input.Key{Code: input.Character, Rune: 'a', Mods: input.Super}},
		{"associated text", "\x1b[97;1;98u", input.Key{Code: input.Character, Rune: 'a', Text: "b"}},
		{"alternate keys", "\x1b[97:65:113;2u", input.Key{Rune: 'a', ShiftedRune: 'A', BaseRune: 'q', Mods: input.Shift}},
		{"base layout only", "\x1b[1094::119;5u", input.Key{Rune: 'ц', BaseRune: 'w', Mods: input.Ctrl}},
		{"extended function keys", "\x1b[57398;49:2u", input.Key{Code: input.F35, Mods: input.Hyper | input.Meta, Transition: input.Repeat}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := one(t, tc.in).(input.Key); got != tc.want {
				t.Errorf("%q = %+v, want %+v", tc.in, got, tc.want)
			}
		})
	}
}

func TestExtendedKeyReportsThatMustBeRefused(t *testing.T) {
	for _, in := range []string{
		"\x1b[u",               // a cursor report, not a key
		"\x1b[0u",              // no key has code zero
		"\x1b[97;99999999999u", // a modifier parameter beyond any encoding
		"\x1b[97;1:9u",         // an event type this protocol does not define
		"\x1b[97;1:2:3u",       // too many subparameters
		"\x1b[57455u",          // a private-use number this program does not know
		"\x1b[97;1;2;3u",       // more parameter groups than the report has
		"\x1b[97;1;1114112u",   // associated text outside Unicode
		"\x1b[97:65u",          // shifted alternate without Shift
		"\x1b[97::55296;5u",    // surrogate in base layout field
		"\x1b[0::97;;98u",      // text-only report inventing a physical key
		"\x1b[97;;98:27u",      // associated text containing ESC
		"\x1b[97;;98:0u",       // associated text containing NUL
		"\x1b[97;;127u",        // associated text containing DEL
		"\x1b[97;;155u",        // associated text containing C1 CSI
		"\x1b[?u",              // a keyboard query, not a flags response
		"\x1b[?1;2u",           // flags must be one decimal integer
		"\x1b[?999999999u",     // malformed flags must not indicate support
	} {
		if events := feed(in); len(events) != 0 {
			t.Errorf("%q produced %+v, want nothing", in, events)
		}
	}
}

func TestMouseReports(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   string
		want input.Mouse
	}{
		{"left press", "\x1b[<0;10;5M", input.Mouse{Pos: image.Pt(9, 4), Action: input.MouseDown, Button: input.ButtonLeft}},
		{"left release", "\x1b[<0;10;5m", input.Mouse{Pos: image.Pt(9, 4), Action: input.MouseUp, Button: input.ButtonLeft}},
		{"middle press", "\x1b[<1;1;1M", input.Mouse{Pos: image.Pt(0, 0), Action: input.MouseDown, Button: input.ButtonMiddle}},
		{"right press", "\x1b[<2;1;1M", input.Mouse{Pos: image.Pt(0, 0), Action: input.MouseDown, Button: input.ButtonRight}},
		{"drag", "\x1b[<32;3;4M", input.Mouse{Pos: image.Pt(2, 3), Action: input.MouseDrag, Button: input.ButtonLeft}},
		{"move", "\x1b[<35;3;4M", input.Mouse{Pos: image.Pt(2, 3), Action: input.MouseMove}},
		{"wheel up", "\x1b[<64;3;4M", input.Mouse{Pos: image.Pt(2, 3), Action: input.WheelUp}},
		{"wheel down", "\x1b[<65;3;4M", input.Mouse{Pos: image.Pt(2, 3), Action: input.WheelDown}},
		{"shift and ctrl", "\x1b[<20;1;1M", input.Mouse{Pos: image.Pt(0, 0), Action: input.MouseDown, Button: input.ButtonLeft, Mods: input.Shift | input.Ctrl}},
		{"every modifier", "\x1b[<28;1;1M", input.Mouse{Pos: image.Pt(0, 0), Action: input.MouseDown, Button: input.ButtonLeft, Mods: input.Shift | input.Alt | input.Ctrl}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := one(t, tc.in).(input.Mouse); got != tc.want {
				t.Errorf("%q = %+v, want %+v", tc.in, got, tc.want)
			}
		})
	}
}

func TestMouseReportsThatMustBeRefused(t *testing.T) {
	for _, in := range []string{
		"\x1b[<0;0;1M",        // column zero cannot name a terminal cell
		"\x1b[<0;1;m",         // an omitted row cannot release the first row
		"\x1b[<0;1;1;2M",      // an unknown report is not a three-parameter mouse press
		"\x1b[<0;1:2;1M",      // these positions have no subparameters
		"\x1b[<0;10M",         // no row
		"\x1b[<0;99999999;5M", // a column beyond any encoding
		"\x1b[<66;1;1M",       // the horizontal wheel, which nothing here reads
		"\x1b[<99999999;1;1M", // a button field beyond any encoding
	} {
		if events := feed(in); len(events) != 0 {
			t.Errorf("%q produced %+v, want nothing", in, events)
		}
	}
}

// x10 encodes a report as a terminal without SGR coordinates sends it.
func x10(bits, column, row byte) string {
	const offset = ' '
	return "\x1b[M" + string([]byte{offset + bits, offset + column, offset + row})
}

func TestX10MouseReports(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   string
		want input.Mouse
	}{
		{"left press", x10(0, 10, 5), input.Mouse{Pos: image.Pt(9, 4), Action: input.MouseDown, Button: input.ButtonLeft}},
		{"middle press", x10(1, 1, 1), input.Mouse{Pos: image.Pt(0, 0), Action: input.MouseDown, Button: input.ButtonMiddle}},
		{"right press", x10(2, 1, 1), input.Mouse{Pos: image.Pt(0, 0), Action: input.MouseDown, Button: input.ButtonRight}},
		{"release names no button", x10(3, 10, 5), input.Mouse{Pos: image.Pt(9, 4), Action: input.MouseUp}},
		{"release with ctrl", x10(19, 1, 1), input.Mouse{Pos: image.Pt(0, 0), Action: input.MouseUp, Mods: input.Ctrl}},
		{"drag", x10(32, 3, 4), input.Mouse{Pos: image.Pt(2, 3), Action: input.MouseDrag, Button: input.ButtonLeft}},
		{"move", x10(35, 3, 4), input.Mouse{Pos: image.Pt(2, 3), Action: input.MouseMove}},
		{"wheel up", x10(64, 3, 4), input.Mouse{Pos: image.Pt(2, 3), Action: input.WheelUp}},
		{"wheel down", x10(65, 3, 4), input.Mouse{Pos: image.Pt(2, 3), Action: input.WheelDown}},
		{"every modifier", x10(28, 1, 1), input.Mouse{Pos: image.Pt(0, 0), Action: input.MouseDown, Button: input.ButtonLeft, Mods: input.Shift | input.Alt | input.Ctrl}},
		{"highest encodable cell", x10(0, 223, 223), input.Mouse{Pos: image.Pt(222, 222), Action: input.MouseDown, Button: input.ButtonLeft}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := one(t, tc.in).(input.Mouse); got != tc.want {
				t.Errorf("%q = %+v, want %+v", tc.in, got, tc.want)
			}
		})
	}
}

func TestX10MouseReportsThatMustBeRefusedConsumeTheirFields(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   string
	}{
		// xterm sends NUL for a coordinate that does not fit into a byte.
		{"column past the encoding", "\x1b[M " + "\x00" + "!"},
		{"row past the encoding", "\x1b[M !" + "\x00"},
		{"column zero", x10(0, 0, 1)},
		{"extra buttons", x10(128, 1, 1)},
		{"horizontal wheel", x10(66, 1, 1)},
		{"fields that look like an escape", "\x1b[M\x1b[A"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			events := feed(tc.in + "z")
			if len(events) != 1 || !events[0].(input.Key).IsRune('z', 0) {
				t.Fatalf("%q followed by z produced %+v, want only the z", tc.in, events)
			}
		})
	}
}

func TestX10MouseReportsDoNotCareHowBytesArrive(t *testing.T) {
	in := x10(0, 35, 40) + x10(35, 36, 40) + x10(32, 37, 41) + x10(3, 37, 41) + x10(64, 37, 41)
	var whole input.Parser
	want := append(whole.Feed([]byte(in)), whole.Flush()...)
	if len(want) != 5 {
		t.Fatalf("whole read produced %+v, want five reports", want)
	}
	for _, event := range want {
		if _, ok := event.(input.Mouse); !ok {
			t.Fatalf("whole read produced %+v, which is not a mouse report", event)
		}
	}

	chunkings := map[string][][]byte{"byte by byte": nil}
	for i := range len(in) {
		chunkings["byte by byte"] = append(chunkings["byte by byte"], []byte{in[i]})
	}
	for split := 1; split < len(in); split++ {
		chunkings["split at "+strconv.Itoa(split)] = [][]byte{[]byte(in[:split]), []byte(in[split:])}
	}
	for name, chunks := range chunkings {
		var p input.Parser
		var got []input.Event
		for _, chunk := range chunks {
			got = append(got, p.Feed(chunk)...)
		}
		got = append(got, p.Flush()...)
		if !slices.Equal(got, want) {
			t.Errorf("%s produced %+v, want %+v", name, got, want)
		}
	}
}

func TestFocusReports(t *testing.T) {
	if _, ok := one(t, "\x1b[I").(input.FocusIn); !ok {
		t.Error("CSI I did not decode as focus gained")
	}
	if _, ok := one(t, "\x1b[O").(input.FocusOut); !ok {
		t.Error("CSI O did not decode as focus lost")
	}
}

func TestPaste(t *testing.T) {
	ev := one(t, "\x1b[200~hello world\x1b[201~")
	paste, ok := ev.(input.Paste)
	if !ok {
		t.Fatalf("event = %T, want input.Paste", ev)
	}
	if paste.Text != "hello world" {
		t.Fatalf("pasted %q", paste.Text)
	}
}

func TestAnEmptyPasteProducesNoInput(t *testing.T) {
	var p input.Parser
	if events := p.Feed([]byte("\x1b[200~\x1b[201~")); len(events) != 0 {
		t.Fatalf("an empty paste produced %+v", events)
	}
}

func TestPasteKeepsWhatWouldOtherwiseBeInterpreted(t *testing.T) {
	ev := one(t, "\x1b[200~line\rnext\ttab\x1b[Anot-a-key\x1b[201~")
	paste := ev.(input.Paste)
	if paste.Text != "line\rnext\ttab\x1b[Anot-a-key" {
		t.Fatalf("pasted %q, want the bytes verbatim", paste.Text)
	}
}

func TestPasteSplitAcrossReads(t *testing.T) {
	var p input.Parser
	if events := p.Feed([]byte("\x1b[200~part one ")); len(events) != 0 {
		t.Fatalf("an unfinished paste produced %+v", events)
	}
	if events := p.Feed([]byte("part two\x1b[20")); len(events) != 0 {
		t.Fatalf("a split terminator produced %+v", events)
	}
	events := p.Feed([]byte("1~"))
	if len(events) != 1 {
		t.Fatalf("Feed(rest of the terminator) = %+v, want the completed paste", events)
	}
	if got := events[0].(input.Paste).Text; got != "part one part two" {
		t.Fatalf("pasted %q", got)
	}
}

func TestFlushDoesNotCutAPasteShort(t *testing.T) {
	var p input.Parser
	p.Feed([]byte("\x1b[200~half"))
	if events := p.Flush(); len(events) != 0 {
		t.Fatalf("Flush produced %+v mid-paste", events)
	}
	events := p.Feed([]byte(" whole\x1b[201~"))
	if got := events[0].(input.Paste).Text; got != "half whole" {
		t.Fatalf("pasted %q", got)
	}
}

func TestStrayPasteTerminatorIsIgnored(t *testing.T) {
	if events := feed("\x1b[201~"); len(events) != 0 {
		t.Fatalf("a terminator with no paste open produced %+v", events)
	}
}

func TestLoneEscapeResolvesOnlyOnFlush(t *testing.T) {
	var p input.Parser
	if events := p.Feed([]byte("\x1b")); len(events) != 0 {
		t.Fatalf("a lone escape decoded immediately as %+v", events)
	}
	if !p.Pending() {
		t.Fatal("Pending does not report the buffered escape, so no timer would be armed")
	}
	events := p.Flush()
	if len(events) != 1 || events[0].(input.Key).Code != input.Esc {
		t.Fatalf("Flush produced %+v, want the Escape key", events)
	}
	if p.Pending() {
		t.Fatal("something is still buffered after Flush")
	}
}

func TestAnIntroducerThatNeverCompletedIsAChord(t *testing.T) {
	// A terminal sends the same bytes for Alt with that key.
	for _, tc := range []struct {
		in   string
		want rune
	}{
		{"\x1b[", '['},
		{"\x1b]", ']'},
		{"\x1bO", 'O'},
	} {
		var p input.Parser
		p.Feed([]byte(tc.in))
		events := p.Flush()
		if len(events) != 1 {
			t.Fatalf("%q produced %+v, want one chord", tc.in, events)
		}
		if got := events[0].(input.Key); !got.IsRune(tc.want, input.Alt) {
			t.Errorf("%q produced %+v, want alt+%c", tc.in, got, tc.want)
		}
	}
}

func TestEscapeThenTypingIsTwoKeystrokes(t *testing.T) {
	var p input.Parser
	p.Feed([]byte("\x1b"))
	events := p.Flush()
	if len(events) != 1 || events[0].(input.Key).Code != input.Esc {
		t.Fatalf("Flush = %+v, want the Escape key", events)
	}
	events = p.Feed([]byte("["))
	if len(events) != 1 {
		t.Fatalf("Feed(\"[\") = %+v, want one key", events)
	}
	if got := events[0].(input.Key); !got.IsRune('[', 0) {
		t.Errorf("key after Escape = %+v, want a bare bracket", got)
	}
}

// For Alt+Up, urxvt and PuTTY put an ESC before ESC [ A.
func TestTwoEscapesInARow(t *testing.T) {
	var p input.Parser
	if events := p.Feed([]byte("\x1b\x1b")); len(events) != 0 {
		t.Fatalf("Feed(two Escapes) = %+v, want both held for what follows", events)
	}
	esc := input.Key{Code: input.Esc}
	if events := p.Expire(); !slices.Equal(events, []input.Event{esc, esc}) {
		t.Fatalf("expired Escapes = %+v, want two Escape keys", events)
	}
	if events := feed("\x1b\x1bx"); !slices.Equal(events, []input.Event{esc, input.Key{Code: input.Character, Rune: 'x', Mods: input.Alt}}) {
		t.Fatalf("Escape then Alt+x = %+v", events)
	}
}

func TestMetaPrefixModifiesTheSequenceItIntroduces(t *testing.T) {
	for in, want := range map[string]input.Key{
		"\x1b\x1b[A": {Code: input.Up, Mods: input.Alt},
		"\x1b\x1bOB": {Code: input.Down, Mods: input.Alt},
	} {
		for split := 1; split < len(in); split++ {
			var p input.Parser
			events := append(p.Feed([]byte(in[:split])), p.Feed([]byte(in[split:]))...)
			if !slices.Equal(events, []input.Event{want}) {
				t.Fatalf("%q split %d = %+v, want %+v", in, split, events, want)
			}
		}
	}
}

func TestSS3RereadsTheByteThatProvedItWasAltO(t *testing.T) {
	altO := input.Key{Code: input.Character, Rune: 'O', Mods: input.Alt}
	if events := feed("\x1bO\x1b[A"); !slices.Equal(events, []input.Event{altO, input.Key{Code: input.Up}}) {
		t.Fatalf("Alt+O then Up = %+v", events)
	}
	if events := feed("\x1bO2P"); !slices.Equal(events, []input.Event{input.Key{Code: input.F1, Mods: input.Shift}}) {
		t.Fatalf("legacy SS3 Shift+F1 = %+v", events)
	}
}

func TestAnExpiredSequenceBodyIsNotReplayedAsKeys(t *testing.T) {
	var p input.Parser
	if events := p.Feed([]byte("\x1b[<35;12;")); len(events) != 0 {
		t.Fatalf("partial mouse report produced %+v", events)
	}
	if events := p.Expire(); len(events) != 0 {
		t.Fatalf("expired partial report produced %+v", events)
	}
	if events := p.Feed([]byte("4Mx")); !slices.Equal(events, []input.Event{input.Key{Code: input.Character, Rune: 'x'}}) {
		t.Fatalf("rest of the report = %+v, want only the key typed after it", events)
	}
}

func TestRxvtModifiedNumberedKeys(t *testing.T) {
	for in, want := range map[string]input.Key{
		"\x1b[3$": {Code: input.Delete, Mods: input.Shift},
		"\x1b[5^": {Code: input.PageUp, Mods: input.Ctrl},
		"\x1b[2@": {Code: input.Insert, Mods: input.Ctrl | input.Shift},
	} {
		if events := feed(in); !slices.Equal(events, []input.Event{want}) {
			t.Fatalf("%q = %+v, want %+v", in, events, want)
		}
	}
}

func TestSequencesSplitAtEveryBoundary(t *testing.T) {
	const seq = "\x1b[1;5A"
	for split := 1; split < len(seq); split++ {
		var p input.Parser
		events := append(p.Feed([]byte(seq[:split])), p.Feed([]byte(seq[split:]))...)
		if len(events) != 1 {
			t.Fatalf("split at %d produced %+v, want one event", split, events)
		}
		if got := events[0].(input.Key); got != (input.Key{Code: input.Up, Mods: input.Ctrl}) {
			t.Fatalf("split at %d produced %+v", split, got)
		}
	}
}

func TestOneByteAtATime(t *testing.T) {
	const in = "a\x1b[B\x1b[<0;2;3M\x1b[200~p\x1b[201~"
	var p input.Parser
	var events []input.Event
	for i := range len(in) {
		events = append(events, p.Feed([]byte{in[i]})...)
	}
	events = append(events, p.Flush()...)
	if len(events) != 4 {
		t.Fatalf("Feed byte by byte gave %d events, want 4: %+v", len(events), events)
	}
	if got := events[0].(input.Key); !got.IsRune('a', 0) {
		t.Fatalf("first = %+v", got)
	}
	if got := events[1].(input.Key).Code; got != input.Down {
		t.Fatalf("second = %v", got)
	}
	if got := events[2].(input.Mouse).Pos; got != image.Pt(1, 2) {
		t.Fatalf("third = %v", got)
	}
	if got := events[3].(input.Paste).Text; got != "p" {
		t.Fatalf("fourth = %q", got)
	}
}

func TestCharacterSplitAcrossReads(t *testing.T) {
	multi := []byte("中")
	var p input.Parser
	if events := p.Feed(multi[:1]); len(events) != 0 {
		t.Fatalf("half a character decoded as %+v", events)
	}
	events := p.Feed(multi[1:])
	if len(events) != 1 || events[0].(input.Key).Rune != '中' {
		t.Fatalf("Feed(rest of the character) = %+v, want the whole one", events)
	}
}

func TestABrokenCharacterIsDroppedWithoutTakingTheNextOneWithIt(t *testing.T) {
	var p input.Parser
	events := p.Feed([]byte("中")[:1])
	if len(events) != 0 {
		t.Fatalf("a lone leading byte decoded as %+v", events)
	}
	events = p.Feed([]byte("x"))
	events = append(events, p.Flush()...)
	if len(events) != 1 {
		t.Fatalf("events after a lone leading byte = %+v, want only the letter", events)
	}
	if got := events[0].(input.Key); !got.IsRune('x', 0) {
		t.Fatalf("key after a lone leading byte = %+v, want 'x'", got)
	}
}

func TestInvalidUTF8IsDropped(t *testing.T) {
	events := feed("\xffa")
	if len(events) != 1 {
		t.Fatalf("events of invalid UTF-8 = %+v, want only the letter", events)
	}
	if got := events[0].(input.Key); !got.IsRune('a', 0) {
		t.Fatalf("key after an invalid byte = %+v, want 'a'", got)
	}
}

func TestMalformedSequenceRecoversAtTheOffendingByte(t *testing.T) {
	events := feed("\x1b[1\x01a")
	if len(events) != 2 {
		t.Fatalf("events of a malformed sequence = %+v, want the control chord and the letter", events)
	}
	if got := events[0].(input.Key); !got.IsRune('a', input.Ctrl) {
		t.Fatalf("first = %+v, want input.Ctrl+A", got)
	}
	if got := events[1].(input.Key); !got.IsRune('a', 0) {
		t.Fatalf("second = %+v, want the letter", got)
	}
}

func TestUnknownSequencesProduceNothing(t *testing.T) {
	for _, in := range []string{"\x1b[9999x", "\x1bOZ", "\x1b[99~"} {
		if events := feed(in); len(events) != 0 {
			t.Errorf("%q produced %+v, want nothing", in, events)
		}
	}
}

func TestKeyMatching(t *testing.T) {
	k := input.Key{Code: input.Character, Rune: 'c', Mods: input.Ctrl}
	if !k.IsRune('c', input.Ctrl) {
		t.Error("input.Ctrl+C does not match itself")
	}
	withShift := input.Key{Code: input.Character, Rune: 'c', Mods: input.Ctrl | input.Shift}
	if withShift.IsRune('c', input.Ctrl) {
		t.Error("input.Ctrl+input.Shift+C matched a binding on input.Ctrl+C")
	}
	enter := input.Key{Code: input.Enter}
	if !enter.Is(input.Enter, 0) {
		t.Error("input.Enter does not match itself")
	}
	altEnter := input.Key{Code: input.Enter, Mods: input.Alt}
	if altEnter.Is(input.Enter, 0) {
		t.Error("input.Alt+input.Enter matched a binding on input.Enter")
	}
}

func TestKeyDownCoversRepeats(t *testing.T) {
	repeat := input.Key{Transition: input.Repeat}
	if !repeat.Down() {
		t.Error("a repeat does not count as going down")
	}
	release := input.Key{Transition: input.Release}
	if release.Down() {
		t.Error("a release counts as going down")
	}
}

func TestKeyString(t *testing.T) {
	for _, tc := range []struct {
		key  input.Key
		want string
	}{
		{input.Key{Code: input.Character, Rune: 'c', Mods: input.Ctrl}, "ctrl+c"},
		{input.Key{Code: input.Character, Rune: ' '}, "space"},
		{input.Key{Code: input.Character, Rune: ' ', Mods: input.Ctrl}, "ctrl+space"},
		{input.Key{Code: input.Enter}, "enter"},
		{input.Key{Code: input.Tab, Mods: input.Shift}, "shift+tab"},
		{input.Key{Code: input.F5}, "f5"},
		{input.Key{Code: input.Up, Mods: input.Ctrl | input.Shift}, "ctrl+shift+up"},
		{input.Key{Code: input.Character, Rune: 'x', Mods: input.Alt | input.Super}, "alt+super+x"},
	} {
		if got := tc.key.String(); got != tc.want {
			t.Errorf("%+v = %q, want %q", tc.key, got, tc.want)
		}
	}
}

func TestDeviceAttributes(t *testing.T) {
	for _, tc := range []struct {
		in       string
		class    int
		features []int
	}{
		{"\x1b[?62;4;22c", 62, []int{4, 22}},
		{"\x1b[?1;2c", 1, []int{2}},
		{"\x1b[?64c", 64, nil},
		{"\x1b[?6c", 6, nil},
		{"\x1b[?62;;4c", 62, []int{4}},
		{"\x1b[?62;99999999999999999999;4c", 62, []int{4}},
	} {
		ev, ok := one(t, tc.in).(input.DeviceAttributes)
		if !ok {
			t.Errorf("%q did not decode as device attributes", tc.in)
			continue
		}
		if ev.Class != tc.class {
			t.Errorf("%q: class = %d, want %d", tc.in, ev.Class, tc.class)
		}
		if !slices.Equal(ev.Features(), tc.features) {
			t.Errorf("%q: features = %v, want %v", tc.in, ev.Features(), tc.features)
		}
		for _, want := range tc.features {
			if !ev.Has(want) {
				t.Errorf("%q: Has(%d) is false", tc.in, want)
			}
		}
		if ev.Has(0) {
			t.Errorf("%q: Has(0) is true, but zero is never a claim", tc.in)
		}
	}
}

func TestOnlyThePrivateFormIsDeviceAttributes(t *testing.T) {
	// CSI c without ? is a request and no answer.
	for _, in := range []string{"\x1b[c", "\x1b[62c", "\x1b[>0;1;0c"} {
		for _, ev := range feed(in) {
			if _, ok := ev.(input.DeviceAttributes); ok {
				t.Errorf("%q decoded as an answer", in)
			}
		}
	}
}

func TestDeviceAttributesWithAClassNobodyCanRead(t *testing.T) {
	ev, ok := one(t, "\x1b[?99999999999999999999;4c").(input.DeviceAttributes)
	if !ok {
		t.Fatal("the answer did not decode")
	}
	if ev.Class != 0 {
		t.Errorf("class = %d, want 0", ev.Class)
	}
	if !ev.Has(4) {
		t.Error("the claim that could be read was thrown away with the one that could not")
	}
}

func TestEveryEventIsComparable(t *testing.T) {
	for _, ev := range []input.Event{
		input.Key{Code: input.Character, Rune: 'a'},
		input.Mouse{Pos: image.Pt(1, 2)},
		input.Paste{Text: "x"},
		input.Resize{Width: 80, Height: 24},
		input.FocusIn{},
		input.FocusOut{},
		input.OSC{Command: 11, Params: "rgb:0/0/0"},
		input.Attributes(62, 4, 22),
	} {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("comparing two %T panicked: %v", ev, r)
				}
			}()
			other := ev
			if ev != other {
				t.Errorf("%T does not equal itself", ev)
			}
		}()
	}
}

func TestAttributesBuildsWhatTheParserWouldHave(t *testing.T) {
	decoded := one(t, "\x1b[?62;4;22c")
	built := input.Attributes(62, 4, 22)
	if decoded != built {
		t.Errorf("decoded %+v, built %+v", decoded, built)
	}
	if got := input.Attributes(62, 0, -1); got != input.Attributes(62) {
		t.Errorf("zero and negative claims were kept: %+v", got.Features())
	}
	if input.Attributes(62).Has(0) {
		t.Error("Has(0) is true, but zero is never a claim")
	}
}

func TestAReportThisPackageCannotReadIsNotAKeystroke(t *testing.T) {
	for _, sequence := range []string{
		"\x1b[99999999;2A",
		"\x1b[7;2A",
		"\x1b[99999999;2Z",
		"\x1b[4Z",
		"\x1b[1:2;2A",
		"\x1b[1;1;999999999999A",
		"\x1b[1;1;999999999999Z",
		"\x1b[1;1;65A",
		"\x1b[1;1;2Z",
		"\x1b[3;5;1~",
		"\x1b[3:1~",
		"\x1b[3:999999999999~",
	} {
		if events := feed(sequence); len(events) != 0 {
			t.Errorf("%q decoded as %+v, want nothing", sequence, events)
		}
	}
	for sequence, want := range map[string]input.Key{
		"\x1b[A":      {Code: input.Up},
		"\x1b[1;2A":   {Code: input.Up, Mods: input.Shift},
		"\x1b[;2A":    {Code: input.Up, Mods: input.Shift},
		"\x1b[Z":      {Code: input.Tab, Mods: input.Shift},
		"\x1b[1;5Z":   {Code: input.Tab, Mods: input.Shift | input.Ctrl},
		"\x1b[1;3D":   {Code: input.Left, Mods: input.Alt},
		"\x1b[1;2:1A": {Code: input.Up, Mods: input.Shift},
	} {
		if got := one(t, sequence); got != input.Event(want) {
			t.Errorf("%q = %+v, want %+v", sequence, got, want)
		}
	}
}

func TestAPasteThisPackageCannotReadDoesNotOpenOne(t *testing.T) {
	for _, opener := range []string{"\x1b[200;999999999999~", "\x1b[200;1~", "\x1b[200:1~", "\x1b[0200~"} {
		var p input.Parser
		if events := p.Feed([]byte(opener)); len(events) != 0 || p.Pending() {
			t.Errorf("%q changed input state: events=%+v pending=%t", opener, events, p.Pending())
		}
		if events := p.Feed([]byte("a")); len(events) != 1 || events[0] != (input.Key{Code: input.Character, Rune: 'a'}) {
			t.Errorf("key following %q = %+v, want a", opener, events)
		}
	}
}

func TestTheHighestUnicodePlaneIsAKeyLikeAnyOther(t *testing.T) {
	got := one(t, "\x1b[1114109;1u")
	want := input.Key{Code: input.Character, Rune: 0x10FFFD}
	if got != input.Event(want) {
		t.Fatalf("the top plane decoded as %+v, want %+v", got, want)
	}
}

func TestAnOpenPasteIsStillPending(t *testing.T) {
	var p input.Parser
	if events := p.Feed([]byte("\x1b[200~hello")); len(events) != 0 {
		t.Fatalf("an open paste produced %+v", events)
	}
	if !p.Pending() {
		t.Fatal("Pending is false while a paste is still waiting for its terminator")
	}
	if p.Ambiguous() {
		t.Fatal("a paste is incomplete, not ambiguous")
	}
	if events := p.Feed([]byte("\x1b[201~")); len(events) != 1 {
		t.Fatalf("closing the paste produced %+v", events)
	}
	if p.Pending() {
		t.Fatal("Pending is true after the paste closed")
	}
}

func TestAStringStillBeingReadIsPending(t *testing.T) {
	var p input.Parser
	if events := p.Feed([]byte("\x1b]52;c;")); len(events) != 0 {
		t.Fatalf("an open string produced %+v", events)
	}
	if !p.Pending() {
		t.Fatal("Pending is false while a string is still waiting for its terminator")
	}
}

func TestModifiedF3FollowsTheNegotiatedDialect(t *testing.T) {
	for _, test := range []struct {
		sequence string
		mods     input.Mods
	}{
		{"\x1b[1;2R", input.Shift},
		{"\x1b[1;3R", input.Alt},
		{"\x1b[1;5R", input.Ctrl},
		{"\x1b[1;9R", input.Meta},
		{"\x1b[1;16R", input.Shift | input.Alt | input.Ctrl | input.Meta},
	} {
		legacy := input.NewParser(input.ParserConfig{})
		got := legacy.Feed([]byte(test.sequence))
		if len(got) != 1 || got[0] != (input.Key{Code: input.F3, Mods: test.mods}) {
			t.Fatalf("legacy %q = %+v", test.sequence, got)
		}
		kitty := input.NewParser(input.ParserConfig{Keyboard: input.KittyKeyboard})
		if got := kitty.Feed([]byte(test.sequence)); len(got) != 0 {
			t.Fatalf("Kitty cursor report %q became %+v", test.sequence, got)
		}
	}
	for _, sequence := range []string{"\x1b[?1;5R", "\x1b[2;5R", "\x1b[1;17R", "\x1b[1;5:1R", "\x1b[1;5;2R"} {
		if got := feed(sequence); len(got) != 0 {
			t.Fatalf("report or malformed sequence %q became %+v", sequence, got)
		}
	}
}

func TestNegotiatedKeyboardModeAppliesWithinTheSameRead(t *testing.T) {
	p := input.NewParser(input.ParserConfig{})
	events := p.Feed([]byte("\x1b[?1u\x1b[1;5R\x1b[13;5~"))
	if len(events) != 2 || events[1] != (input.Key{Code: input.F3, Mods: input.Ctrl}) {
		t.Fatalf("Kitty negotiation batch = %+v", events)
	}
	events = p.Feed([]byte("\x1b[?0u\x1b[1;5R\x1b[1;9P"))
	if len(events) != 2 || events[1] != (input.Key{Code: input.F1, Mods: input.Super}) {
		t.Fatalf("zero enhancements lost the observed protocol family: %+v", events)
	}
}

func TestFunctionalKeyModifiersBelongToTheirKeyboardDialect(t *testing.T) {
	for _, test := range []struct {
		sequence string
		code     input.Code
	}{
		{"\x1b[1;9P", input.F1},
		{"\x1b[1;9Q", input.F2},
		{"\x1b[1;9S", input.F4},
		{"\x1b[15;9~", input.F5},
		{"\x1b[1;9A", input.Up},
		{"\x1b[13;9~", input.F3},
	} {
		for _, dialect := range []input.KeyboardDialect{input.XTermKeyboard, input.KittyKeyboard} {
			p := input.NewParser(input.ParserConfig{Keyboard: dialect})
			want := input.Meta
			if dialect == input.KittyKeyboard {
				want = input.Super
			}
			events := p.Feed([]byte(test.sequence))
			if len(events) != 1 || events[0] != (input.Key{Code: test.code, Mods: want}) {
				t.Fatalf("dialect %d, %q = %+v; want %v", dialect, test.sequence, events, want)
			}
		}
	}
}

// XTerm and multiplexers like it report Shift+Enter and similar keys only in this form.
func TestModifyOtherKeysReportsTheKeyItModifies(t *testing.T) {
	for _, test := range []struct {
		sequence string
		want     input.Key
	}{
		{"\x1b[27;2;13~", input.Key{Code: input.Enter, Mods: input.Shift}},
		{"\x1b[27;5;13~", input.Key{Code: input.Enter, Mods: input.Ctrl}},
		{"\x1b[27;5;9~", input.Key{Code: input.Tab, Mods: input.Ctrl}},
		{"\x1b[27;3;127~", input.Key{Code: input.Backspace, Mods: input.Alt}},
		{"\x1b[27;6;65~", input.Key{Code: input.Character, Rune: 'a', ShiftedRune: 'A', Mods: input.Ctrl | input.Shift}},
		{"\x1b[27;6;33~", input.Key{Code: input.Character, Rune: '!', ShiftedRune: '!', Mods: input.Ctrl | input.Shift}},
		{"\x1b[27;9;97~", input.Key{Code: input.Character, Rune: 'a', Mods: input.Meta}},
	} {
		for _, dialect := range []input.KeyboardDialect{input.XTermKeyboard, input.KittyKeyboard} {
			p := input.NewParser(input.ParserConfig{Keyboard: dialect})
			if events := p.Feed([]byte(test.sequence)); len(events) != 1 || events[0] != test.want {
				t.Errorf("dialect %d, %q = %+v; want %+v", dialect, test.sequence, events, test.want)
			}
		}
	}
	xterm, kitty := feed("\x1b[27;6;65~"), feed("\x1b[97:65;6u")
	if len(xterm) != 1 || len(kitty) != 1 || xterm[0] != kitty[0] {
		t.Errorf("Ctrl+Shift+A = %+v from XTerm, %+v from Kitty", xterm, kitty)
	}
	for _, sequence := range []string{"\x1b[27~", "\x1b[27;5~", "\x1b[27;5;13;1~", "\x1b[27;65;13~", "\x1b[27;5;0~", "\x1b[27;5;1~", "\x1b[27^"} {
		if events := feed(sequence); len(events) != 0 {
			t.Errorf("%q = %+v; want nothing", sequence, events)
		}
	}
}

func TestEnhancedModifiersAndTransitionsKeepTheirProtocolMeaning(t *testing.T) {
	for _, test := range []struct {
		sequence string
		want     input.Key
	}{
		{"\x1b[1;49:2P", input.Key{Code: input.F1, Mods: input.Hyper | input.Meta, Transition: input.Repeat}},
		{"\x1b[15;33:3~", input.Key{Code: input.F5, Mods: input.Meta, Transition: input.Release}},
		{"\x1b[1;193A", input.Key{Code: input.Up}},
	} {
		p := input.NewParser(input.ParserConfig{Keyboard: input.KittyKeyboard})
		if events := p.Feed([]byte(test.sequence)); len(events) != 1 || events[0] != test.want {
			t.Fatalf("enhanced %q = %+v; want %+v", test.sequence, events, test.want)
		}
		legacy := input.NewParser(input.ParserConfig{Keyboard: input.XTermKeyboard})
		if events := legacy.Feed([]byte(test.sequence)); len(events) != 0 {
			t.Fatalf("legacy namespace accepted unsupported modifier bits: %+v", events)
		}
	}
	for _, dialect := range []input.KeyboardDialect{input.XTermKeyboard, input.KittyKeyboard} {
		p := input.NewParser(input.ParserConfig{Keyboard: dialect})
		if events := p.Feed([]byte("\x1b[97;9u")); len(events) != 1 || events[0] != (input.Key{Code: input.Character, Rune: 'a', Mods: input.Super}) {
			t.Fatalf("CSI u lost its unambiguous modifier grammar: %+v", events)
		}
	}
}
