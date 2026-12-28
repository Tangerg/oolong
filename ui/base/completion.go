package base

import (
	"cmp"
	"context"
	"strconv"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
)

// Completion offers candidates for the token at the cursor and lets the user take one.
// The caller mounts its element near the text. A Completion must not be copied after
// first use.
type Completion struct {
	currentToken func() (Token, bool)
	width        func(Candidate) int
	accept       func(c Candidate, t Token)

	list   rows[Candidate, struct{}]
	lookup *Lookup[Token, []Candidate]
	editor *Editor
	// follower is nil without an Editor or a Source.
	follower *follower
	// subject is what the candidates, or a lookup in progress, are for.
	subject *completionSubject
	// accepting is set while Accept runs, which changes the text.
	accepting bool
}

// completionSubject is a token that was looked up or given candidates. It stays even if
// nothing was found, so that it is looked up only once.
type completionSubject struct {
	token Token
	// location is where the editor was. Without CurrentToken, only another one shows that the
	// user has moved on.
	location uint64
	// finished means that the user dismissed the candidates or took one.
	finished bool
}

// DefaultCompletionRows is how many candidates are visible at once by default.
const DefaultCompletionRows = 8

type CompletionConfig struct {
	// Look may be nil, which uses the zero [Look].
	Look LookSource
	// Editor holds the text to complete. While the completion is mounted and the editor has
	// focus, Source is asked whenever CurrentToken changes. Without an Editor, call
	// [Completion.Refresh] after the cursor of the input has moved.
	Editor *Editor
	// CurrentToken returns the token at the cursor, and an offer is open while that is the
	// token it was made for. Without it, an offer ends with the next change of the text,
	// cursor or selection of Editor, even if that is undone, or without an Editor when it is
	// dismissed. It must be pure.
	CurrentToken func() (Token, bool)
	// Source looks up candidates in the way described at [LookupConfig].
	Source func(ctx context.Context, token Token, deliver func([]Candidate))
	// Row draws one candidate. Nil uses [PaintCandidate].
	Row RowPainter[Candidate]
	// Width returns how many columns Row needs. Nil uses [Candidate.Width]. It must be pure.
	Width func(Candidate) int
	// MaxRows limits how many candidates are visible at once. Zero uses
	// [DefaultCompletionRows].
	MaxRows int
	// Keys may be nil, which uses [DefaultCompletionKeys].
	Keys *keymap.Map
	// Accept runs when the user takes a candidate for a token. The completion has closed by
	// then, so Accept may change the text. Nil replaces the token in Editor. Without an
	// Editor either, the key stays unused.
	Accept func(Candidate, Token)
	// ClickAccept makes a click take a candidate instead of selecting it.
	ClickAccept bool
}

