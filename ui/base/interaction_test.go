package base_test

import (
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
)

func TestStructuredBaselineAndRemoval(t *testing.T) {
	e := base.NewEditor(base.EditorConfig{})
	n := 0
	defer e.Session().Subscribe(func(base.ChangeMap) { n++ })()
	e.ResetContent("α\nb", []base.InlineElement{
		{At: 2, Spec: base.ElementSpec{Text: "A", Kind: 1, Value: 10}},
		{At: 3, Spec: base.ElementSpec{Text: "B", Kind: 2}},
		{At: 3, Spec: base.ElementSpec{Text: "C", Kind: 1, SpaceAfter: true}},
	})
	e.Undo()
	if n != 1 || e.Text() != "αA\nBC b" {
		t.Fatalf("baseline = %q, %d publications", e.Text(), n)
	}
	plain, inline := e.Snapshot().Content.Split()
	if plain != "α\nb" || len(inline) != 3 || inline[0].Spec.Value != 10 || inline[2].At != 3 || !inline[2].Spec.SpaceAfter {
		t.Fatalf("split = %q, %v", plain, inline)
	}
	id := e.Elements()[1].ID
	e.RemoveElements(1)
	if e.Text() != "α\nBb" || n != 2 || e.Elements()[0].ID != id {
		t.Fatal("partial or destructive removal")
	}
	e.Undo()
	if e.Text() != "αA\nBC b" || len(e.Elements()) != 3 {
		t.Fatal("removal did not undo together")
	}
}

func TestElementSpaceRequiresOwnership(t *testing.T) {
	e := base.NewEditor(base.EditorConfig{Initial: "x"})
	e.InsertElement(base.ElementSpec{Text: "[n]", SpaceAfter: true})
	e.DeleteBack()
	e.Insert(" next")
	plain, inline := e.Snapshot().Content.Split()
	e.RemoveElements(0)
	if plain != "x next" || e.Text() != plain || inline[0].Spec.SpaceAfter {
		t.Fatalf("manual separator claimed: %q, %q", plain, e.Text())
	}
}

func TestKillPreservesValuesUntilReset(t *testing.T) {
	e := base.NewEditor(base.EditorConfig{})
	original := e.InsertElement(base.ElementSpec{Text: "n", Value: 42})
	e.KillToStart()
	e.Yank()
	e.Yank()
	got := e.Elements()
	if len(got) != 2 || got[0].ID == original.ID || got[0].ID == got[1].ID || got[1].ID.Value() != 42 {
		t.Fatalf("yank = %v", got)
	}
	e.KillToStart()
	target := e.Target()
	e.ResetContent("", nil)
	e.Yank()
	e.Undo()
	if target.Current(e) || e.Text() != "" {
		t.Fatal("empty reset retained old edit rights or history")
	}
	field := base.NewText(base.TextConfig{Mask: "*"})
	field.SetText("old")
	field.Reset("")
	field.Handle(input.Key{Rune: '_', Mods: input.Ctrl})
	if field.Text() != "" {
		t.Fatal("old field recovered")
	}
}

func TestBoundCompletionTracksPositionAndOwnsAcceptance(t *testing.T) {
	e := base.NewEditor(base.EditorConfig{})
	token := func() (base.Token, bool) { return e.TokenAtCursor(base.Trigger{Prefix: "#"}) }
	c := base.NewCompletion(base.CompletionConfig{CurrentToken: token, Accept: func(base.Candidate, base.Token) { e.SetText("#accepted") }})
	var requests []base.CompletionRequest
	var cancelled int
	defer c.Bind(e, func(r base.CompletionRequest, _ base.Token) func() {
		requests = append(requests, r)
		return func() { cancelled++ }
	})()
	e.SetText("x\nz #ab")
	e.MoveLeft()
	q, ok := token()
	if !ok || q.Query != "a" || q.PrefixStart() != 2 || !q.EndsLine(e) || len(requests) != 2 || cancelled != 1 || !c.Submit(false) {
		t.Fatalf("query=%v requests=%d cancelled=%d", q, len(requests), cancelled)
	}
	rows := []base.Candidate{{Text: "abc"}}
	if c.Resolve(requests[0], rows) || !c.Resolve(requests[1], rows) || !c.Submit(false) {
		t.Fatal("incorrect reply routing")
	}
	if e.Text() != "#accepted" || c.Pending() || len(requests) != 2 {
		t.Fatal("acceptance triggered another lookup")
	}
}

func TestCompletionNeedsPresentedSelection(t *testing.T) {
	var accepted string
	c := base.NewCompletion(base.CompletionConfig{Accept: func(c base.Candidate, _ base.Token) { accepted = c.Text }})
	f := scenetest.For(t).Mount(c.Element())
	c.Offer(base.Token{}, []base.Candidate{{Text: "first"}})
	f.Draw(grid.NewSurface(12, 0).View())
	if !c.Submit(false) || accepted != "" {
		t.Fatal("invisible selection submitted")
	}
	f.Draw(grid.NewSurface(12, 2).View())
	c.Offer(base.Token{}, []base.Candidate{{Text: "second"}})
	if !c.Handle(input.Key{Code: input.Tab}) || accepted != "" {
		t.Fatal("unwritten selection accepted")
	}
	f.Draw(grid.NewSurface(12, 2).View())
	if !c.Submit(false) || accepted != "second" {
		t.Fatalf("accepted %q", accepted)
	}
}

func TestBorrowedHistoryRestoresDistinctDraft(t *testing.T) {
	c := base.BrowseHistory([]int{2, 3}, "original")
	newest, _ := c.Back()
	oldest, _ := c.Back()
	_, older := c.Back()
	next, _ := c.Forward()
	_, newer := c.Forward()
	at, n := c.Position()
	if newest != 3 || oldest != 2 || older || next != 3 || newer || at != 0 || n != 2 || c.Draft() != "original" {
		t.Fatal("walk did not return to original draft")
	}
}
