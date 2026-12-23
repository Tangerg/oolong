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

type borrowedCandidate struct{ offsets []int }

func (r *borrowedCandidate) Width(candidate base.Candidate) int {
	r.offsets = candidate.LabelMatches
	return 5
}

func (r *borrowedCandidate) DrawRow(_ grid.View, candidate base.Candidate, _ bool, _ base.Look) {
	r.offsets = candidate.LabelMatches
}

func TestAppearanceCallbacksCannotRewriteMatchOffsetsAfterTheyReturn(t *testing.T) {
	scenes := scenetest.For(t)

	r := new(borrowedCandidate)
	c := base.NewCompletion(base.CompletionConfig{Renderer: r})
	c.Offer(base.Token{}, []base.Candidate{{Text: "abc", LabelMatches: []int{1}}})
	root := scenes.Mount(c.Element())
	for _, project := range []func(){func() { c.Width() }, func() { root.Draw(grid.NewSurface(8, 1).View()) }} {
		project()
		r.offsets[0] = 9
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
