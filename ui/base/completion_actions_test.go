package base_test

import (
	"errors"
	"image"
	"strconv"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
)

func TestCompletionActionsExposeBoundedDetachedCandidates(t *testing.T) {
	candidates := make([]base.Candidate, base.DefaultCollectionPageSize+1)
	for i := range candidates {
		candidates[i] = base.Candidate{Text: strconv.Itoa(i), LabelMatches: []int{0}}
	}
	completion := base.NewCompletion(base.CompletionConfig{})
	completion.Offer(base.Token{}, candidates)
	root := semanticOwner(t, completion.Element())
	revision := semanticRevision(t, root, completion.Element())
	read, err := root.Invoke(t.Context(), completion.Element().Target(), base.ActionReadItems, base.CollectionQuery{ContentRevision: revision})
	if err != nil || read.State != scene.Unchanged {
		t.Fatalf("read = %+v, %v", read, err)
	}
	page := read.Value.(base.CollectionPage[base.Candidate])
	if page.ContentRevision != revision || page.Total != len(candidates) || page.Selected != 0 || len(page.Rows) != base.DefaultCollectionPageSize {
		t.Fatalf("page = %+v", page)
	}
	page.Rows[0].Item.Text = "changed snapshot"
	page.Rows[0].Item.LabelMatches[0] = 9
	current, _ := completion.Current()
	if current.Text != candidates[0].Text || current.LabelMatches[0] != 0 {
		t.Fatalf("read borrowed the owned candidate: %+v", current)
	}
	query := base.CollectionQuery{ContentRevision: revision, Start: base.DefaultCollectionPageSize, Limit: 1}
	read, err = root.Invoke(t.Context(), completion.Element().Target(), base.ActionReadItems, query)
	if err != nil || len(read.Value.(base.CollectionPage[base.Candidate]).Rows) != 1 {
		t.Fatalf("last page = %+v, %v", read, err)
	}
	query.Limit = base.MaxCollectionPageSize + 1
	if _, err = root.Invoke(t.Context(), completion.Element().Target(), base.ActionReadItems, query); !errors.Is(err, scene.ErrUnavailable) {
		t.Fatalf("unbounded page = %v", err)
	}
	address := base.CollectionIndex{ContentRevision: revision, Index: 1}
	selected, err := root.Invoke(t.Context(), completion.Element().Target(), scene.ActionSelect, address)
	if err != nil || selected.State != scene.Applied {
		t.Fatalf("selection = %+v, %v", selected, err)
	}
	selection := selected.Value.(base.CollectionSelection[base.Candidate])
	if selection.Address != address || !selection.Present || selection.Row.Item.Text != candidates[1].Text {
		t.Fatalf("selected candidate = %+v", selection)
	}
	selection.Row.Item.LabelMatches[0] = 9
	current, _ = completion.Current()
	if current.Text != candidates[1].Text || current.LabelMatches[0] != 0 {
		t.Fatalf("selection borrowed the owned candidate: %+v", current)
	}
}

func TestCompletionActionsRejectSupersededOffers(t *testing.T) {
	accepted := false
	completion := base.NewCompletion(base.CompletionConfig{Accept: func(base.Candidate, base.Token) { accepted = true }})
	completion.Offer(base.Token{Query: "a"}, []base.Candidate{{Text: "alpha"}, {Text: "apple"}})
	root := semanticOwner(t, completion.Element())
	revision := semanticRevision(t, root, completion.Element())
	address := base.CollectionIndex{ContentRevision: revision, Index: 1}
	completion.Offer(base.Token{Query: "b"}, []base.Candidate{{Text: "beta"}, {Text: "backup"}})
	for _, action := range []scene.ActionID{scene.ActionSelect, scene.ActionActivate} {
		if _, err := root.Invoke(t.Context(), completion.Element().Target(), action, address); !errors.Is(err, scene.ErrUnavailable) {
			t.Fatalf("stale %s = %v", action, err)
		}
	}
	if _, err := root.Invoke(t.Context(), completion.Element().Target(), base.ActionReadItems, base.CollectionQuery{ContentRevision: revision}); !errors.Is(err, scene.ErrUnavailable) {
		t.Fatalf("stale page = %v", err)
	}
	for _, call := range []struct {
		action scene.ActionID
		params any
	}{{scene.ActionSelect, 1}, {scene.ActionActivate, nil}} {
		if _, err := root.Invoke(t.Context(), completion.Element().Target(), call.action, call.params); !errors.Is(err, scene.ErrArgument) {
			t.Fatalf("unqualified %s = %v", call.action, err)
		}
	}
	current, _ := completion.Current()
	if accepted || current.Text != "beta" {
		t.Fatalf("stale intent changed replacement offer: accepted=%t current=%+v", accepted, current)
	}
}

