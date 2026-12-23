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

// Completion offers candidates for a token and lets a reader choose among them. The
// caller implements acceptance and decides where the list is drawn. Candidates are
// looked up with Source or handed over with [Completion.Offer]. Construct it with
// [NewCompletion]. A Completion must not be copied after first use.
type Completion struct {
	currentToken func() (Token, bool)
	width        func(Candidate) int
	accept       func(c Candidate, t Token)

	list    rows[Candidate]
	lookup  *Lookup[Token, []Candidate]
	binding *completionBinding
	// token is what the candidates are for or, once suppressed, what the user closed
	// them for.
	token      Token
	suppressed bool
}

// completionBinding is an editor whose token the completion follows, and where that
// token was when it was last asked about.
type completionBinding struct {
	editor    *Editor
	last      Token
	target    EditTarget
	active    bool
	accepting bool
}

func (b *completionBinding) observe(token Token, active bool) {
	b.last, b.active, b.target = token.clone(), active, b.editor.Target()
}

func (b *completionBinding) observed(token Token, active bool) bool {
	return active == b.active && token == b.last && b.target.Current(b.editor)
}

// DefaultCompletionRows is how many candidates are shown at once when nothing says
// otherwise: enough to choose from, few enough to leave the text visible behind it.
const DefaultCompletionRows = 8

type CompletionConfig struct {
	// Look is what the candidates are drawn with. Nil draws them with the zero [Look].
	Look LookSource
	// CurrentToken ties an offer to a live editing position. Cursor movement alone
	// can invalidate it without an edit-session notification. The query must be pure.
	CurrentToken func() (Token, bool)
	// Source looks up the candidates for a token on the terms of [LookupConfig].Source.
	// [Completion.Bind] and [Completion.Refresh] ask it.
	Source func(ctx context.Context, token Token, deliver func([]Candidate))
	// Row draws one candidate. Nil is [PaintCandidate].
	Row RowPainter[Candidate]
	// Width is how many columns Row needs for a candidate, which decides how wide the
	// list asks to be. Nil is [Candidate.Width]. It must be observationally pure.
	Width func(Candidate) int
	// MaxRows caps how tall the list gets, so a thousand files do not become a
	// thousand rows. Zero uses [DefaultCompletionRows].
	MaxRows int
	// Keys binds the completion's own two actions and the list movement inside it. Nil
	// uses [DefaultCompletionKeys].
	Keys *keymap.Map
	// Accept is called when the user takes a candidate, with the token it replaces.
	// The completion has closed itself by then, so this is free to change the text
	// the token came from. Without it there is nothing accepting could do, and the
	// keystroke is left for whatever else might want it rather than swallowed.
	Accept func(Candidate, Token)
	// ClickAccept lets a click accept the addressed row with the same validity
	// checks as keyboard and semantic activation. By default a click selects.
	ClickAccept bool
}

// NewCompletion panics for negative MaxRows; zero selects DefaultCompletionRows.
func NewCompletion(config CompletionConfig) *Completion {
	requireNonNegative("completion MaxRows", config.MaxRows)
	c := &Completion{currentToken: config.CurrentToken, width: Candidate.Width, accept: config.Accept}
	if measure := config.Width; measure != nil {
		c.width = func(candidate Candidate) int { return measure(candidate.snapshot()) }
	}
	if config.Source != nil {
		c.lookup = NewLookup(LookupConfig[Token, []Candidate]{Source: config.Source, Answered: c.Offer})
	}
	policy := rowsPolicy[Candidate]{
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
		Enabled: c.Open, Measure: c.measure, Paint: c.Draw,
		Handle: c.list.handleEvent, Content: c.list.contentVersion,
		Semantics: func() scene.Semantic {
			return scene.Semantic{Role: scene.RoleList, Value: strconv.Itoa(c.list.Selected())}
		}, Actions: []scene.ActionBinding{c.acceptAction(), c.dismissAction(), c.list.readAction(), c.list.selectAction()},
	}), bindingsConfig{
		keys: config.Keys, defaults: completionKeys, do: c.keyAction,
		live: func() bool { return c.Open() || c.Pending() },
	})
	return c
}

func (c *Completion) acceptAction() scene.ActionBinding {
	return scene.NewAction(scene.ActionConfig[CollectionIndex, Candidate]{ID: scene.ActionActivate, Label: "Accept completion", Availability: func(address CollectionIndex) scene.Availability {
		if !c.Open() || c.accept == nil {
			return scene.Unavailable("completion is not accepting")
		}
		return c.list.rowAvailability(address)
	}, Run: func(_ context.Context, address CollectionIndex) (scene.ActionResult[Candidate], error) {
		result, _ := c.acceptIndex(address.Index)
		return result, nil
	}}).Binding()
}

