package base_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
)

func TestAppearanceCallbacksCannotRewriteMatchOffsetsAfterTheyReturn(t *testing.T) {
	scenes := scenetest.For(t)

	var offsets []int
	c := base.NewCompletion(base.CompletionConfig{
		Row:   func(_ base.RowView, row base.Row[base.Candidate]) { offsets = row.Item.LabelMatches },
		Width: func(candidate base.Candidate) int { offsets = candidate.LabelMatches; return 5 },
	})
	c.Offer(base.Token{}, []base.Candidate{{Text: "abc", LabelMatches: []int{1}}})
	root := scenes.Mount(c.Element())
	for _, project := range []func(){func() { c.Width() }, func() { root.Draw(grid.NewSurface(8, 1).View()) }} {
		project()
		offsets[0] = 9
		if got, _ := c.Current(); !slices.Equal(got.LabelMatches, []int{1}) {
			t.Errorf("appearance changed candidate: %+v", got)
		}
	}

	var saved []int
	list := base.NewList(base.ListConfig[string]{
		Items: []string{"ab"}, Text: itself,
		Row: func(_ base.RowView, row base.Row[string]) { saved = row.Match.At },
	})
	list.SetPattern("b")
	listRoot := scenes.Mount(list.Element())
	listRoot.Draw(grid.NewSurface(8, 1).View())
	saved[0] = 9
	listRoot.Draw(grid.NewSurface(8, 1).View())
	if !slices.Equal(saved, []int{1}) {
		t.Errorf("retained match offsets changed a later frame: %v", saved)
	}
}

func TestReadingAnItemCannotPaintThroughARetainedRow(t *testing.T) {
	var previous base.RowView
	list := base.NewList(base.ListConfig[string]{
		Items: []string{"x", "y"},
		Text: func(item string) string {
			if !previous.Empty() {
				previous.Text(0, 0, "unexpected", grid.Style{})
			}
			return item
		},
		Row: func(view base.RowView, _ base.Row[string]) { previous = view },
	})
	surface := grid.NewSurface(12, 2)
	root := scenetest.For(t).Mount(list)
	if err, _ := configurationFailure(func() { root.Draw(surface.View()) }).(error); !errors.Is(err, scene.ErrBusy) {
		t.Fatalf("reading an item could write through a retained row: panic=%v, rows=%q", err, surface.Rows())
	}
}
