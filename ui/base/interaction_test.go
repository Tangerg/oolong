package base_test

import (
	"context"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
)

func TestCommandCandidatesRankVisibleFieldsAndPreserveHighlights(t *testing.T) {
	var commands base.Commands[int]
	commands.Add(base.Command{Name: "open", Title: "状态"}, 1)
	commands.Add(base.Command{Name: "状态", Title: "状态"}, 2)
	commands.Add(base.Command{Name: "status", Aliases: []string{"形态"}}, 3)
	rows := commands.Candidates("态", func(c base.Command) string { return c.Title })
	if len(rows) != 3 || rows[0].Text != "状态" || rows[1].Text != "status" || rows[2].Text != "open" {
		t.Fatalf("ranking = %v", rows)
	}
	row := rows[2].WithPrefix("›")
	if row.Detail != "状态" || row.Label != "›open" || row.Text != "open" || len(row.LabelMatches) != 0 || len(row.DetailMatches) != 1 || row.DetailMatches[0] != len("状") || rows[2].DetailMatches[0] != len("状") {
		t.Fatalf("highlight = %v", row)
	}
	row.DetailMatches[0] = 0
	if rows[2].DetailMatches[0] != len("状") {
		t.Fatal("prefix decoration shared detail offsets")
	}
	named := rows[0].WithPrefix("›")
	if len(named.LabelMatches) != 1 || named.LabelMatches[0] != len("›状") || rows[0].LabelMatches[0] != len("状") {
		t.Fatalf("decorated name = %+v, source = %+v", named, rows[0])
	}
}

func TestKeyboardActivationRequiresTheWrittenRow(t *testing.T) {
	var chosen string
	choose := func(_ context.Context, item string, _ keymap.Action) (scene.ActionState, error) {
		chosen = item
		return scene.Applied, nil
	}
	list := base.NewList(base.ListConfig[string]{Items: []string{"first", "second"}, Act: choose})
	root := scenetest.For(t).Mount(list.Element())
	enter := input.Key{Code: input.Enter}
	blocked := func() {
		t.Helper()
		if _, ok := list.PresentedCurrent(); ok || !list.Bindings().Handle(enter) || chosen != "" {
			t.Fatalf("unseen item available or key leaked: %q", chosen)
		}
	}
	blocked()
	view := grid.NewSurface(12, 2).View()
	root.Draw(view)
	list.Select(1)
	blocked()
	root.Draw(view)
	list.SetItems([]string{"A", "B"})
	blocked()
	root.Draw(grid.NewSurface(12, 0).View())
	blocked()
	root.Draw(view)
	if !list.Bindings().Handle(enter) || chosen != "B" {
		t.Fatalf("chosen %q", chosen)
	}

	list = base.NewList(base.ListConfig[string]{Items: []string{"red", "green"}, Text: itself, Act: choose})
	root = scenetest.For(t).Mount(list.Element())
	root.Draw(view)
	list.SetPattern("gr")
	if _, ok := list.PresentedCurrent(); ok || !list.Bindings().Handle(enter) || chosen != "B" {
		t.Fatal("unpainted match accepted")
	}
	root.Draw(view)
	if v, ok := list.PresentedCurrent(); !ok || v != "green" || !list.Bindings().Handle(enter) || chosen != v {
		t.Fatalf("matching selection = %q, chosen = %q", v, chosen)
	}
}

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

func TestElementAdmissionCannotReenterTheDocument(t *testing.T) {
	var e *base.Editor
	s := base.NewEditSession(base.EditSessionConfig{AcceptElements: func(base.EditContent) bool { e.Insert("interrupted"); return true }})
	e = base.NewEditor(base.EditorConfig{Session: s})
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("reentrant edit was admitted")
			}
		}()
		e.InsertElement(base.ElementSpec{Text: "outside"})
	}()
	e.Insert("after")
	if e.Text() != "after" || len(e.Elements()) != 0 {
		t.Fatalf("incomplete transaction: %q", e.Text())
	}
}

