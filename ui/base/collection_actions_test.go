package base_test

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func semanticOwner(t *testing.T, element scene.Element) *scene.Root {
	t.Helper()
	root, err := scene.NewRoot(scene.RootConfig{Element: element})
	testcheck.NoError(t, err)
	t.Cleanup(root.Close)
	return root
}

func semanticRevision(t *testing.T, root *scene.Root, element scene.Element) uint64 {
	t.Helper()
	observation, err := root.Observe(scene.Query{Root: element.Target()})
	if err != nil || len(observation.Nodes) == 0 {
		t.Fatalf("observe collection: %+v, %v", observation, err)
	}
	return observation.Nodes[0].Content.Revision
}

func TestCollectionActionsUseBoundedSnapshotsAndRevisionQualifiedAddresses(t *testing.T) {
	list := base.NewList(base.ListConfig[string]{})
	list.SetItems([]string{"first", "second", "third"})
	root := semanticOwner(t, list.Element())
	revision := semanticRevision(t, root, list.Element())
	read, err := root.Invoke(t.Context(), list.Element().Target(), base.ActionReadItems, base.CollectionQuery{ContentRevision: revision, Start: 1, Limit: 1})
	if err != nil || read.State != scene.Unchanged {
		t.Fatalf("read = %+v, %v", read, err)
	}
	page := read.Value.(base.CollectionPage[string])
	if page.Start != 1 || page.Total != 3 || page.Selected != 0 || len(page.Rows) != 1 || page.Rows[0].Item != "second" || page.Rows[0].At != 1 {
		t.Fatalf("page = %+v", page)
	}
	page.Rows[0].Item = "modified snapshot"
	if item, _ := list.At(1); item != "second" {
		t.Fatal("snapshot retained the owned item slice")
	}
	address := base.CollectionIndex{ContentRevision: revision, Index: 1}
	selected, err := root.Invoke(t.Context(), list.Element().Target(), scene.ActionSelect, address)
	if err != nil || selected.State != scene.Applied || list.Selected() != 1 {
		t.Fatalf("selection = %+v, %v", selected, err)
	}
	if value := selected.Value.(base.CollectionSelection[string]); value.Address != address || value.Row.Item != "second" || !value.Row.Selected || !value.Present {
		t.Fatalf("selected value = %+v", value)
	}
	unchanged, err := root.Invoke(t.Context(), list.Element().Target(), scene.ActionSelect, address)
	if err != nil || unchanged.State != scene.Unchanged {
		t.Fatalf("repeated selection = %+v, %v", unchanged, err)
	}
	if _, err := root.Invoke(t.Context(), list.Element().Target(), scene.ActionSelect, 1); !errors.Is(err, scene.ErrArgument) {
		t.Fatalf("unqualified index = %v", err)
	}
	for _, query := range []base.CollectionQuery{
		{ContentRevision: revision, Start: -1},
		{ContentRevision: revision, Start: 4},
		{ContentRevision: revision, Limit: base.MaxCollectionPageSize + 1},
	} {
		if _, err := root.Invoke(t.Context(), list.Element().Target(), base.ActionReadItems, query); !errors.Is(err, scene.ErrUnavailable) {
			t.Fatalf("invalid query %+v = %v", query, err)
		}
	}
	list.SetItems([]string{"replacement"})
	if _, err := root.Invoke(t.Context(), list.Element().Target(), scene.ActionSelect, address); !errors.Is(err, scene.ErrUnavailable) {
		t.Fatalf("stale address = %v", err)
	}
	if _, err := root.Invoke(t.Context(), list.Element().Target(), base.ActionReadItems, base.CollectionQuery{ContentRevision: revision}); !errors.Is(err, scene.ErrUnavailable) {
		t.Fatalf("stale page = %v", err)
	}
}