func (c *Completion) dismissAction() scene.ActionBinding {
	return scene.NewAction(scene.ActionConfig[struct{}, struct{}]{ID: scene.ActionDismiss, Label: "Dismiss completion", Run: func(context.Context, struct{}) (scene.ActionResult[struct{}], error) {
		return scene.ActionResult[struct{}]{State: scene.AppliedIf(c.suppress())}, nil
	}}).Binding()
}

// Element is the completion's one candidate-list identity. It receives pointer
// input while keyboard focus remains with the composing editor.
func (c *Completion) Element() scene.Element { return c.list.element }

// Bindings reads [DefaultCompletionKeys] until a map is set. The composition passes it
// the keys its editor receives, before the editor sees them. A completion with nothing
// to offer answers no key; one waiting for its candidates can only be dismissed.
func (c *Completion) Bindings() *Bindings { return c.list.keys }

// Pending reports whether candidates for the live token are still being looked up.
func (c *Completion) Pending() bool {
	token, waiting := c.lookup.Pending()
	return waiting && c.valid(token)
}

// Offer opens the completion on a token, or closes it when there is nothing to offer.
//
// A popup with nothing in it is a popup in the way, so an empty offer is a dismissal
// rather than an empty box. The selection returns to the first candidate: the query
// changed, so which candidate was under the cursor is about a question nobody asked.
// The completion copies the token and candidates, including match offsets; the caller
// may reuse or change its inputs after this returns. An offer ends a lookup in
// progress.
func (c *Completion) Offer(t Token, candidates []Candidate) {
	requireMutable(c.Element())
	if len(candidates) == 0 {
		c.Dismiss()
		return
	}
	c.lookup.Stop()
	c.replace(t.clone(), false, candidates)
}

// Dismiss closes the completion, ends a lookup in progress and forgets which token the
// user closed it for. It reports whether the completion is still closed: closing also
// cancels a key sequence that was waiting, which can lead to a newer offer.
func (c *Completion) Dismiss() bool {
	requireMutable(c.Element())
	c.lookup.Stop()
	return c.replace(Token{}, false, nil)
}

// suppress closes the completion for the user, who is not offered candidates for the
// same token again until it has changed or the cursor has left it.
func (c *Completion) suppress() bool {
	token := c.token
	if asked, waiting := c.lookup.Pending(); waiting {
		token = asked
	}
	c.lookup.Stop()
	return c.replace(token, true, nil)
}

// replace reports whether what it published still stands.
func (c *Completion) replace(token Token, suppressed bool, candidates []Candidate) bool {
	return c.list.publish(func() ([]int, int) {
		c.token, c.suppressed = token, suppressed
		c.list.items = ownCandidates(c.list.items, candidates)
		c.list.scroll.toTop()
		return nil, 0
	})
}

// Open reports whether anything is being offered, which is what tells the interface
// around it to make room and to offer it keys first.
func (c *Completion) Open() bool {
	return c.list.Len() != 0 && c.valid(c.token)
}

func (c *Completion) valid(offered Token) bool {
	if c.currentToken == nil {
		return true
	}
	return readProjection(c.Element(), func() bool {
		token, ok := c.currentToken()
		return ok && token == offered
	})
}

// Token is what is being completed, and whether anything is.
func (c *Completion) Token() (Token, bool) {
	if c.Open() {
		return c.token, true
	}
	return Token{}, false
}

// Current is a snapshot of the candidate under the cursor, and whether there is one.
func (c *Completion) Current() (Candidate, bool) {
	if !c.Open() {
		return Candidate{}, false
	}
	candidate, ok := c.list.Current()
	return candidate.snapshot(), ok
}

// Do runs the completion's actions and the list's.
//
// The list is driven by name rather than handed the event, because both read through
// the same map: an event offered twice would be resolved twice, and the second lookup
// would know nothing about the first.
func (c *Completion) Do(action keymap.Action) bool {
	requireMutable(c.Element())
	if action == Dismiss && (c.Open() || c.Pending()) {
		c.suppress()
		return true
	}
	if !c.Open() {
		return false
	}
	return c.list.Do(action)
}

// A superseding offer consumes the physical key but did not accept its old
// candidate. The semantic caller needs that outcome separately.
func (c *Completion) acceptIndex(index int) (scene.ActionResult[Candidate], bool) {
	candidate, ok := c.list.At(index)
	accept, token := c.accept, c.token
	if !ok || accept == nil {
		return scene.ActionResult[Candidate]{}, false
	}
	if !c.Dismiss() {
		return scene.ActionResult[Candidate]{}, true
	}
	if !c.valid(token) {
		return scene.ActionResult[Candidate]{}, true
	}
	binding := c.binding
	if binding != nil && !binding.accepting {
		binding.accepting = true
		defer func() { binding.accepting = false }()
	}
	accept(candidate.snapshot(), token)
	if binding != nil && c.binding == binding {
		// An edit made inside another editor notification can arrive after
		// Accept returns. Record the resulting position before it is delivered.
		binding.observe(c.CurrentToken())
	}
	return scene.ActionResult[Candidate]{State: scene.Applied, Value: candidate}, true
}

