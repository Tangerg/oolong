package ansi_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/core/ansi"
)

func TestScannerPreservesTextAndSequenceBoundariesAcrossChunks(t *testing.T) {
	const input = "中 \x1b[31mred\x1b[0m"
	for size := 1; size <= len(input); size++ {
		var scanner ansi.Scanner
		var rebuilt strings.Builder
		var sequences []string
		for at := 0; at < len(input); at += size {
			err := scanner.Feed(input[at:min(at+size, len(input))], func(piece ansi.Piece) error {
				rebuilt.WriteString(piece.Raw)
				if piece.Kind != ansi.Plain {
					sequences = append(sequences, piece.Raw)
				}
				return nil
			})
			if err != nil {
				t.Fatalf("chunks of %d: %v", size, err)
			}
		}
		if pending := scanner.Pending(); pending != "" {
			t.Fatalf("chunks of %d left %q", size, pending)
		}
		if got := rebuilt.String(); got != input {
			t.Fatalf("chunks of %d rebuilt %q", size, got)
		}
		if len(sequences) != 2 || sequences[0] != "\x1b[31m" || sequences[1] != "\x1b[0m" {
			t.Fatalf("chunks of %d found sequences %q", size, sequences)
		}
	}
}

func TestScannerBoundsAndReleasesAnUnfinishedSequence(t *testing.T) {
	var scanner ansi.Scanner
	if err := scanner.Feed("\x1b]"+strings.Repeat("x", 1<<17), func(ansi.Piece) error { return nil }); !errors.Is(err, ansi.ErrSequenceTooLong) {
		t.Fatalf("runaway sequence error = %v", err)
	}
	if pending := scanner.Pending(); pending != "" {
		t.Fatalf("runaway sequence left %d bytes pending", len(pending))
	}
	// Refused but not forgotten. A sequence is over when its terminator says so and
	// not when the next read begins, so the rest of its body is not handed on as the
	// text it is not.
	var got string
	visit := func(piece ansi.Piece) error {
		got += piece.Raw
		return nil
	}
	if err := scanner.Feed("still the command", visit); err != nil || got != "" {
		t.Fatalf("the refused sequence's body scanned as %q, %v", got, err)
	}
	if err := scanner.Feed("\x07after", visit); err != nil || got != "after" {
		t.Fatalf("scanner after runaway = %q, %v", got, err)
	}
}

func TestScannerPreservesFramingAndVisitorFailuresTogether(t *testing.T) {
	var scanner ansi.Scanner
	cause := errors.New("visitor failed")
	source := "\x1b]" + strings.Repeat("x", 1<<17) + "\x07after\x1b[31m"
	var visited []string
	err := scanner.Feed(source, func(piece ansi.Piece) error {
		visited = append(visited, piece.Raw)
		return cause
	})
	if !errors.Is(err, ansi.ErrSequenceTooLong) || !errors.Is(err, cause) {
		t.Fatalf("Feed = %v, want both the refused sequence and visitor failure", err)
	}
	if len(visited) != 1 || visited[0] != "after" {
		t.Fatalf("visited = %q, want only the first piece after the refused sequence", visited)
	}
	if pending := scanner.Pending(); pending != "" {
		t.Fatalf("failed scan kept input for replay: %q", pending)
	}
}

func TestScannerAppendAllocationsDoNotFollowChunkCount(t *testing.T) {
	allocations := func(chunks int) float64 {
		return testing.AllocsPerRun(3, func() {
			var scanner ansi.Scanner
			if err := scanner.Feed("\x1b]", func(ansi.Piece) error { return nil }); err != nil {
				panic(err)
			}
			for range chunks {
				if err := scanner.Feed("x", func(ansi.Piece) error { return nil }); err != nil {
					panic(err)
				}
			}
		})
	}
	small := allocations(1 << 10)
	large := allocations(2 << 10)
	if large > small+4 {
		t.Fatalf("doubling chunks grew allocations from %.0f to %.0f", small, large)
	}
}

func BenchmarkScannerSplitOSC(b *testing.B) {
	const size = 8 << 20
	payload := strings.Repeat("x", size)
	for _, tc := range []struct{ name, prefix, next string }{
		{"text_after_title", "\x1b]2;title", "\a" + payload},
		{"oversized_title", "\x1b]2;", payload + "\aafter"},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(size)
			visit := func(ansi.Piece) error { return nil }
			for b.Loop() {
				var scanner ansi.Scanner
				_ = scanner.Feed(tc.prefix, visit)
				_ = scanner.Feed(tc.next, visit)
			}
		})
	}
}