func TestAPatternSetByAutomationNarrowsTheRowsItThenReads(t *testing.T) {
	list := base.NewList(base.ListConfig[string]{Items: []string{"alpha", "beta", "alpine"}, Text: itself})
	root := semanticOwner(t, list.Element())
	before := semanticRevision(t, root, list.Element())
	for _, want := range []scene.ActionState{scene.Applied, scene.Unchanged} {
		filled, err := root.Invoke(t.Context(), list.Element().Target(), scene.ActionFill, "alp")
		if err != nil || filled.State != want || filled.Value != "alp" || list.Shown() != 2 {
			t.Fatalf("pattern = %+v, %v; %d rows", filled, err, list.Shown())
		}
	}
	if _, err := root.Invoke(t.Context(), list.Element().Target(), scene.ActionSelect, base.CollectionIndex{ContentRevision: before, Index: 0}); !errors.Is(err, scene.ErrUnavailable) {
		t.Fatalf("address from before the pattern = %v", err)
	}
	revision := semanticRevision(t, root, list.Element())
	read, err := root.Invoke(t.Context(), list.Element().Target(), base.ActionReadItems, base.CollectionQuery{ContentRevision: revision})
	testcheck.NoError(t, err)
	page := read.Value.(base.CollectionPage[string])
	if page.Total != 2 || page.Rows[1].Text != page.Rows[1].Item || !slices.Equal(page.Rows[1].Match.At, []int{0, 1, 2}) {
		t.Fatalf("matching rows = %+v", page)
	}
	selected, err := root.Invoke(t.Context(), list.Element().Target(), scene.ActionSelect, base.CollectionIndex{ContentRevision: revision, Index: 1})
	current, ok := list.Current()
	if err != nil || !ok || current != page.Rows[1].Item || selected.Value.(base.CollectionSelection[string]).Row.Item != current {
		t.Fatalf("ranked selection = %+v, %q, %v", selected, current, err)
	}
	unread := base.NewList(base.ListConfig[string]{Items: []string{"alpha"}})
	root = semanticOwner(t, unread.Element())
	if _, err := root.Invoke(t.Context(), unread.Element().Target(), scene.ActionFill, "alp"); !errors.Is(err, scene.ErrActionNotFound) {
		t.Fatalf("a list that reads nothing offered a pattern: %v", err)
	}
}

func TestSelectActionsNameOptionsByKey(t *testing.T) {
	field := base.NewSelect(base.SelectConfig[int]{Options: []base.Option[int]{{Label: "one", Value: 1}, {Key: "again", Label: "one", Value: 2}}})
	root := semanticOwner(t, field.Element())
	for _, want := range []scene.ActionState{scene.Applied, scene.Unchanged} {
		result, err := root.Invoke(t.Context(), field.Element().Target(), scene.ActionSelect, "again")
		if err != nil || result.State != want || result.Value.(base.Option[int]).Value != 2 || chosenValue(field) != 2 {
			t.Fatalf("select = %+v, %v; chosen %d", result, err, chosenValue(field))
		}
	}
	if _, err := root.Invoke(t.Context(), field.Element().Target(), scene.ActionSelect, "two"); !errors.Is(err, scene.ErrUnavailable) {
		t.Fatalf("an option that is not on offer = %v", err)
	}
}

func TestMultiSelectActionsNameOptionsByKeyAndHonorTheLimit(t *testing.T) {
	multi := base.NewMultiSelect(base.MultiSelectConfig[int]{})
	multi.SetOptions([]base.Option[int]{{Label: "one", Value: 1}, {Key: "again", Label: "one", Value: 1}, {Label: "two", Value: 2}})
	multi.SetLimit(1)
	root := semanticOwner(t, multi.Element())
	result, err := root.Invoke(t.Context(), multi.Element().Target(), scene.ActionSetValue, []string{"one", "one"})
	if err != nil || result.State != scene.Applied || !slices.Equal(result.Value.([]string), []string{"one"}) {
		t.Fatalf("set values = %+v, %v", result, err)
	}
	result, err = root.Invoke(t.Context(), multi.Element().Target(), scene.ActionSetValue, []string{"one"})
	if err != nil || result.State != scene.Unchanged {
		t.Fatalf("repeated chosen value = %+v, %v", result, err)
	}
	for _, keys := range [][]string{{"one", "again"}, {"three"}} {
		if _, err = root.Invoke(t.Context(), multi.Element().Target(), scene.ActionSetValue, keys); !errors.Is(err, scene.ErrUnavailable) {
			t.Fatalf("unavailable options %q = %v", keys, err)
		}
	}
	revision := semanticRevision(t, root, multi.Element())
	read, err := root.Invoke(t.Context(), multi.Element().Target(), base.ActionReadItems, base.CollectionQuery{ContentRevision: revision})
	testcheck.NoError(t, err)
	rows := read.Value.(base.CollectionPage[base.Option[int]]).Rows
	if len(rows) != 3 || !rows[0].Taken || rows[1].Taken || rows[2].Taken || rows[1].Item.Key != "again" {
		t.Fatalf("options with one label and value = %+v", rows)
	}
	observed, err := root.Observe(scene.Query{})
	if err != nil || observed.Nodes[0].Value != "one" {
		t.Fatalf("chosen semantic value = %+v, %v", observed, err)
	}
}