func TestCompletionActivationAcceptsTheAddressedCandidate(t *testing.T) {
	var accepted base.Candidate
	var offered base.Token
	completion := base.NewCompletion(base.CompletionConfig{Accept: func(candidate base.Candidate, token base.Token) {
		candidate.LabelMatches[0] = 9
		accepted, offered = candidate, token
	}})
	token := base.Token{Query: "a"}
	completion.Offer(token, []base.Candidate{{Text: "alpha", LabelMatches: []int{0}}, {Text: "apple", LabelMatches: []int{0}}})
	root := semanticOwner(t, completion.Element())
	address := base.CollectionIndex{ContentRevision: semanticRevision(t, root, completion.Element())}
	completion.Do(base.SelectNext)
	result, err := root.Invoke(t.Context(), completion.Element().Target(), scene.ActionActivate, address)
	if err != nil || result.State != scene.Applied || accepted.Text != "alpha" || offered != token || completion.Open() {
		t.Fatalf("activation = %+v, %v, accepted=%+v token=%+v open=%t", result, err, accepted, offered, completion.Open())
	}
	if candidate := result.Value.(base.Candidate); candidate.Text != "alpha" || candidate.LabelMatches[0] != 0 {
		t.Fatalf("acceptance callback changed the result: %+v", candidate)
	}
}

// aroundCursor is a completion that is not bound to an editor. The test moves token and
// says whether there is one.
func aroundCursor(token *base.Token, present *bool) (*base.Completion, *inquiries[base.Token, []base.Candidate]) {
	asked := new(inquiries[base.Token, []base.Candidate])
	return base.NewCompletion(base.CompletionConfig{
		CurrentToken: func() (base.Token, bool) { return *token, *present }, Source: asked.source,
	}), asked
}

func TestADismissedTokenIsNotLookedUpAgainUntilItHasChanged(t *testing.T) {
	token, present := base.Token{Query: "a"}, true
	c, asked := aroundCursor(&token, &present)
	c.Refresh()
	if !c.Pending() || c.Open() {
		t.Fatal("the lookup is not pending")
	}
	dismiss := func() {
		t.Helper()
		if !c.Bindings().Handle(input.Key{Code: input.Esc}) || c.Pending() {
			t.Fatal("escape did not end the lookup")
		}
	}
	dismiss()
	if asked.last().deliver([]base.Candidate{{Text: "late"}}); c.Open() {
		t.Fatal("a dismissed lookup reopened the popup")
	}
	if c.Refresh(); c.Pending() || len(*asked) != 1 {
		t.Fatalf("asked %+v about a dismissed token without an edit", asked.queries())
	}

	for _, query := range []string{"ab", "a"} {
		token.Query = query
		c.Refresh()
	}
	if len(*asked) != 3 {
		t.Fatalf("an edit back to the dismissed token asked %+v", asked.queries())
	}
	dismiss()
	for _, there := range []bool{false, true} {
		present = there
		c.Refresh()
	}
	if len(*asked) != 4 {
		t.Fatalf("returning to the dismissed token asked %+v", asked.queries())
	}
}

func TestCandidatesAreOnOfferOnlyForTheTokenAtTheCursor(t *testing.T) {
	token, present := base.Token{Query: "a"}, true
	c, asked := aroundCursor(&token, &present)
	found := []base.Candidate{{Text: "answer"}}
	c.Refresh()
	if asked.last().deliver(found); c.Pending() || !c.Open() {
		t.Fatal("the token did not get its candidates")
	}
	// What the source searches has changed, so the earlier candidates mean nothing.
	if c.Refresh(); !c.Pending() || c.Open() {
		t.Fatal("the earlier candidates are still on offer")
	}
	// The cursor moves without telling the completion.
	token.Query = "other"
	if asked.last().deliver(found); c.Open() {
		t.Fatal("candidates for another token are on offer")
	}
	c.Refresh()
	present = false
	if c.Refresh(); asked.last().ended() == nil || c.Pending() {
		t.Fatal("a token the cursor left is still looked up")
	}
}

func TestCompletionClickAcceptsOnlyThePressedOffer(t *testing.T) {
	var got []string
	c := base.NewCompletion(base.CompletionConfig{ClickAccept: true, Accept: func(candidate base.Candidate, _ base.Token) { got = append(got, candidate.Text) }})
	offer(c, "one", "two")
	root := scenetest.For(t).Mount(c)
	draw := func() { root.Draw(grid.NewSurface(12, 3).View()) }
	down := input.Mouse{Action: input.MouseDown, Button: input.ButtonLeft, Pos: image.Pt(1, 1)}
	up := input.Mouse{Action: input.MouseUp, Pos: down.Pos}
	draw()
	root.Handle(down)
	offer(c, "three", "four")
	draw()
	root.Handle(up)
	root.Handle(down)
	root.Handle(up)
	if c.Open() || len(got) != 1 || got[0] != "four" {
		t.Fatalf("clicked candidates = %q, open = %v", got, c.Open())
	}
}
