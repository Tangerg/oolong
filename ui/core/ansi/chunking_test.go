package ansi_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/core/ansi"
)

func scanChunked(input string, chunk int) (string, error) {
	var scanner ansi.Scanner
	var delivered strings.Builder
	visit := func(piece ansi.Piece) error {
		delivered.WriteString(piece.Raw)
		return nil
	}
	for at := 0; at < len(input); at += chunk {
		if err := scanner.Feed(input[at:min(at+chunk, len(input))], visit); err != nil {
			return delivered.String(), err
		}
	}
	return delivered.String(), nil
}

func TestAScannersAnswerDoesNotDependOnWhereTheReadSplit(t *testing.T) {
	for name, input := range map[string]string{
		"a control sequence that never ends":  "\x1b[" + strings.Repeat("1;", 40000),
		"a command that never ends":           "\x1b]" + strings.Repeat("a", 80000),
		"text before one that never ends":     "hello\x1b[" + strings.Repeat("2;", 40000),
		"a control sequence that does end":    "\x1b[" + strings.Repeat("1;", 40000) + "m",
		"a command that does end":             "\x1b]" + strings.Repeat("a", 80000) + "\x07",
		"ordinary text far past the bound":    strings.Repeat("x", 200000),
		"ordinary text with half a character": strings.Repeat("x", 200000) + "\xe4\xb8",
		"a short stream with a sequence in":   "ab\x1b[31mcd",
	} {
		whole, wholeErr := scanChunked(input, len(input))
		for _, chunk := range []int{1, 7, 1000, 60000} {
			got, err := scanChunked(input, chunk)
			switch {
			case (err == nil) != (wholeErr == nil):
				t.Errorf("%s in %d-byte chunks: %v, but whole: %v", name, chunk, err, wholeErr)
			case got != whole:
				t.Errorf("%s in %d-byte chunks delivered %d bytes, but whole delivered %d",
					name, chunk, len(got), len(whole))
			}
		}
	}
}

func TestASequenceLongerThanTheBoundIsRefusedHoweverItArrives(t *testing.T) {
	input := "\x1b]" + strings.Repeat("a", 80000) + "\x07"
	for _, chunk := range []int{1, 4096, len(input)} {
		if _, err := scanChunked(input, chunk); !errors.Is(err, ansi.ErrSequenceTooLong) {
			t.Errorf("in %d-byte chunks: %v, want ErrSequenceTooLong", chunk, err)
		}
	}
}

func TestPendingEscapeAtSequenceLimitMayBelongToTheNextCommand(t *testing.T) {
	const limit = 1 << 16
	head := "\x1b]2;" + strings.Repeat("x", limit-len("\x1b]2;"))
	for _, end := range []string{"\x1b[31m", "\x1b\\"} {
		for split := len(head) - 1; split <= len(head)+2; split++ {
			var scan ansi.Scanner
			var pieces []ansi.Piece
			visit := func(p ansi.Piece) error { pieces = append(pieces, p); return nil }
			stream := head + end
			err := errors.Join(scan.Feed(stream[:split], visit), scan.Feed(stream[split:], visit))
			if end == ansi.ST {
				if !errors.Is(err, ansi.ErrSequenceTooLong) || len(pieces) != 0 {
					t.Fatalf("split %d: oversized terminated OSC delivered %d pieces, %v", split, len(pieces), err)
				}
			} else if err != nil || len(pieces) != 2 || pieces[0].Kind != ansi.Malformed || pieces[0].Raw != head || pieces[1].Raw != end {
				t.Fatalf("split %d: cancellation delivered %d pieces, %v", split, len(pieces), err)
			}
		}
	}
}