func TestTreeActionsOperateOnCurrentBranches(t *testing.T) {
	tree := base.NewTree(outline("branch", " leaf"))
	root := semanticOwner(t, tree.Element())
	address := base.CollectionIndex{ContentRevision: semanticRevision(t, root, tree.Element())}
	expanded, err := root.Invoke(t.Context(), tree.Element().Target(), scene.ActionExpand, address)
	if err != nil || expanded.State != scene.Applied || expanded.Value != true || tree.Shown() != 2 {
		t.Fatalf("expand = %+v, %v", expanded, err)
	}
	if _, err = root.Invoke(t.Context(), tree.Element().Target(), scene.ActionCollapse, address); !errors.Is(err, scene.ErrUnavailable) {
		t.Fatalf("stale branch address = %v", err)
	}
	address.ContentRevision = semanticRevision(t, root, tree.Element())
	repeated, err := root.Invoke(t.Context(), tree.Element().Target(), scene.ActionExpand, address)
	if err != nil || repeated.State != scene.Unchanged {
		t.Fatalf("repeated expand = %+v, %v", repeated, err)
	}
	leaf := address
	leaf.Index = 1
	if _, err = root.Invoke(t.Context(), tree.Element().Target(), scene.ActionExpand, leaf); !errors.Is(err, scene.ErrUnavailable) {
		t.Fatalf("leaf expansion = %v", err)
	}
	read, err := root.Invoke(t.Context(), tree.Element().Target(), base.ActionReadItems, base.CollectionQuery{ContentRevision: address.ContentRevision})
	testcheck.NoError(t, err)
	if rows := read.Value.(base.CollectionPage[string]).Rows; !rows[0].Branch || !rows[0].Open || rows[1].Branch || rows[1].Depth != 1 {
		t.Fatalf("rows of an open branch = %+v", rows)
	}
	collapsed, err := root.Invoke(t.Context(), tree.Element().Target(), scene.ActionCollapse, address)
	if err != nil || collapsed.State != scene.Applied || collapsed.Value != false || tree.Shown() != 1 {
		t.Fatalf("collapse = %+v, %v", collapsed, err)
	}
}

func TestSemanticSortIsExplicitIdempotentAndInvalidatesRowAddresses(t *testing.T) {
	table := numbers(cmp.Compare[int], 3, 1, 2)
	root := semanticOwner(t, table.Element())
	before := semanticRevision(t, root, table.Element())
	order := base.SortOrder{Column: 0, Descending: true}
	result, err := root.Invoke(t.Context(), table.Element().Target(), base.ActionSort, order)
	if err != nil || result.State != scene.Applied || !slices.Equal(shownItems(table), []int{3, 2, 1}) {
		t.Fatalf("sort = %+v, %v", result, err)
	}
	returned := result.Value.(*base.SortOrder)
	returned.Column = 10
	if current, _ := table.Sorted(); current.Column != 0 {
		t.Fatal("sort result aliases owned order")
	}
	result, err = root.Invoke(t.Context(), table.Element().Target(), base.ActionSort, order)
	if err != nil || result.State != scene.Unchanged {
		t.Fatalf("repeated explicit order = %+v, %v", result, err)
	}
	if _, err = root.Invoke(t.Context(), table.Element().Target(), scene.ActionSelect, base.CollectionIndex{ContentRevision: before}); !errors.Is(err, scene.ErrUnavailable) {
		t.Fatalf("pre-sort address = %v", err)
	}
	result, err = root.Invoke(t.Context(), table.Element().Target(), base.ActionClearSort, nil)
	if _, sorted := table.Sorted(); err != nil || result.State != scene.Applied || sorted || !slices.Equal(shownItems(table), []int{3, 1, 2}) {
		t.Fatalf("clear sort = %+v, %v", result, err)
	}
}

func TestAnActionSaysWhetherItChangedAnythingAndWhetherItWasTaken(t *testing.T) {
	volume := 1
	list := base.NewList(base.ListConfig[string]{
		Items: []string{"volume"},
		Actions: []base.RowAction{
			{ID: scene.ActionIncrement, Label: "Increase value", Action: base.Increase},
			{ID: scene.ActionDecrement, Label: "Decrease value", Action: base.Decrease},
		},
		Act: func(_ context.Context, item string, action keymap.Action) (scene.ActionState, error) {
			if item != "volume" {
				t.Fatal("action reached the wrong item")
			}
			if action != base.Increase {
				return scene.Unchanged, scene.ErrUnavailable
			}
			if volume == 2 {
				return scene.Unchanged, nil
			}
			volume++
			return scene.Applied, nil
		},
	})
	root := semanticOwner(t, list.Element())
	address := base.CollectionIndex{ContentRevision: semanticRevision(t, root, list.Element())}
	for _, expected := range []scene.ActionState{scene.Applied, scene.Unchanged} {
		result, err := root.Invoke(t.Context(), list.Element().Target(), scene.ActionIncrement, address)
		if err != nil || result.State != expected || volume != 2 {
			t.Fatalf("increase = %+v, volume=%d, error=%v", result, volume, err)
		}
	}
	declined, err := root.Invoke(t.Context(), list.Element().Target(), scene.ActionDecrement, address)
	if !errors.Is(err, scene.ErrUnavailable) || declined.State != scene.Unchanged {
		t.Fatalf("declined action = %+v, %v", declined, err)
	}
}

