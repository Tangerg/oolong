package grapheme

import (
	"strings"
	"testing"
)

func BenchmarkIterator(b *testing.B) {
	for name, source := range map[string]string{
		"ASCII":     strings.Repeat("the quick brown fox ", 50),
		"CJK":       strings.Repeat("中文", 500),
		"CJKProse":  strings.Repeat("他说：“请看《指南》——好🙂。”", 60),
		"ProseLine": strings.Repeat("他说：“请看《指南》——好🙂。”", 3),
		"Latin":     strings.Repeat("déjà vu über naïve ", 50),
	} {
		b.Run(name, func(b *testing.B) {
			b.SetBytes(int64(len(source)))
			for b.Loop() {
				count := 0
				for clusters := New(source); clusters.Next(); {
					count++
				}
				if count == 0 {
					b.Fatal("no clusters")
				}
			}
		})
	}
}
