package latex_test

import (
	"runtime"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/extensions/latex"
)

func TestRenderingGrowsWithTheFormulaAndNotWithItsSquare(t *testing.T) {
	formula := func(terms int) string { return strings.Repeat("a+", terms) + "a" }
	cost := func(terms int) float64 {
		source := formula(terms)
		var before, after runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&before)
		latex.Render(source, latex.Look{})
		runtime.ReadMemStats(&after)
		return float64(after.TotalAlloc - before.TotalAlloc)
	}

	small := cost(2000)
	large := cost(4000)
	if small <= 0 {
		t.Fatal("rendering allocated nothing, so this measures nothing")
	}
	// Quadratic growth would multiply the bytes by four.
	if ratio := large / small; ratio > 3 {
		t.Fatalf("doubling the formula multiplied the bytes allocated by %.1f, want linear growth", ratio)
	}
}