func TestViewportScrollActionUsesThePresentedScrollOwner(t *testing.T) {
	scenes := scenetest.For(t)

	viewport := base.NewViewport(base.ViewportConfig{Content: scenes.Element(&tall{rows: 10})})
	root := semanticOwner(t, viewport.Element())
	prepared, err := root.Prepare(grid.NewSurface(8, 3).View())
	testcheck.NoError(t, err)
	prepared.Commit(1)
	result, err := root.Invoke(t.Context(), viewport.Element().Target(), base.ActionScroll, base.ScrollRequest{Rows: 4})
	if err != nil || result.State != scene.Applied || result.Value != 4 || viewport.Scroll().Offset() != 4 {
		t.Fatalf("scroll = %+v, %v", result, err)
	}
	viewport.SetContent(scene.Element{})
	if _, err := root.Invoke(t.Context(), viewport.Element().Target(), base.ActionScroll, base.ScrollRequest{Rows: 1}); !errors.Is(err, scene.ErrUnavailable) {
		t.Fatalf("empty viewport scroll = %v", err)
	}
}

// A document read beside a decision scrolls by the keys forwarded to it while the
// decision keeps the arrows.
func TestAViewportAnswersForwardedKeysFromItsOwnMap(t *testing.T) {
	scenes := scenetest.For(t)

	pages := &keymap.Map{}
	pages.Bind(base.ScrollPageDown, input.Chord{Code: input.PageDown})
	viewport := base.NewViewport(base.ViewportConfig{Content: scenes.Element(&tall{rows: 10}), Keys: pages})
	viewport.Element().SetFocusable(nil)
	root := scenes.Mount(viewport.Element())
	root.Draw(grid.NewSurface(8, 3).View())
	if viewport.Bindings().Handle(input.Key{Code: input.Down}) {
		t.Fatal("a key outside the viewport's map was consumed")
	}
	if !viewport.Bindings().Handle(input.Key{Code: input.PageDown}) || viewport.Scroll().Offset() == 0 {
		t.Fatalf("forwarded page key: offset %d", viewport.Scroll().Offset())
	}
}

func TestFormCancellationActionNamesThePendingAttempt(t *testing.T) {
	cancellations := 0
	form := base.NewForm(base.FormConfig{
		Submit: func(base.SubmissionID) (scene.ActionState, error) { return scene.Started, nil },
		Cancel: func(base.SubmissionID) error { cancellations++; return nil },
	})
	root := semanticOwner(t, form.Element())
	submitted, err := root.Invoke(t.Context(), form.Element().Target(), scene.ActionSubmit, nil)
	if err != nil || submitted.State != scene.Started {
		t.Fatalf("submit = %+v, %v", submitted, err)
	}
	id := submitted.Value.(base.SubmissionID)
	read, err := root.Invoke(t.Context(), form.Element().Target(), base.ActionReadSubmission, nil)
	if err != nil || read.State != scene.Unchanged || read.Value.(base.Submission).ID != id {
		t.Fatalf("pending submission discovery = %+v, %v", read, err)
	}
	cancelled, err := root.Invoke(t.Context(), form.Element().Target(), base.ActionCancel, id)
	if err != nil || cancelled.State != scene.Started || cancellations != 1 || form.Submission().State != base.SubmissionPending {
		t.Fatalf("cancel request = %+v, %v", cancelled, err)
	}
	if !form.Settle(id, base.SubmissionOutcome{Cancelled: true}) {
		t.Fatal("pending cancellation could not settle")
	}
	if _, err := root.Invoke(t.Context(), form.Element().Target(), scene.ActionSubmit, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := root.Invoke(t.Context(), form.Element().Target(), base.ActionCancel, id); !errors.Is(err, scene.ErrUnavailable) || cancellations != 1 {
		t.Fatalf("stale attempt cancellation = %v; calls=%d", err, cancellations)
	}
}
