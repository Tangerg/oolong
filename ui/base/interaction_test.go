package base_test

import (
	"context"
	"errors"
	"image"
	"runtime"
	"testing"
	"weak"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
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

func afterHash(e *base.Editor, config base.CompletionConfig) *base.Completion {
	config.Editor = e
	config.CurrentToken = func() (base.Token, bool) { return e.TokenAtCursor(base.Trigger{Prefix: "#"}) }
	return base.NewCompletion(config)
}

func TestBoundCompletionTracksPositionAndOwnsAcceptance(t *testing.T) {
	e := base.NewEditor(base.EditorConfig{})
	var asked inquiries[base.Token, []base.Candidate]
	c := afterHash(e, base.CompletionConfig{
		Accept: func(base.Candidate, base.Token) { e.SetText("#accepted") }, Source: asked.source,
	})
	e.SetText("x\nz #ab")
	e.MoveLeft()
	if len(asked) != 2 || asked[0].ended() == nil || asked[1].ended() != nil {
		t.Fatalf("asked %+v", asked.queries())
	}
	if q := asked[1].query; q.Query != "a" || q.PrefixStart() != 2 || !q.EndsLine(e) {
		t.Fatalf("query = %+v", q)
	}
	if !c.Submit(false) || !c.Bindings().Handle(key(input.Tab)) || !c.Pending() {
		t.Fatal("a pending lookup let an acceptance through")
	}
	asked[1].deliver([]base.Candidate{{Text: "abc"}})
	if !c.Submit(false) || e.Text() != "#accepted" || c.Pending() || len(asked) != 2 {
		t.Fatalf("acceptance left %q and asked %+v", e.Text(), asked.queries())
	}
	c.SetCurrentToken(func() (base.Token, bool) { return base.Token{Query: "elsewhere"}, true })
	if !c.Pending() || asked.last().query.Query != "elsewhere" {
		t.Fatalf("another rule for the token asked %+v", asked.queries())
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

func panicking(t *testing.T, want string, work func()) {
	t.Helper()
	defer func() {
		if got := recover(); got != want {
			t.Fatalf("panic = %v, want %q", got, want)
		}
	}()
	work()
}

func TestALookupThatPanicsLeavesTheSubmitKeyAndTheEditorAlone(t *testing.T) {
	e := base.NewEditor(base.EditorConfig{})
	var queries []string
	c := afterHash(e, base.CompletionConfig{Source: func(_ context.Context, token base.Token, deliver func([]base.Candidate)) {
		queries = append(queries, token.Query)
		if token.Query == "broken" {
			panic("lookup failed")
		}
		deliver([]base.Candidate{{Text: token.Query}})
	}})

	panicking(t, "lookup failed", func() { e.SetText("#broken") })
	if c.Submit(false) || c.Pending() {
		t.Fatal("a lookup nobody can answer consumed the submission")
	}
	e.SetText("#again")
	if got, open := c.Current(); !open || got.Text != "again" || len(queries) != 2 {
		t.Fatalf("after the panic %+v is on offer, asked %q", got, queries)
	}
}

func TestBoundAcceptanceDuringEditorNotificationDoesNotReopen(t *testing.T) {
	e := base.NewEditor(base.EditorConfig{})
	var c *base.Completion
	var lookups []string
	c = afterHash(e, base.CompletionConfig{
		Accept: func(candidate base.Candidate, _ base.Token) { e.SetText("#" + candidate.Text) },
		Source: func(_ context.Context, token base.Token, deliver func([]base.Candidate)) {
			lookups = append(lookups, token.Query)
			deliver([]base.Candidate{{Text: "result"}})
			if token.Query == "q" && !c.Submit(false) {
				t.Fatal("ready candidate was not accepted")
			}
		},
	})
	e.SetText("#q")
	if c.Open() || c.Pending() || len(lookups) != 1 || e.Text() != "#result" {
		t.Fatalf("acceptance reopened its replacement: text=%q lookups=%v", e.Text(), lookups)
	}
	e.MoveLeft()
	if !c.Open() || len(lookups) != 2 || lookups[1] != "resul" {
		t.Fatalf("cursor move did not refresh the replacement: %v", lookups)
	}
}

func TestAnOfferMadeDuringALookupOutlivesIt(t *testing.T) {
	e := base.NewEditor(base.EditorConfig{})
	var c *base.Completion
	c = afterHash(e, base.CompletionConfig{Source: func(_ context.Context, token base.Token, deliver func([]base.Candidate)) {
		c.Offer(token, []base.Candidate{{Text: "replacement"}})
		deliver([]base.Candidate{{Text: "late"}})
		panic("after replacement")
	}})
	panicking(t, "after replacement", func() { e.SetText("#q") })
	if row, open := c.Current(); !open || row.Text != "replacement" {
		t.Fatalf("newer offer was lost: %+v, open = %t", row, open)
	}
}

func TestOnlyTheEditorWithTheKeyboardIsCompleted(t *testing.T) {
	e := base.NewEditor(base.EditorConfig{Initial: "#a"})
	e.SetCursor(text.Position{Byte: 2})
	other := base.NewEditor(base.EditorConfig{})
	var asked inquiries[base.Token, []base.Candidate]
	c := afterHash(e, base.CompletionConfig{Source: asked.source})
	s := scenetest.For(t).Mount(scene.NewGroup(scene.GroupConfig{Items: []scene.Item{
		{Element: e.Element()}, {Element: c.Element()}, {Element: other.Element()},
	}}))
	focus := func(on *base.Editor) {
		t.Helper()
		if err := on.Element().RequestFocus(); err != nil {
			t.Fatal(err)
		}
		s.FlushNotifications()
	}
	if s.FlushNotifications(); !c.Pending() || len(asked) != 1 {
		t.Fatalf("on arrival the keyboard asked %+v", asked.queries())
	}
	if focus(other); c.Pending() || asked.last().ended() == nil {
		t.Fatal("the lookup outlived the keyboard")
	}
	if e.SetText("#ab"); len(asked) != 1 {
		t.Fatalf("an edit from elsewhere asked %+v", asked.queries())
	}
	focus(e)
	if asked.last().deliver([]base.Candidate{{Text: "abc"}}); len(asked) != 2 || !c.Open() {
		t.Fatalf("back at the editor it asked %+v, open = %t", asked.queries(), c.Open())
	}
	if err := other.Element().RequestFocus(); err != nil || c.Open() {
		t.Fatalf("candidates are on offer to another editor: %v", err)
	}
}

func TestACompletionOffTheScreenAsksOnlyOnItsReturn(t *testing.T) {
	e := base.NewEditor(base.EditorConfig{})
	var asked inquiries[base.Token, []base.Candidate]
	c := afterHash(e, base.CompletionConfig{Source: asked.source})
	editor, candidates := scene.Item{Element: e.Element()}, scene.Item{Element: c.Element()}
	page := scene.NewGroup(scene.GroupConfig{Items: []scene.Item{editor, candidates}})
	s := scenetest.For(t).Mount(page)
	show := func(items ...scene.Item) {
		t.Helper()
		testcheck.NoError(t, page.Set(items...))
		s.FlushNotifications()
	}
	e.SetText("#a")
	if show(editor); c.Pending() || asked.last().ended() == nil {
		t.Fatal("candidates nobody can see are still looked up")
	}
	e.SetText("#ab")
	if asked.last().deliver([]base.Candidate{{Text: "late"}}); len(asked) != 1 || c.Open() || c.Pending() {
		t.Fatalf("off the screen it asked %+v, open = %t", asked.queries(), c.Open())
	}
	if show(editor, candidates); len(asked) != 2 || asked.last().query.Query != "ab" || !c.Pending() {
		t.Fatalf("back on the screen it asked %+v", asked.queries())
	}
	if e.Insert("c"); len(asked) != 3 {
		t.Fatalf("one edit after its return it has asked %+v", asked.queries())
	}
}

func TestAnEditorKeepsNoCompletionThatIsGone(t *testing.T) {
	e := base.NewEditor(base.EditorConfig{})
	page := scene.NewGroup(scene.GroupConfig{Items: []scene.Item{{Element: e.Element()}}})
	s := scenetest.For(t).Mount(page)
	asked := 0
	gone := func() weak.Pointer[base.Completion] {
		c := afterHash(e, base.CompletionConfig{Source: func(context.Context, base.Token, func([]base.Candidate)) { asked++ }})
		testcheck.NoError(t, page.Set(scene.Item{Element: e.Element()}, scene.Item{Element: c.Element()}))
		e.SetText("#a")
		s.Draw(grid.NewSurface(10, 2).View())
		testcheck.NoError(t, page.Set(scene.Item{Element: e.Element()}))
		s.FlushNotifications()
		return weak.Make(c)
	}()
	runtime.GC()
	if e.SetText("#ab"); gone.Value() != nil || asked != 1 {
		t.Fatalf("it is still there = %t, and was asked for candidates %d times", gone.Value() != nil, asked)
	}
	runtime.KeepAlive(s)
}

func TestAnEditThatLeavesTheTokenAloneAsksNothing(t *testing.T) {
	session := base.NewEditSession(base.EditSessionConfig{Initial: "#a\n"})
	e, peer := base.NewEditor(base.EditorConfig{Session: session}), base.NewEditor(base.EditorConfig{Session: session})
	var asked inquiries[base.Token, []base.Candidate]
	c := afterHash(e, base.CompletionConfig{Source: asked.source})
	e.SetCursor(text.Position{Byte: 2})
	peer.SetCursor(text.Position{Line: 1})
	if peer.Insert("note"); len(asked) != 1 || !c.Pending() {
		t.Fatalf("asked %+v", asked.queries())
	}
}

// offerScreen shows an editor above a completion that has no rule for the token, and
// another editor below both.
type offerScreen struct {
	t             *testing.T
	editor, other *base.Editor
	completion    *base.Completion
	root          *scenetest.Scene
	shown         base.CollectionIndex
}

func newOfferScreen(t *testing.T) *offerScreen {
	t.Helper()
	s := &offerScreen{
		t:      t,
		editor: base.NewEditor(base.EditorConfig{Initial: "@a", SingleLine: true}),
		other:  base.NewEditor(base.EditorConfig{SingleLine: true}),
	}
	s.completion = base.NewCompletion(base.CompletionConfig{Editor: s.editor, ClickAccept: true})
	s.root = scenetest.For(t).Mount(scene.NewGroup(scene.GroupConfig{
		Axis: layout.Down, Element: scene.ElementConfig{Shortcut: s.completion.Bindings().Answer},
		Items: []scene.Item{
			{Element: s.editor.Element(), Size: layout.Fixed(1)}, {Element: s.completion.Element(), Size: layout.Fixed(1)}, {Element: s.other.Element(), Size: layout.Fixed(1)},
		},
	}))
	return s
}

// offer offers alice for the whole text.
func (s *offerScreen) offer() {
	s.t.Helper()
	s.completion.Offer(base.Token{End: len(s.editor.Text())}, []base.Candidate{{Text: "alice"}})
	s.root.Draw(grid.NewSurface(12, 3).View())
	if !s.completion.Open() {
		s.t.Fatal("nothing is on offer to the editor with the keyboard")
	}
	s.shown = base.CollectionIndex{ContentRevision: semanticRevision(s.t, s.root.Root, s.completion.Element())}
}

// refuse tries to take what was offered in every way there is.
func (s *offerScreen) refuse() {
	s.t.Helper()
	before := s.editor.Text()
	s.root.Handle(key(input.Tab))
	s.root.Handle(click(1, 1))
	s.root.Handle(input.Mouse{Action: input.MouseUp, Pos: image.Pt(1, 1)})
	_, err := s.root.Invoke(s.t.Context(), s.completion.Element().Target(), scene.ActionActivate, s.shown)
	if s.completion.Open() || s.completion.Do(base.Accept) || !errors.Is(err, scene.ErrUnavailable) || s.editor.Text() != before {
		s.t.Fatalf("the offer is open = %t, activation says %v and the text is %q", s.completion.Open(), err, s.editor.Text())
	}
}

func TestAnOfferStandsOnlyWhereItWasMade(t *testing.T) {
	s := newOfferScreen(t)
	s.offer()
	testcheck.NoError(t, s.other.Element().RequestFocus())
	s.refuse()
	testcheck.NoError(t, s.editor.Element().RequestFocus())
	if !s.completion.Do(base.Accept) || s.editor.Text() != "alice" {
		t.Fatalf("back at its editor accepting left %q", s.editor.Text())
	}
}

func TestAnOfferWithoutARuleForItsTokenEndsWithTheNextChange(t *testing.T) {
	for _, change := range []struct {
		name string
		make func(*base.Editor)
	}{
		{"typing", func(e *base.Editor) { e.Insert("b") }},
		{"typing that is undone", func(e *base.Editor) { e.Insert("b"); e.Undo() }},
		{"another cursor", (*base.Editor).MoveLeft},
		{"a cursor that comes back", func(e *base.Editor) { e.MoveLeft(); e.MoveRight() }},
		{"a selection", (*base.Editor).SelectAll},
		{"a selection that is dropped", func(e *base.Editor) { e.SelectAll(); e.SelectNone() }},
	} {
		t.Run(change.name, func(t *testing.T) {
			s := newOfferScreen(t)
			s.offer()
			change.make(s.editor)
			s.refuse()
			s.offer()
			if s.root.Handle(key(input.Tab)); s.editor.Text() != "alice" {
				t.Fatalf("a new offer left %q", s.editor.Text())
			}
		})
	}
}

func TestAcceptingPutsTheCandidateInPlaceOfTheWholeToken(t *testing.T) {
	e := base.NewEditor(base.EditorConfig{})
	c := afterHash(e, base.CompletionConfig{Source: func(_ context.Context, _ base.Token, deliver func([]base.Candidate)) {
		deliver([]base.Candidate{{Text: "abacus"}})
	}})
	accept := func(from string) {
		t.Helper()
		e.SetText(from)
		for range 2 {
			e.MoveLeft()
		}
		if !c.Do(base.Accept) || e.Text() != "x #abacus" || c.Open() {
			t.Fatalf("acceptance left %q, open = %t", e.Text(), c.Open())
		}
		if c.Refresh(); c.Open() {
			t.Fatal("what was just accepted is offered again")
		}
	}
	accept("x #abcd")
	c.SetAccept(func(base.Candidate, base.Token) {})
	c.SetAccept(nil)
	accept("x #abzz")
}

func TestCandidatesHandedOverForAnEditorEndWithTheirToken(t *testing.T) {
	e := base.NewEditor(base.EditorConfig{})
	c := afterHash(e, base.CompletionConfig{})
	e.SetText("#a")
	token, _ := c.CurrentToken()
	c.Offer(token, []base.Candidate{{Text: "abc"}})
	if !c.Open() {
		t.Fatal("nothing is on offer")
	}
	if e.Insert("b"); c.Open() {
		t.Fatal("the candidates outlived the token they were for")
	}
}

func TestASourceNeedsATokenToBeAskedAbout(t *testing.T) {
	panicking(t, "base: a completion Source needs CurrentToken", func() {
		base.NewCompletion(base.CompletionConfig{Source: func(context.Context, base.Token, func([]base.Candidate)) {}})
	})
}