func (c *Completion) HeightForWidth(width int) int {
	if !c.Open() {
		return 0
	}
	return c.list.HeightForWidth(width)
}

// Width is how wide the widest row wants to be. The element reports the same
// width when measured across, so a panel or box around it adds its own frame
// instead of its caller adding the frame to this.
func (c *Completion) Width() int {
	return readProjection(c.Element(), c.widest)
}

// widest measures the rows; a caller's Width needs the read-only projection that
// measurement already holds.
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

// Look is what the candidates are drawn with at present.
func (c *Completion) Look() Look { return c.list.Look() }

// LookSource is where the candidates take their look from, or nil.
func (c *Completion) LookSource() LookSource { return c.list.LookSource() }

// SetLook replaces where the candidates take their look from. Nil draws them with the
// zero [Look]. It panics during scene presentation or observation.
func (c *Completion) SetLook(source LookSource) { c.list.SetLook(source) }

func (c *Completion) CurrentToken() (Token, bool) {
	if c.currentToken == nil {
		return Token{}, false
	}
	var token Token
	var current bool
	c.Element().ReadOnly(func() { token, current = c.currentToken() })
	return token, current
}

func (c *Completion) SetCurrentToken(value func() (Token, bool)) {
	requireMutable(c.Element())
	c.currentToken = value
	if c.Dismiss() && c.binding != nil {
		c.Refresh()
	}
}

func (c *Completion) MaxRows() int { return c.list.MaxRows() }

// SetMaxRows panics for a negative limit. Zero selects DefaultCompletionRows.
func (c *Completion) SetMaxRows(value int) { c.list.SetMaxRows(cmp.Or(value, DefaultCompletionRows)) }

func (c *Completion) Accept() func(Candidate, Token) { return c.accept }

func (c *Completion) SetAccept(value func(Candidate, Token)) {
	element := c.Element()
	requireMutable(element)
	c.list.keys.reset(func() {
		c.accept = value
		element.Invalidate()
	})
}

// Bind asks Source whenever a change of the editor's text, cursor, selection or focus
// changes CurrentToken, and closes the completion when that leaves no token. Accepting
// a candidate does not ask about the text it put in place of the token.
//
// The binding owns the popup until detached. The returned function stops following the
// editor and closes the completion. A first lookup that is interrupted does the same
// before the panic propagates.
// Bind panics for a nil editor, without a Source or CurrentToken, or for a second
// active binding.
func (c *Completion) Bind(editor *Editor) (detach func()) {
	requireMutable(c.Element())
	if editor == nil || c.lookup == nil || c.currentToken == nil || c.binding != nil {
		panic("base: invalid completion binding")
	}
	binding := &completionBinding{editor: editor}
	c.binding = binding
	stop := editor.updates.changes.add(func(struct{}) {
		if token, ok := c.CurrentToken(); !binding.observed(token, ok) {
			c.ask(token, ok)
		}
	})
	unbind := func() {
		if c.binding != binding {
			return
		}
		requireMutable(c.Element())
		stop()
		c.binding = nil
		c.Dismiss()
	}
	// Subscribe first so edits during the initial lookup are seen. Even a
	// nested lookup must be ended if the caller never receives unbind.
	defer func() {
		if detach == nil {
			unbind()
		}
	}()
	c.Refresh()
	return unbind
}

// Refresh asks Source about the current token, again if need be, after a change to what
// it searches or, without a binding, to the position CurrentToken reads. It closes the
// completion when there is no token, and leaves a token the user closed it for alone.
// Without a Source there is nothing to ask.
func (c *Completion) Refresh() {
	requireMutable(c.Element())
	if c.lookup != nil {
		c.ask(c.CurrentToken())
	}
}

func (c *Completion) ask(token Token, ok bool) {
	if b := c.binding; b != nil {
		if b.accepting {
			return
		}
		b.observe(token, ok)
	}
	switch {
	case !ok:
		c.Dismiss()
	case c.suppressed && c.token == token:
		// Offering it again would undo the user's own dismissal.
	case c.lookup.Ask(token.clone()):
		c.replace(Token{}, false, nil)
	}
}

// Submit resolves the host's submission key. A true result consumes it, including
// when a lookup is pending or the selected row has not reached the terminal.
// A complete input may pass through without accepting any suggestion.
func (c *Completion) Submit(complete bool) bool {
	if !c.Open() {
		return c.Pending()
	}
	if complete {
		return !c.Dismiss()
	}
	return c.keyAction(Accept)
}

// keyAction is Do for a key. It accepts only a candidate the reader could see under
// the cursor, and keeps an acceptance typed while the query is pending from reaching
// whatever else would answer it.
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