// NewCompletion panics for a negative MaxRows and for a Source without a CurrentToken.
// Source is not asked before the completion is mounted, Editor changes or
// [Completion.Refresh] is called.
func NewCompletion(config CompletionConfig) *Completion {
	requireNonNegative("completion MaxRows", config.MaxRows)
	if config.Source != nil && config.CurrentToken == nil {
		panic("base: a completion Source needs CurrentToken")
	}
	c := &Completion{currentToken: config.CurrentToken, width: Candidate.Width, editor: config.Editor}
	c.accept = c.acceptance(config.Accept)
	if measure := config.Width; measure != nil {
		c.width = func(candidate Candidate) int { return measure(candidate.snapshot()) }
	}
	if config.Source != nil {
		c.lookup = NewLookup(LookupConfig[Token, []Candidate]{
			Source: config.Source, Answered: func(_ Token, found []Candidate) { c.replace(c.subject, found) },
		})
	}
	policy := rowsPolicy[Candidate, struct{}]{
		paint: PaintCandidate,
		describe: func(_ int, row Row[Candidate]) Row[Candidate] {
			row.Item = row.Item.snapshot()
			return row
		},
		handle: func(row int, action keymap.Action) bool {
			if action != Accept {
				return false
			}
			_, handled := c.acceptIndex(row)
			return handled
		},
	}
	if config.ClickAccept {
		policy.click = Accept
	}
	c.list.configure(RowsConfig[Candidate]{
		Text: Candidate.DisplayLabel, Row: config.Row, Look: config.Look, MaxRows: cmp.Or(config.MaxRows, DefaultCompletionRows),
	}, policy)
	c.list.attach(scene.NewElement(scene.ElementConfig{
		Enabled:  c.Open,
		Measure:  c.measure,
		Paint:    c.Draw,
		Handle:   c.list.handleEvent,
		Attached: c.follow,
		Detached: c.forget,
		Semantics: func() scene.Semantic {
			return scene.Semantic{Role: scene.RoleList, Value: strconv.Itoa(c.list.Selected()), Content: c.list.contentVersion()}
		},
		Actions: []scene.ActionBinding{c.acceptAction(), c.dismissAction(), c.list.readAction(), c.list.selectAction()},
	}), bindingsConfig{
		keys: config.Keys, defaults: completionKeys, do: c.keyAction,
		live: func() bool { return c.Open() || c.Pending() },
	})
	if c.editor != nil && c.lookup != nil {
		c.follower = c.editor.followers.add(c.Element(), nil, c.follow)
	}
	return c
}

func (c *Completion) acceptance(value func(Candidate, Token)) func(Candidate, Token) {
	if value != nil || c.editor == nil {
		return value
	}
	return func(candidate Candidate, token Token) {
		c.editor.Replace(token.Line, token.Start, token.End, candidate.Text)
	}
}

func (c *Completion) acceptAction() scene.ActionBinding {
	return scene.NewAction(scene.ActionConfig[CollectionIndex, Candidate]{
		ID: scene.ActionActivate, Label: "Accept completion",
		Availability: func(address CollectionIndex) scene.Availability {
			if !c.Open() || c.accept == nil {
				return scene.Unavailable("completion is not accepting")
			}
			return c.list.rowAvailability(address)
		},
		Run: func(_ context.Context, address CollectionIndex) (scene.ActionResult[Candidate], error) {
			result, _ := c.acceptIndex(address.Index)
			return result, nil
		},
	}).Binding()
}

func (c *Completion) dismissAction() scene.ActionBinding {
	return scene.NewAction(scene.ActionConfig[struct{}, struct{}]{
		ID: scene.ActionDismiss, Label: "Dismiss completion",
		Run: func(context.Context, struct{}) (scene.ActionResult[struct{}], error) {
			return scene.ActionResult[struct{}]{State: scene.AppliedIf(c.close(true))}, nil
		},
	}).Binding()
}

// Element returns the list of candidates. It takes pointer events, while the keyboard
// stays with the editor.
func (c *Completion) Element() scene.Element { return c.list.element }

// Bindings uses [DefaultCompletionKeys] until a map is set. Pass it the editor's keys
// before the editor gets them. It uses none of them while nothing is offered, except to
// dismiss a lookup in progress.
func (c *Completion) Bindings() *Bindings { return c.list.keys }

// Pending reports whether candidates for the current token are being looked up.
func (c *Completion) Pending() bool {
	_, waiting := c.lookup.Pending()
	return waiting && c.stands()
}

// Offer shows copies of candidates for t and ends a lookup in progress. The first one is
// selected. Without candidates it closes the completion.
func (c *Completion) Offer(t Token, candidates []Candidate) {
	if len(candidates) == 0 {
		c.Dismiss()
		return
	}
	c.replace(c.about(t), candidates)
}

// Dismiss closes the completion and ends a lookup in progress. The same token may be
// offered again. It returns false if closing led to a new offer.
func (c *Completion) Dismiss() bool { return c.close(false) }

// close keeps the subject. If the user is finished with it, it is not offered again until
// it has changed or the cursor has left it.
func (c *Completion) close(finished bool) bool {
	if c.subject == nil {
		return c.replace(nil, nil)
	}
	closed := *c.subject
	closed.finished = finished
	return c.replace(&closed, nil)
}

