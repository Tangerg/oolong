package text_test

import (
	"errors"
	"math"
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
)

func expectAffinityPanic(t *testing.T, run func()) {
	t.Helper()
	defer func() {
		err, _ := recover().(error)
		if !errors.Is(err, text.ErrInvalidAffinity) {
			t.Errorf("invalid affinity = %v", err)
		}
	}()
	run()
}

func TestLayoutRejectsUnknownAffinityBeforeProjection(t *testing.T) {
	invalid := text.Position{Byte: 1, Affinity: text.Affinity(math.MaxUint8)}
	for _, fixture := range []struct {
		name   string
		layout *text.Layout
	}{
		{name: "nil"},
		{name: "empty", layout: text.NewLayout(text.LayoutConfig{})},
		{name: "grapheme", layout: text.NewLayout(text.LayoutConfig{Lines: []text.Line{text.Of("e\u0301x", grid.Style{})}, Width: 1})},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			for _, operation := range []struct {
				name string
				run  func()
			}{
				{"Normalize", func() { fixture.layout.Normalize(invalid) }},
				{"Caret", func() { fixture.layout.Caret(invalid) }},
				{"RectsStart", func() { fixture.layout.Rects(text.Range{Start: invalid}) }},
				{"RectsEnd", func() { fixture.layout.Rects(text.Range{End: invalid}) }},
				{"TextRects", func() { fixture.layout.TextRects(text.Range{End: invalid}, 0, 1) }},
				{"TextStart", func() { fixture.layout.Text(text.Range{Start: invalid}) }},
				{"TextEnd", func() { fixture.layout.Text(text.Range{End: invalid}) }},
			} {
				t.Run(operation.name, func(t *testing.T) {
					expectAffinityPanic(t, operation.run)
				})
			}
		})
	}
	layout := text.NewLayout(text.LayoutConfig{Lines: []text.Line{text.Of("content", grid.Style{})}})
	for _, line := range []int{-1, 1} {
		invalid.Line = line
		expectAffinityPanic(t, func() { layout.Normalize(invalid) })
	}
}

func TestByteNormalizationUsesTheSourceOrTheDisplayedAtom(t *testing.T) {
	combined := "e\u0301"
	split := text.Line{{Text: "e"}, {Text: "\u0301", BreakBefore: true}}
	line := text.Line{{Text: "e"}, {Text: "\u0301"}}
	for _, test := range []struct {
		affinity text.Affinity
		want     int
	}{
		{text.Forward, len(combined)}, {text.Backward, 0},
	} {
		if got := text.NormalizeOffset(combined, 1, test.affinity); got != test.want {
			t.Fatalf("source offset = %d", got)
		}
		if got := line.NormalizeOffset(1, test.affinity); got != test.want {
			t.Fatalf("joined offset = %d", got)
		}
		if got := split.NormalizeOffset(1, test.affinity); got != 1 {
			t.Fatalf("lost independent boundary at 1, got %d", got)
		}
		if text.NormalizeOffset(combined, -1, test.affinity) != 0 || text.NormalizeOffset(combined, math.MaxInt, test.affinity) != len(combined) || line.NormalizeOffset(-1, test.affinity) != 0 || line.NormalizeOffset(math.MaxInt, test.affinity) != len(combined) {
			t.Fatal("offset outside the source did not clamp")
		}
	}
	invalid := text.Affinity(math.MaxUint8)
	expectAffinityPanic(t, func() { text.NormalizeOffset("", 0, invalid) })
	expectAffinityPanic(t, func() { text.Line(nil).NormalizeOffset(0, invalid) })
}