func TestRejectedStructuredEditLeavesHistoryAndSelectionIntact(t *testing.T) {
	var refused int
	doc := base.NewEditSession(base.EditSessionConfig{AcceptElements: func(content base.EditContent) bool {
		_, items := content.Split()
		if len(items) > 1 {
			refused++
			return false
		}
		return true
	}})
	e := base.NewEditor(base.EditorConfig{Session: doc})
	e.InsertElement(base.ElementSpec{Text: "node", Value: 7})
	e.KillToStart()
	e.Yank()
	e.Insert("!")
	before := e.Snapshot()
	revision := doc.Revision()
	updates := 0
	defer doc.Subscribe(func(base.ChangeMap) { updates++ })()
	e.Yank()
	e.ResetContent("other", []base.InlineElement{{Spec: base.ElementSpec{Text: "A"}}, {Spec: base.ElementSpec{Text: "B"}}})
	if updates != 0 || doc.Revision() != revision || e.Text() != before.Content.Text() || e.Cursor() != before.Cursor || refused != 2 {
		t.Fatalf("rejected edits changed document: %q, %d notifications, %d refusals", e.Text(), updates, refused)
	}
	e.Undo()
	if e.Text() != "node" {
		t.Fatalf("rejected edit took an undo step: %q", e.Text())
	}
	e.SelectAll()
	e.Yank()
	if len(e.Elements()) != 1 || e.Text() != "node" || refused != 2 {
		t.Fatal("replacement counted an element it removed")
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
	masked := base.NewEditor(base.EditorConfig{Mask: "*"})
	masked.SetText("old")
	masked.Session().Reset("")
	masked.Bindings().Handle(input.Key{Rune: '_', Mods: input.Ctrl})
	if masked.Text() != "" {
		t.Fatal("a masked editor recovered what was reset")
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
	if !c.Bindings().Handle(input.Key{Code: input.Tab}) || accepted != "" {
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

func TestInitialLookupPanicDetachesItsBinding(t *testing.T) {
	e := base.NewEditor(base.EditorConfig{})
	e.SetText("#first")
	c := base.NewCompletion(base.CompletionConfig{CurrentToken: func() (base.Token, bool) {
		return e.TokenAtCursor(base.Trigger{Prefix: "#"})
	}})
	var abandoned base.CompletionRequest
	func() {
		defer func() {
			if got := recover(); got != "lookup failed" {
				t.Fatalf("lookup panic = %v", got)
			}
		}()
		c.Bind(e, func(request base.CompletionRequest, _ base.Token) func() {
			abandoned = request
			panic("lookup failed")
		})
	}()
	if c.Pending() || c.Resolve(abandoned, []base.Candidate{{Text: "stale"}}) {
		t.Fatal("failed Bind left a deliverable request without a detach handle")
	}
	var queries []string
	defer c.Bind(e, func(request base.CompletionRequest, token base.Token) func() {
		queries = append(queries, token.Query)
		c.Resolve(request, []base.Candidate{{Text: token.Query}})
		return nil
	})()
	e.SetText("#second")
	if len(queries) != 2 || queries[0] != "first" || queries[1] != "second" {
		t.Fatalf("rebound lookups = %v", queries)
	}
}

func TestInterruptedLookupCannotConsumeTheSubmitKey(t *testing.T) {
	for _, mode := range []string{"lookup", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			e := base.NewEditor(base.EditorConfig{})
			e.SetText("#initial")
			c := base.NewCompletion(base.CompletionConfig{CurrentToken: func() (base.Token, bool) {
				return e.TokenAtCursor(base.Trigger{Prefix: "#"})
			}})
			var prior base.CompletionRequest
			defer c.Bind(e, func(request base.CompletionRequest, token base.Token) func() {
				switch token.Query {
				case "initial":
					prior = request
					return func() {
						if mode == "cancel" {
							panic(mode)
						}
					}
				case "broken":
					panic(mode)
				}
				c.Resolve(request, []base.Candidate{{Text: token.Query}})
				return nil
			})()
			func() {
				defer func() {
					if got := recover(); got != mode {
						t.Fatalf("panic = %v", got)
					}
				}()
				e.SetText("#broken")
			}()
			if c.Submit(false) || c.Pending() || c.Resolve(prior, []base.Candidate{{Text: "stale"}}) {
				t.Fatal("aborted lookup left an unreachable request consuming submission")
			}
			e.SetText("#again")
			if got, open := c.Current(); !open || got.Text != "again" {
				t.Fatalf("next lookup = %+v, open = %t", got, open)
			}
		})
	}
}

func TestBoundAcceptanceDuringEditorNotificationDoesNotReopen(t *testing.T) {
	e := base.NewEditor(base.EditorConfig{})
	c := base.NewCompletion(base.CompletionConfig{
		CurrentToken: func() (base.Token, bool) { return e.TokenAtCursor(base.Trigger{Prefix: "#"}) },
		Accept:       func(candidate base.Candidate, _ base.Token) { e.SetText("#" + candidate.Text) },
	})
	var lookups []string
	defer c.Bind(e, func(r base.CompletionRequest, token base.Token) func() {
		lookups = append(lookups, token.Query)
		c.Resolve(r, []base.Candidate{{Text: "result"}})
		if token.Query == "q" && !c.Submit(false) {
			t.Fatal("ready candidate was not accepted")
		}
		return nil
	})()
	e.SetText("#q")
	if c.Open() || c.Pending() || len(lookups) != 1 || e.Text() != "#result" {
		t.Fatalf("acceptance reopened its replacement: text=%q lookups=%v", e.Text(), lookups)
	}
	e.MoveLeft()
	if !c.Open() || len(lookups) != 2 || lookups[1] != "resul" {
		t.Fatalf("cursor move did not refresh the replacement: %v", lookups)
	}
}

func TestAbortingLookupPreservesASupersedingOffer(t *testing.T) {
	e := base.NewEditor(base.EditorConfig{})
	c := base.NewCompletion(base.CompletionConfig{
		CurrentToken: func() (base.Token, bool) { return e.TokenAtCursor(base.Trigger{Prefix: "#"}) },
	})
	defer c.Bind(e, func(_ base.CompletionRequest, token base.Token) func() {
		c.Offer(token, []base.Candidate{{Text: "replacement"}})
		panic("after replacement")
	})()
	func() {
		defer func() {
			if got := recover(); got != "after replacement" {
				t.Fatalf("panic = %v", got)
			}
		}()
		e.SetText("#q")
	}()
	if row, open := c.Current(); !open || row.Text != "replacement" {
		t.Fatalf("newer offer was lost: %+v, open = %t", row, open)
	}
}

func TestFailedBindRevokesARequestStartedByANestedEdit(t *testing.T) {
	e := base.NewEditor(base.EditorConfig{Initial: "#first"})
	c := base.NewCompletion(base.CompletionConfig{CurrentToken: func() (base.Token, bool) { return e.TokenAtCursor(base.Trigger{Prefix: "#"}) }})
	var abandoned base.CompletionRequest
	var cancelled int
	func() {
		defer func() {
			if p := recover(); p != "interrupted" {
				t.Fatalf("panic = %v", p)
			}
		}()
		c.Bind(e, func(req base.CompletionRequest, token base.Token) func() {
			if token.Query == "first" {
				e.SetText("#nested")
				panic("interrupted")
			}
			abandoned = req
			return func() { cancelled++ }
		})
	}()
	if cancelled != 1 || c.Submit(false) || c.Resolve(abandoned, []base.Candidate{{Text: "late"}}) {
		t.Fatalf("failed binding cancelled %d times, pending=%t", cancelled, c.Pending())
	}
}