func (c *Completion) forget() {
	if c.subject != nil {
		c.replace(nil, nil)
	}
}

func (c *Completion) about(token Token) *completionSubject {
	subject := &completionSubject{token: token.clone()}
	if c.editor != nil {
		subject.location = c.editor.location
	}
	return subject
}

// replace ends a lookup in progress. It returns false if the change led to a newer one.
func (c *Completion) replace(subject *completionSubject, candidates []Candidate) bool {
	requireMutable(c.Element())
	c.lookup.Stop()
	return c.list.publish(func() ([]int, int) {
		c.subject = subject
		c.list.adopt(ownCandidates(c.list.items, candidates))
		c.list.scroll.toTop()
		return nil, 0
	})
}

// Open reports whether candidates are on offer.
func (c *Completion) Open() bool { return c.list.Len() != 0 && c.stands() }

// stands reports whether the user is still at the subject. Showing, selecting and taking
// a candidate all depend on it.
func (c *Completion) stands() bool {
	switch {
	case c.subject == nil:
		return false
	case c.currentToken != nil:
		token, ok := c.CurrentToken()
		return ok && token == c.subject.token
	case c.editor != nil:
		return c.attended() && c.subject.location == c.editor.location
	default:
		return true
	}
}

// attended reports whether the user is typing at the editor. An editor that is not
// mounted, or no editor at all, counts as attended.
func (c *Completion) attended() bool {
	return c.editor == nil || !c.editor.element.HasBeenAttached() || c.editor.element.Focused()
}

// Token returns the token that candidates are offered for.
func (c *Completion) Token() (Token, bool) {
	if c.Open() {
		return c.subject.token, true
	}
	return Token{}, false
}

// Current returns a copy of the candidate under the cursor.
func (c *Completion) Current() (Candidate, bool) {
	if !c.Open() {
		return Candidate{}, false
	}
	candidate, ok := c.list.Current()
	return candidate.snapshot(), ok
}

// Do runs an action of the completion or of its list.
func (c *Completion) Do(action keymap.Action) bool {
	requireMutable(c.Element())
	if action == Dismiss && (c.Open() || c.Pending()) {
		c.close(true)
		return true
	}
	if !c.Open() {
		return false
	}
	return c.list.Do(action)
}

// acceptIndex returns no result if a newer offer has replaced the candidate, but the key
// still counts as used.
func (c *Completion) acceptIndex(index int) (scene.ActionResult[Candidate], bool) {
	candidate, ok := c.list.At(index)
	accept := c.accept
	if !ok || accept == nil || !c.Open() {
		return scene.ActionResult[Candidate]{}, false
	}
	if !c.Dismiss() || !c.stands() {
		return scene.ActionResult[Candidate]{}, true
	}
	if !c.accepting {
		c.accepting = true
		defer func() { c.accepting = false }()
	}
	accept(candidate.snapshot(), c.subject.token)
	// The user has just chosen this token, so it is not looked up. Accept may have made a new
	// offer, such as the entries of a directory.
	if !c.Open() {
		var chosen *completionSubject
		if token, ok := c.CurrentToken(); ok {
			chosen = c.about(token)
			chosen.finished = true
		}
		c.replace(chosen, nil)
	}
	return scene.ActionResult[Candidate]{State: scene.Applied, Value: candidate}, true
}

func (c *Completion) HeightForWidth(width int) int {
	if !c.Open() {
		return 0
	}
	return c.list.HeightForWidth(width)
}

// Width returns the width of the widest row.
func (c *Completion) Width() int {
	return readProjection(c.Element(), c.widest)
}

// widest needs a read-only projection around it, because it calls the caller's Width.
func (c *Completion) widest() int {
	if !c.Open() {
		return 0
	}
	widest := 0
	for _, candidate := range c.list.items {
		widest = max(widest, c.width(candidate))
	}
	return widest
}

