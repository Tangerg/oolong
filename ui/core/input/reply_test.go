package input_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/core/input"
)

// TestAPrivateMarkerIsNeverAKeystroke is the rule, and the two below are what it was
// found by. A key never carries a private marker, so a sequence that does is a
// terminal answering — and reading one as a key puts whatever the terminal said into
// whatever had focus.
func TestAPrivateMarkerIsNeverAKeystroke(t *testing.T) {
	for _, in := range []string{
		"\x1b[?31u",       // the keyboard flags, which used to decode as U+001F
		"\x1b[?0u",        // the same, with nothing turned on
		"\x1b[?1;2;3;4$y", // a mode report, which nothing here asks for
		"\x1b[>0;276;0c",  // the version, which nothing used to read
		"\x1b[?2026$y",    // synchronised output's own report
		"\x1b[<1;2;3z",    // a mouse marker with a final byte that is not a mouse report
	} {
		for _, ev := range feed(in) {
			if key, ok := ev.(input.Key); ok {
				t.Errorf("%q decoded as the key %+v", in, key)
			}
		}
	}
}

// TestTheKeyboardFlagsRead is the answer to what a terminal actually turned on.
// Asking is not the same as being answered: a terminal may take the request for
// unambiguous codes and give nothing for releases, and nothing in the events
// themselves says so.
func TestTheKeyboardFlagsRead(t *testing.T) {
	got, ok := one(t, "\x1b[?31u").(input.KeyboardFlags)
	if !ok {
		t.Fatalf("did not decode as the flags")
	}
	if got.Features != input.KeyboardAll {
		t.Errorf("flags = %d, want %d", got.Features, input.KeyboardAll)
	}
	for _, flag := range []input.KeyboardFeatures{
		input.KeyboardDisambiguate, input.KeyboardReportEvents, input.KeyboardReportAlternates,
		input.KeyboardReportAllAsEscapes, input.KeyboardReportText,
	} {
		if !got.Features.Has(flag) {
			t.Errorf("flag %d is not among %d", flag, got.Features)
		}
	}

	// The case the whole thing exists for: the protocol is live and releases will
	// never come.
	partial := one(t, "\x1b[?1u").(input.KeyboardFlags)
	if !partial.Features.Has(input.KeyboardDisambiguate) {
		t.Error("disambiguation was not reported")
	}
	if partial.Features.Has(input.KeyboardReportEvents) {
		t.Error("releases were reported by a terminal that did not turn them on")
	}
}

func TestTheKeyboardFlagsOfNothing(t *testing.T) {
	got := one(t, "\x1b[?0u").(input.KeyboardFlags)
	if got.Features != 0 {
		t.Errorf("flags = %d, want none", got.Features)
	}
	if got.Features.Has(input.KeyboardDisambiguate) {
		t.Error("a flag was reported when none were set")
	}
}

func TestTheVersionRead(t *testing.T) {
	got, ok := one(t, "\x1b[>0;276;0c").(input.DeviceVersion)
	if !ok {
		t.Fatal("did not decode as a version")
	}
	if got.Kind != 0 || got.Version != 276 || got.Patch != 0 {
		t.Errorf("got %+v, want kind 0 version 276 patch 0", got)
	}
	// The numbers come back as the terminal sent them, however it packs them.
	alacritty := one(t, "\x1b[>0;10000;1c").(input.DeviceVersion)
	if alacritty.Version != 10000 {
		t.Errorf("version = %d, want it unchanged", alacritty.Version)
	}
}

// TestTheVersionStringRead. It is the query the terminals that answer nothing else
// answer, and it used to arrive as Alt+Shift+P and fourteen more keystrokes.
func TestTheVersionStringRead(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"\x1bP>|kitty(0.32.2)\x1b\\", ">|kitty(0.32.2)"},
		{"\x1bP>|WezTerm 20240203\x1b\\", ">|WezTerm 20240203"},
		{"\x1bP1$r0 q\x1b\\", "1$r0 q"},
		{"\x1bP1+r544e=787465726d\x1b\\", "1+r544e=787465726d"},
	} {
		got, ok := one(t, tc.in).(input.DCS)
		if !ok {
			t.Errorf("%q did not decode as a device control string", tc.in)
			continue
		}
		if got.Body != tc.want {
			t.Errorf("%q gave %q, want %q", tc.in, got.Body, tc.want)
		}
	}
}

// TestTheVersionIntroducerIsAlsoAKeystroke, exactly as the other one is. Nothing a
// person types after Alt+Shift+P looks like a reply.
func TestTheVersionIntroducerIsAlsoAKeystroke(t *testing.T) {
	for _, in := range []string{
		"\x1bP",      // the chord alone
		"\x1bPa",     // and then a letter
		"\x1bP1x",    // a digit that is not followed by a marker
		"\x1bPhello", // ordinary typing
	} {
		var p input.Parser
		events := p.Feed([]byte(in))
		if len(events) == 0 {
			events = p.Flush()
		}
		if len(events) == 0 {
			t.Errorf("%q produced nothing", in)
			continue
		}
		key, ok := events[0].(input.Key)
		if !ok || !key.IsRune('P', input.Alt) {
			t.Errorf("%q produced %+v first, want alt+P", in, events[0])
		}
	}
}

