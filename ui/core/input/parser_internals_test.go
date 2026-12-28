package input

import (
	"strings"
	"testing"
)

func TestAnUnclosedPasteIsBounded(t *testing.T) {
	var p Parser
	p.Feed([]byte("\x1b[200~"))
	var events []Event
	chunk := []byte(strings.Repeat("x", 1<<16))
	for range (maxPaste / len(chunk)) + 2 {
		events = append(events, p.Feed(chunk)...)
	}
	if len(events) == 0 {
		t.Fatal("an unbounded paste never delivered anything")
	}
	if p.frame != pasteFrame {
		t.Fatal("the allocation bound ended paste mode before its closing sequence")
	}
	if len(p.paste) >= maxPaste {
		t.Fatalf("the pending paste retained %d bytes, want fewer than %d", len(p.paste), maxPaste)
	}
}

func TestALargePasteStaysTextUntilItsTerminator(t *testing.T) {
	var p Parser
	payload := strings.Repeat("x", maxPaste) + "\x1b[A" + strings.Repeat("y", 17)
	encoded := "\x1b[200~" + payload + "\x1b[201~"
	events := p.Feed([]byte(encoded))

	var pasted strings.Builder
	for i, event := range events {
		paste, ok := event.(Paste)
		if !ok {
			t.Fatalf("event %d is %T, want every chunk to remain a paste", i, event)
		}
		pasted.WriteString(paste.Text)
	}
	if got := pasted.String(); got != payload {
		t.Fatalf("joined paste has %d bytes, want the original %d", len(got), len(payload))
	}
	if p.frame != noFrame || p.paste != nil {
		t.Fatal("the closing sequence did not settle paste state")
	}
}

func TestRunawaySequenceIsDiscarded(t *testing.T) {
	var p Parser
	p.Feed([]byte("\x1b[" + strings.Repeat("1;", maxParameterBytes)))
	if len(p.buf) > 0 {
		t.Fatal("a runaway sequence is still buffered")
	}

	if !p.Pending() {
		t.Fatal("the runaway sequence was forgotten before it ended")
	}
	if events := p.Feed([]byte("a")); len(events) != 0 {
		t.Fatalf("Feed(final byte) = %+v, want it taken as the end of the sequence", events)
	}

	events := p.Feed([]byte("a"))
	if len(events) != 1 {
		t.Fatalf("Feed after the sequence = %+v, want one key", events)
	}
}

func TestAFlushEndsARunawaySequence(t *testing.T) {
	var p Parser
	p.Feed([]byte("\x1b[" + strings.Repeat("1;", maxParameterBytes)))
	p.Flush()
	if p.Pending() {
		t.Fatal("a flush left the runaway sequence open")
	}
	if events := p.Feed([]byte("0")); len(events) != 1 {
		t.Fatalf("Feed after a flush = %+v, want an ordinary keystroke", events)
	}
}

func TestACodePointTooLargeToBeOneIsRefused(t *testing.T) {
	for _, seq := range []string{
		"\x1b[4294967361u",      // 0x100000041: narrows to 'A'
		"\x1b[4294967392u",      // 0x100000060: narrows to '`'
		"\x1b[1114112u",         // one past the last real code point
		"\x1b[97;1;4294967361u", // the same, in the associated-text group
	} {
		var p Parser
		for _, ev := range append(p.Feed([]byte(seq)), p.Flush()...) {
			key, ok := ev.(Key)
			if !ok {
				continue
			}
			if key.Rune == 'A' || key.Rune == '`' {
				t.Errorf("%q produced %q, which is what the number narrows to rather than what it says", seq, key.Rune)
			}
			if key.Text == "A" || key.Text == "`" {
				t.Errorf("%q produced text %q from a code point that is not one", seq, key.Text)
			}
		}
	}
}

func TestAnIdleParserHoldsNothing(t *testing.T) {
	var p Parser
	p.Feed([]byte("abc"))
	if p.buf != nil {
		t.Fatal("the buffer is still allocated after everything decoded")
	}
}
