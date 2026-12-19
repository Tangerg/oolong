package term_test

import (
	"io"
	"testing"
	"time"

	"github.com/Tangerg/oolong/ui/core/term"
)

func BenchmarkWriterBurst(b *testing.B) {
	for _, tc := range []struct {
		name          string
		size, history int
		drain         bool
	}{
		{name: "single", size: 1},
		{name: "changes", size: 64},
		{name: "drain", size: 64, drain: true},
		{name: "long-history", size: 64, history: 1024},
		{name: "peak", size: 1024},
	} {
		b.Run(tc.name, func(b *testing.B) {
			w := term.NewWriter(term.WriterConfig{Destination: io.Discard, MaxFrames: tc.size + 1, CompletionHistory: tc.history})
			b.Cleanup(func() {
				if err := w.Close(); err != nil {
					b.Error(err)
				}
			})
			data := []byte("complete terminal output frame\r\n")
			var want uint64
			burst := func() {
				for range tc.size {
					seq, err := w.Queue(data)
					want++
					if err != nil || seq != want {
						b.Fatalf("queued=%d, want %d, err=%v", seq, want, err)
					}
				}
				if tc.drain {
					if err := w.Drain(time.Second); err != nil {
						b.Fatal(err)
					}
					return
				}
				for w.Written() < want {
					if _, ok := <-w.Changes(); !ok {
						b.Fatalf("writer stopped: %v", w.Err())
					}
				}
			}
			// Measure steady-state delivery, including eviction at the history bound.
			for n := 0; n < max(64, tc.history); n += tc.size {
				burst()
			}
			b.ReportAllocs()
			b.SetBytes(int64(tc.size) * int64(len(data)))
			for b.Loop() {
				burst()
			}
			if w.Written() != want || w.Err() != nil {
				b.Fatalf("written=%d expected=%d err=%v", w.Written(), want, w.Err())
			}
		})
	}
}