func TestAVersionStringSplitAcrossReads(t *testing.T) {
	const reply = "\x1bP>|kitty(0.32.2)\x1b\\"
	for split := 1; split < len(reply); split++ {
		var p input.Parser
		events := append(p.Feed([]byte(reply[:split])), p.Feed([]byte(reply[split:]))...)
		if len(events) != 1 {
			t.Fatalf("split at %d produced %d events: %+v", split, len(events), events)
		}
		got, ok := events[0].(input.DCS)
		if !ok || got.Body != ">|kitty(0.32.2)" {
			t.Errorf("split at %d gave %+v", split, events[0])
		}
	}
}

func TestBothStringsShareTheirBound(t *testing.T) {
	// One accumulator, two introducers: the runaway rule is the same for both.
	for _, tc := range []struct {
		intro string
		want  []input.Event
	}{
		{intro: "\x1b]52;", want: []input.Event{input.OSCRejection{Command: 52}, input.Key{Code: input.Character, Rune: 'z'}}},
		{intro: "\x1bP>|", want: []input.Event{input.Key{Code: input.Character, Rune: 'z'}}},
	} {
		var p input.Parser
		body := make([]byte, 1<<20+16)
		for i := range body {
			body[i] = 'A'
		}
		if got := p.Feed(append([]byte(tc.intro), body...)); len(got) != 0 {
			t.Errorf("%q produced %d events for a runaway body", tc.intro, len(got))
		}
		if !p.Pending() {
			t.Errorf("%q: Pending is false while the rest is still being dropped", tc.intro)
		}
		if got := p.Feed([]byte("\x1b\\z")); !slices.Equal(got, tc.want) {
			t.Errorf("%q: after the terminator, got %+v, want %+v", tc.intro, got, tc.want)
		}
	}
}

func TestGraphicsReplyIsOneEventAcrossReadBoundaries(t *testing.T) {
	for _, body := range []string{
		"Gi=31,p=7;ENOENT:missing image",
		"G,I=13;ENOMEM:Out of memory",
		"GI=13;ENOMEM:Out of memory",
		"G,I=broken;ENOMEM:Out of memory",
	} {
		sequence := "\x1b_" + body + "\x1b\\"
		for split := 0; split <= len(sequence); split++ {
			var p input.Parser
			events := p.Feed([]byte(sequence[:split]))
			events = append(events, p.Feed([]byte(sequence[split:]))...)
			if !slices.Equal(events, []input.Event{input.APC{Body: body}}) || p.Pending() {
				t.Fatalf("%q split %d: %#v", body, split, events)
			}
			if size, err := input.Validate(events[0]); err != nil || size != 1+len(body) {
				t.Fatal("graphics reply payload was not charged")
			}
		}
	}
	var p input.Parser
	if events := p.Feed([]byte("\x1b_Gi=31;OK\a")); len(events) != 0 || p.Ambiguous() {
		t.Fatalf("BEL ended a graphics reply: %#v", events)
	}
	if events := p.Feed([]byte("\x1b[A")); !slices.Equal(events, []input.Event{input.Key{Code: input.Up}}) {
		t.Fatalf("interrupted reply swallowed the next key: %#v", events)
	}
	if events := p.Feed([]byte("\x1b_Gx")); !slices.Equal(events, []input.Event{
		input.Key{Code: input.Character, Rune: '_', Mods: input.Alt},
		input.Key{Code: input.Character, Rune: 'G'},
		input.Key{Code: input.Character, Rune: 'x'},
	}) {
		t.Fatalf("unrelated Alt+_ input: %#v", events)
	}
}

func TestGraphicsPrefixKeepsUnrelatedAndIncompleteAltInput(t *testing.T) {
	for _, suffix := range []string{"", "G", "Gi", "GI", "G,", "G,I", "Gx", "G,Ix", "hello"} {
		sequence := "\x1b_" + suffix
		for split := 0; split <= len(sequence); split++ {
			var parser input.Parser
			events := parser.Feed([]byte(sequence[:split]))
			events = append(events, parser.Feed([]byte(sequence[split:]))...)
			events = append(events, parser.Flush()...)
			want := []input.Event{input.Key{Code: input.Character, Rune: '_', Mods: input.Alt}}
			for _, character := range suffix {
				want = append(want, input.Key{Code: input.Character, Rune: character})
			}
			if !slices.Equal(events, want) || parser.Pending() {
				t.Fatalf("%q split %d: %#v", sequence, split, events)
			}
		}
	}
}

func TestOversizedGraphicsReplyIsDiscardedThroughST(t *testing.T) {
	var p input.Parser
	if got := p.Feed([]byte("\x1b_Gi=31;" + strings.Repeat("x", 1<<20) + "\abogus")); len(got) != 0 {
		t.Fatalf("oversized reply produced input: %d events", len(got))
	}
	if got := p.Feed([]byte("\x1b\\a")); !slices.Equal(got, []input.Event{input.Key{Code: input.Character, Rune: 'a'}}) || p.Pending() {
		t.Fatalf("input after oversized reply: %#v", got)
	}
}

func TestVersionQueryAndMalformedRepliesCannotClaimDeviceIdentity(t *testing.T) {
	for _, seq := range []string{"\x1b[>c", "\x1b[>0c", "\x1b[>1;2c", "\x1b[>1;2;3;4c", "\x1b[>1;2:3;4c", "\x1b[>1;99999999;3c"} {
		if got := feed(seq); len(got) != 0 {
			t.Errorf("%q decoded as %+v", seq, got)
		}
	}
}
