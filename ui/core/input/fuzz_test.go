package input_test

import (
	"testing"
	"unicode/utf8"

	"github.com/Tangerg/oolong/ui/core/input"
)

var seeds = []string{
	"",
	"a",
	"\x1b",
	"\x1b\x1b",
	"\x1b[A",
	"\x1b[1;5A",
	"\x1bOP",
	"\x1b[200~pasted\x1b[201~",
	"\x1b[<0;10;20M",
	"\x1b[<0;10;20m",
	"\x1b[M #$",
	"\x1b[M \x00!",
	"\x1b[M\x1b[A",
	"\x1b[I",
	"\x1b[O",
	"\x1b[97;2u",
	"\x1b[97;2;98u",
	"\x1b[1;1;1;1;1;1;1;1;1;1m",
	"\x1b[999999999999999999999;1u",
	"\x1b[-1;-1u",
	"\x1b[;;;;u",
	"\x1b]11;rgb:1a1a/1b1b/2626\x07",
	"\x1b]11;rgb:0/0/0\x1b\\",
	"\x1b]52;c;aGVsbG8=\x07",
	"\x1b]11\x07",
	"\x1b]",
	"\x1b]a",
	"\x1b]999999;x\x07",
	"\x1b]52;unterminated",
	"\x1b]52;abandoned\x1bmore",
	"\x1bP>|kitty(0.32.2)\x1b\\",
	"\x1bP1$r0 q\x1b\\",
	"\x1bP",
	"\x1bPnot a reply",
	"\x1b[?31u",
	"\x1b[>0;276;0c",
	"\x1b[?2026$y",
	"\xff\xfe\xfd",
	"\xe4\xb8",
	"中文",
	"\x00\x01\x02\x7f",
}

func FuzzParserNeverPanics(f *testing.F) {
	for _, seed := range seeds {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(_ *testing.T, in []byte) {
		var p input.Parser
		p.Feed(in)
		p.Flush()
	})
}

func FuzzParserEmitsOnlyValidRunes(f *testing.F) {
	for _, seed := range seeds {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, in []byte) {
		var p input.Parser
		for _, ev := range append(p.Feed(in), p.Flush()...) {
			key, ok := ev.(input.Key)
			if !ok {
				continue
			}
			if key.Rune != 0 && !utf8.ValidRune(key.Rune) {
				t.Fatalf("key %#v carries rune %d, which is not a valid rune", key, key.Rune)
			}
			if key.Text != "" && !utf8.ValidString(key.Text) {
				t.Fatalf("key %#v carries text %q, which is not valid UTF-8", key, key.Text)
			}
		}
	})
}

func FuzzParserEmitsOnlyValidText(f *testing.F) {
	for _, seed := range seeds {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, in []byte) {
		var p input.Parser
		for _, ev := range append(p.Feed(in), p.Flush()...) {
			switch ev := ev.(type) {
			case input.Paste:
				if !utf8.ValidString(ev.Text) {
					t.Fatalf("paste carries %q, which is not valid UTF-8", ev.Text)
				}
			case input.OSC:
				if !utf8.ValidString(ev.Params) {
					t.Fatalf("command %d carries %q, which is not valid UTF-8", ev.Command, ev.Params)
				}
			case input.OSCRejection:
				if !utf8.ValidString(ev.Prefix) {
					t.Fatalf("rejected command %d carries invalid UTF-8 in its header", ev.Command)
				}
			case input.DCS:
				if !utf8.ValidString(ev.Body) {
					t.Fatalf("a device control string carries %q, which is not valid UTF-8", ev.Body)
				}
			case input.Key:
				if ev.Text != "" && !utf8.ValidString(ev.Text) {
					t.Fatalf("key carries %q, which is not valid UTF-8", ev.Text)
				}
			}
		}
	})
}

func FuzzOSCCommandIsNeverNegative(f *testing.F) {
	for _, seed := range seeds {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, in []byte) {
		var p input.Parser
		for _, ev := range append(p.Feed(in), p.Flush()...) {
			if osc, ok := ev.(input.OSC); ok && osc.Command < 0 {
				t.Fatalf("command number %d is negative", osc.Command)
			}
		}
	})
}

func FuzzParserDoesNotCareHowBytesArrive(f *testing.F) {
	for _, seed := range seeds {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, in []byte) {
		var whole input.Parser
		atOnce := append(whole.Feed(in), whole.Flush()...)

		var piecemeal input.Parser
		var byByte []input.Event
		for i := range in {
			byByte = append(byByte, piecemeal.Feed(in[i:i+1])...)
		}
		byByte = append(byByte, piecemeal.Flush()...)

		if len(atOnce) != len(byByte) {
			t.Fatalf("%q fed whole gave %d events and fed byte by byte gave %d:\n whole: %#v\n split: %#v",
				in, len(atOnce), len(byByte), atOnce, byByte)
		}
		for i := range atOnce {
			if atOnce[i] != byByte[i] {
				t.Fatalf("%q event %d: whole gave %#v, byte by byte gave %#v",
					in, i, atOnce[i], byByte[i])
			}
		}
	})
}

func FuzzFlushResolvesEverythingItCan(f *testing.F) {
	// An open paste may stay pending, so check only that a second Flush has nothing to add.
	for _, seed := range seeds {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, in []byte) {
		var p input.Parser
		p.Feed(in)
		p.Flush()
		if again := p.Flush(); len(again) != 0 {
			t.Fatalf("%q: a second flush produced %#v, so the first did not resolve", in, again)
		}
	})
}