func (c *Completion) measure(axis layout.Axis, width int) int {
	if axis == layout.Across {
		return c.widest()
	}
	return c.HeightForWidth(width)
}

func (c *Completion) Draw(frame scene.Frame) {
	if !c.Open() {
		return
	}
	width, height := frame.Size()
	c.list.Draw(frame.Sub(grid.Area(0, 0, width, min(height, c.MaxRows()))))
}

func (c *Completion) Look() Look { return c.list.Look() }

func (c *Completion) LookSource() LookSource { return c.list.LookSource() }

// SetLook replaces the look. Nil uses the zero [Look].
func (c *Completion) SetLook(source LookSource) { c.list.SetLook(source) }

// CurrentToken returns the token at the cursor, even if nothing is offered for it.
func (c *Completion) CurrentToken() (Token, bool) {
	if c.currentToken == nil || !c.attended() {
		return Token{}, false
	}
	var token Token
	var current bool
	c.Element().ReadOnly(func() { token, current = c.currentToken() })
	return token, current
}

// SetCurrentToken replaces the rule that finds the token. With an Editor it applies at
// once. A nil rule finds none.
func (c *Completion) SetCurrentToken(value func() (Token, bool)) {
	requireMutable(c.Element())
	c.currentToken = value
	if c.replace(nil, nil) && c.editor != nil {
		c.Refresh()
	}
}

func (c *Completion) MaxRows() int { return c.list.MaxRows() }

// SetMaxRows limits how many candidates are visible at once. Zero uses
// [DefaultCompletionRows], and a negative limit panics.
func (c *Completion) SetMaxRows(value int) { c.list.SetMaxRows(cmp.Or(value, DefaultCompletionRows)) }

func (c *Completion) Accept() func(Candidate, Token) { return c.accept }

// SetAccept replaces Accept. Nil has the same meaning as in [CompletionConfig].
func (c *Completion) SetAccept(value func(Candidate, Token)) {
	element := c.Element()
	requireMutable(element)
	c.list.keys.reset(func() {
		c.accept = c.acceptance(value)
		element.Invalidate()
	})
}

// follow does nothing while the completion is out of the scene. Mounting it calls follow
// again.
func (c *Completion) follow() {
	if c.follower != nil && !removed(c.Element()) && !c.stands() {
		c.ask(c.CurrentToken())
	}
}

// Refresh asks Source about the current token again, for example after a change of what it
// searches. It closes the completion if there is no token, and does nothing for a token
// that the user has dismissed or completed.
func (c *Completion) Refresh() {
	requireMutable(c.Element())
	if c.lookup != nil {
		c.ask(c.CurrentToken())
	}
}

func (c *Completion) ask(token Token, ok bool) {
	switch {
	case c.accepting:
		// The text is still changing to what the user chose.
	case !ok:
		c.forget()
	case c.subject != nil && c.subject.finished && c.subject.token == token:
		// The user has dismissed or completed it.
	case c.replace(c.about(token), nil):
		c.lookup.Ask(c.subject.token)
	}
}

// Submit handles the key that submits the input and reports whether the completion used
// it. If complete is true, the input is valid as it is and no candidate is taken. The key
// is also used up while a lookup is pending or the selected row is not visible yet.
func (c *Completion) Submit(complete bool) bool {
	if !c.Open() {
		return c.Pending()
	}
	if complete {
		return !c.Dismiss()
	}
	return c.keyAction(Accept)
}

// keyAction takes only a candidate that was visible under the cursor. While a lookup is
// pending it uses the key up, so that nothing else acts on it.
func (c *Completion) keyAction(action keymap.Action) bool {
	if action != Accept && action != Activate {
		return c.Do(action)
	}
	if c.Pending() {
		return true
	}
	if c.Element().HasBeenAttached() {
		if _, ok := c.list.PresentedCurrent(); !ok {
			return true
		}
	}
	return c.Do(Accept)
}
