package base

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/setting"
)

type Candidate struct {
	Text string
	// Label is the row as shown. Empty shows Text, which is the common case: what is
	// offered and what it inserts are usually the same thing.
	Label  string
	Detail string
	// LabelMatches and DetailMatches are byte offsets in DisplayLabel
	// and Detail respectively, independent of spacing and alignment.
	LabelMatches, DetailMatches []int
}

// WithPrefix decorates the displayed label without changing the inserted text.
// Highlight offsets follow the original fields, including multibyte labels.
func (c Candidate) WithPrefix(prefix string) Candidate {
	c.Label = prefix + c.DisplayLabel()
	cloneCandidateMatches(&c)
	for i := range c.LabelMatches {
		c.LabelMatches[i] += len(prefix)
	}
	return c
}

// DisplayLabel is the text the renderer highlights and displays.
func (c Candidate) DisplayLabel() string {
	if c.Label != "" {
		return c.Label
	}
	return c.Text
}

// Completion displays and navigates candidates for a token. The caller supplies
// the candidates, implements acceptance and chooses where the list is drawn.
// The zero value is closed and ready to use. A Completion must not be copied
// after first use.
type Completion struct {
	element scene.Element

	look         Look
	currentToken func() (Token, bool)
	renderer     CompletionRenderer
	maxRows      int
	accept       func(c Candidate, t Token)

	list    rows[Candidate]
	query   completionQuery
	binding *completionBinding
}

type completionQuery struct {
	token      Token
	pending    CompletionRequest
	cancel     func()
	suppressed bool
}

type completionBinding struct {
	editor    *Editor
	lookup    func(CompletionRequest, Token) func()
	last      Token
	target    EditTarget
	active    bool
	accepting bool
}

func (b *completionBinding) observe(token Token, active bool) {
	b.last, b.active, b.target = token.clone(), active, b.editor.Target()
}

// DefaultCompletionRows is how many candidates are shown at once when nothing says
// otherwise: enough to choose from, few enough to leave the text visible behind it.
const DefaultCompletionRows = 8

type CompletionConfig struct {
	Look Look
	// CurrentToken ties an offer to a live editing position. Cursor movement alone
	// can invalidate it without an edit-session notification. The query must be pure.
	CurrentToken func() (Token, bool)
	// Renderer owns the one-row layout and its intrinsic width. Nil uses
	// DefaultCompletionRenderer. Callbacks must be observationally pure.
	Renderer CompletionRenderer
	// MaxRows caps how tall the list gets, so a thousand files do not become a
	// thousand rows. Zero uses [DefaultCompletionRows].
	MaxRows int
	// Keys say which keystrokes produce which of the actions a completion answers to:
	// its own two, and the list movement inside it. Nil reads through
	// [DefaultCompletionKeys].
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
	c := &Completion{
		look: config.Look, currentToken: config.CurrentToken, renderer: config.Renderer,
		maxRows: config.MaxRows, accept: config.Accept,
	}
	if config.ClickAccept {
		c.list.activate = func(at int, _ Candidate) { c.acceptIndex(at) }
	}
	c.list.keys.current = config.Keys
	return c
}

// CompletionRequest identifies one query, even when another query uses
// exactly the same token. Its zero value cannot deliver candidates.
type CompletionRequest struct{ id *byte }

// Begin replaces any pending or open offer. Automatic queries stay dismissed
// for the same token after a user dismissal. Dismiss resets that decision
// when the host changes context. The host owns the lookup and its cancellation.
func (c *Completion) Begin(t Token) (CompletionRequest, bool) {
	return c.begin(t.clone(), nil)
}

func (c *Completion) begin(t Token, lookup func(CompletionRequest, Token) func()) (_ CompletionRequest, started bool) {
	requireMutable(c.element)
	if c.query.suppressed && c.query.token == t {
		return CompletionRequest{}, false
	}
	request := CompletionRequest{id: new(byte)}
	// The previous cancellation and the new lookup can both call user code.
	// If either aborts, no one receives this request to settle it.
	defer func() {
		if !started && c.query.pending == request {
			c.Dismiss()
		}
	}()
	if !c.replace(completionQuery{token: t, pending: request}, nil) {
		return CompletionRequest{}, false
	}
	if lookup != nil {
		cancel := lookup(request, t)
		if c.query.pending == request {
			c.query.cancel = cancel
		} else if cancel != nil {
			cancel()
		}
	}
	return request, true
}

// Pending reports whether the live token is waiting for a result.
func (c *Completion) Pending() bool {
	return c.query.pending.id != nil && c.valid(c.query.token)
}

// Resolve delivers one result on the UI owner. A superseded request, even
// for an identical token, cannot close or replace a newer offer.
func (c *Completion) Resolve(request CompletionRequest, candidates []Candidate) bool {
	requireMutable(c.element)
	if request.id == nil || c.query.pending != request {
		return false
	}
	if !c.valid(c.query.token) {
		c.Dismiss()
		return false
	}
	c.query.cancel = nil
	c.offer(c.query.token, candidates)
	return true
}

// Offer opens the completion on a token, or closes it when there is nothing to offer.
//
// A popup with nothing in it is a popup in the way, so an empty offer is a dismissal
// rather than an empty box. The selection returns to the first candidate: the query
// changed, so which candidate was under the cursor is about a question nobody asked.
// The completion copies the token and candidates, including match offsets; the caller
// may reuse or change its inputs after this returns.
func (c *Completion) Offer(t Token, candidates []Candidate) {
	requireMutable(c.element)
	c.offer(t.clone(), candidates)
}

func (c *Completion) offer(token Token, candidates []Candidate) {
	if len(candidates) == 0 {
		c.Dismiss()
		return
	}
	c.replace(completionQuery{token: token}, candidates)
}

// Dismiss closes the completion and reports whether this dismissal retained its
// ownership through resolver cancellation. A newer Offer or Dismiss revokes it.
func (c *Completion) Dismiss() bool {
	requireMutable(c.element)
	return c.replace(completionQuery{}, nil)
}

func (c *Completion) suppress() bool {
	return c.replace(completionQuery{token: c.query.token, suppressed: true}, nil)
}

func (c *Completion) replace(next completionQuery, candidates []Candidate) (current bool) {
	var revision uint64
	if cancel := c.query.cancel; cancel != nil {
		defer func() {
			cancel()
			current = current && revision == c.list.contentRevision
		}()
	}
	return c.list.keys.Reset(func() {
		c.query = next
		items := ownCandidates(c.list.items, candidates)
		c.list.installItems(items, 0)
		revision = c.list.contentRevision
		if len(items) != 0 {
			c.list.Scroll().ToTop()
		}
		c.list.notifyChange()
	})
}

// Open reports whether anything is being offered, which is what tells the interface
// around it to make room and to offer it keys first.
func (c *Completion) Open() bool {
	return c.list.Len() != 0 && c.valid(c.query.token)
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
		return c.query.token, true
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

func cloneCandidateMatches(c *Candidate) {
	c.LabelMatches = slices.Clone(c.LabelMatches)
	c.DetailMatches = slices.Clone(c.DetailMatches)
}

func (c Candidate) snapshot() Candidate {
	cloneCandidateMatches(&c)
	return c
}

func ownCandidates(dst, src []Candidate) []Candidate {
	items := own(dst, src)
	for i := range items {
		item := &items[i]
		item.Text = strings.Clone(item.Text)
		item.Label = strings.Clone(item.Label)
		item.Detail = strings.Clone(item.Detail)
		cloneCandidateMatches(item)
	}
	return items
}

// Handle routes navigation and acceptance to a visible list. Dismissal is
// also available while a query is pending.
func (c *Completion) Handle(ev input.Event) bool {
	requireMutable(c.element)
	if !c.Open() {
		return c.Pending() && c.list.handleKey(ev, completionKeys, c.keyboardAction)
	}
	if mouse, ok := ev.(input.Mouse); ok {
		return c.list.Handle(mouse)
	}
	return c.list.handleKey(ev, completionKeys, c.keyboardAction)
}

// Do runs the completion's actions and the list's.
//
// The list is driven by name rather than handed the event, because both read through
// the same map: an event offered twice would be resolved twice, and the second lookup
// would know nothing about the first.
func (c *Completion) Do(action keymap.Action) bool {
	requireMutable(c.element)
	if action == Dismiss && (c.Open() || c.Pending()) {
		c.suppress()
		return true
	}
	if !c.Open() {
		return false
	}
	if action == Accept {
		_, handled := c.acceptIndex(c.list.Selected())
		return handled
	}
	return c.list.Do(action)
}

// A superseding offer consumes the physical key but did not accept its old
// candidate. The semantic caller needs that outcome separately.
func (c *Completion) acceptIndex(index int) (scene.ActionResult[Candidate], bool) {
	candidate, ok := c.list.At(index)
	accept, token := c.accept, c.query.token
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

func (c *Completion) HeightForWidth(int) int {
	if !c.Open() {
		return 0
	}
	return min(c.list.Len(), c.rows())
}

// Width is how wide the widest row wants to be. The element reports the same
// width when measured across, so a panel or box around it adds its own frame
// instead of its caller adding the frame to this.
func (c *Completion) Width() int {
	var widest int
	c.Element().ReadOnly(func() { widest = c.widest() })
	return widest
}

// widest measures the rows; renderer callbacks need the read-only projection
// that measurement already holds.
func (c *Completion) widest() int {
	if !c.Open() {
		return 0
	}
	widest := 0
	renderer := c.resolvedRenderer()
	for _, candidate := range c.list.items {
		widest = max(widest, renderer.Width(c.forRenderer(candidate)))
	}
	return widest
}

func (c *Completion) measure(axis layout.Axis, width int) int {
	if axis == layout.Across {
		return c.widest()
	}
	return c.HeightForWidth(width)
}

// CompletionRenderer draws and measures one candidate row. The row is one cell tall;
// Width reports its intrinsic columns. The caller retains candidate ownership.
type CompletionRenderer interface {
	DrawRow(view grid.View, candidate Candidate, selected bool, look Look)
	Width(candidate Candidate) int
}

// DefaultCompletionRenderer shares the same field layout with filtered choices.
// Marker reserves a leading selection column. Indicator always precedes the label.
type DefaultCompletionRenderer struct {
	Marker    string
	Indicator text.Line
}

func (r DefaultCompletionRenderer) prefix() int {
	if r.Marker == "" {
		return r.Indicator.Width()
	}
	return layout.Sum(text.Width(r.Marker), 1, r.Indicator.Width())
}

// Width includes the label, the detail and their gap.
func (r DefaultCompletionRenderer) Width(candidate Candidate) int {
	width := layout.Sum(r.prefix(), text.Width(candidate.DisplayLabel()))
	if candidate.Detail != "" {
		width = layout.Sum(width, detailGap, text.Width(candidate.Detail))
	}
	return width
}

func (c *Completion) forRenderer(candidate Candidate) Candidate {
	if c.renderer != nil {
		return candidate.snapshot()
	}
	return candidate
}

func (c *Completion) resolvedRenderer() CompletionRenderer {
	if c.renderer != nil {
		return c.renderer
	}
	return DefaultCompletionRenderer{}
}

const detailGap = 2

func (c *Completion) Draw(v scene.Frame) {
	if !c.Open() {
		return
	}
	width, height := v.Size()
	renderer := c.resolvedRenderer()
	c.list.DrawRows(v.Sub(grid.Area(0, 0, width, min(height, c.rows()))), func(view grid.View, _ int, candidate Candidate, selected bool) {
		renderer.DrawRow(view, c.forRenderer(candidate), selected, c.look)
	})
}

func (r DefaultCompletionRenderer) DrawRow(v grid.View, candidate Candidate, selected bool, look Look) {
	width, _ := v.Size()
	style := look.Text
	if selected {
		style = style.Merge(look.Selection)
		v.Fill(v.Bounds(), style)
		if r.Marker != "" {
			v.Text(0, 0, r.Marker, style.Merge(look.Accent))
		}
	}
	at := r.prefix()
	r.Indicator.Draw(v, at-r.Indicator.Width(), 0)
	if at >= width {
		return
	}
	shown := candidate.DisplayLabel()
	accent := style.Merge(look.Accent)
	label := text.Highlight(shown, candidate.LabelMatches, style, accent).Truncate(width-at, look.Ellipsis)
	at += label.Draw(v, at, 0)
	room := layout.Remaining(width, at, detailGap)
	if room == 0 || candidate.Detail == "" {
		return
	}
	detail := text.Highlight(candidate.Detail, candidate.DetailMatches, style.Merge(look.Subtle), accent).Truncate(room, look.Ellipsis)
	detail.Draw(v, width-detail.Width(), 0)
}

func (c *Completion) rows() int {
	if c.maxRows > 0 {
		return c.maxRows
	}
	return DefaultCompletionRows
}

func (c *Completion) Look() Look { return c.look }

func (c *Completion) SetLook(value Look) {
	setting.Assign(c.element, &c.look, value)
}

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
	element := c.element
	requireMutable(element)
	c.currentToken = value
	if c.Dismiss() && c.binding != nil {
		c.Refresh()
	}
}

func (c *Completion) Renderer() CompletionRenderer { return c.renderer }

func (c *Completion) SetRenderer(value CompletionRenderer) {
	setting.Replace(c.element, &c.renderer, value)
}

func (c *Completion) MaxRows() int { return c.maxRows }

// SetMaxRows panics for a negative limit. Zero selects DefaultCompletionRows.
func (c *Completion) SetMaxRows(value int) {
	requireNonNegative("completion MaxRows", value)
	setting.Assign(c.element, &c.maxRows, value)
}

func (c *Completion) Accept() func(Candidate, Token) { return c.accept }

func (c *Completion) SetAccept(value func(Candidate, Token)) {
	element := c.element
	requireMutable(element)
	c.list.keys.Reset(func() {
		c.accept = value
		element.Invalidate()
	})
}

func (c *Completion) Keys() *keymap.Map { return c.list.Keys() }

// KeysFor is what the effective key map binds to action, defaults included.
func (c *Completion) KeysFor(action keymap.Action) []input.Keys {
	return c.list.keys.bound(completionKeys, action)
}

func (c *Completion) SetKeys(keys *keymap.Map) {
	c.list.SetKeys(keys)
}

// Element is the completion's one candidate-list identity. It receives pointer
// input while keyboard focus remains with the composing editor.
func (c *Completion) Element() scene.Element {
	if c.element.IsZero() {
		accept := scene.NewAction(scene.ActionConfig[CollectionIndex, Candidate]{ID: scene.ActionActivate, Label: "Accept completion", Availability: func(address CollectionIndex) scene.Availability {
			if !c.Open() || c.accept == nil {
				return scene.Unavailable("completion is not accepting")
			}
			return c.list.indexAvailability(address)
		}, Run: func(_ context.Context, address CollectionIndex) (scene.ActionResult[Candidate], error) {
			result, _ := c.acceptIndex(address.Index)
			return result, nil
		}})
		dismiss := scene.NewAction(scene.ActionConfig[struct{}, struct{}]{ID: scene.ActionDismiss, Label: "Dismiss completion", Run: func(context.Context, struct{}) (scene.ActionResult[struct{}], error) {
			state := scene.AppliedIf(c.suppress())
			return scene.ActionResult[struct{}]{State: state}, nil
		}})
		c.element = scene.NewElement(scene.ElementConfig{
			Enabled: c.Open, Measure: c.measure, Paint: c.Draw, Handle: func(event scene.Event) scene.EventResult {
				return partEvent(event, c.Handle, &c.list.geometry, &c.list.pointer.geometry)
			}, Content: c.list.contentVersion,
			Semantics: func() scene.Semantic {
				return scene.Semantic{Role: scene.RoleList, Value: strconv.Itoa(c.list.Selected())}
			}, Actions: append([]scene.ActionBinding{accept.Binding(), dismiss.Binding()}, collectionActions(&c.list, Candidate.snapshot)...),
		})
		c.list.adopt(c.element)
	}
	return c.element
}

// Bind follows document, cursor, selection and focus changes through CurrentToken.
// The lookup runs on the owner and may Resolve immediately or return a function
// cancelling its outstanding work. Acceptance does not reopen its own replacement.
// The binding owns the popup until detached. The returned function stops
// observing the editor and revokes the current request or offer. An interrupted
// initial lookup performs the same cleanup before the panic propagates.
// Bind panics for a nil editor, lookup or CurrentToken, or a second active binding.
func (c *Completion) Bind(editor *Editor, lookup func(CompletionRequest, Token) func()) (detach func()) {
	requireMutable(c.element)
	if editor == nil || lookup == nil || c.currentToken == nil || c.binding != nil {
		panic("base: invalid completion binding")
	}
	binding := &completionBinding{editor: editor, lookup: lookup}
	c.binding = binding
	stop := editor.updates.changes.add(func(struct{}) { c.refresh(false) })
	unbind := func() {
		if c.binding != binding {
			return
		}
		requireMutable(c.element)
		stop()
		c.binding = nil
		c.Dismiss()
	}
	// Subscribe first so edits during the initial lookup are seen. Even a
	// nested request must be revoked if the caller never receives unbind.
	defer func() {
		if detach == nil {
			unbind()
		}
	}()
	c.Refresh()
	return unbind
}

func (c *Completion) refresh(force bool) {
	b := c.binding
	if b == nil || b.accepting {
		return
	}
	token, ok := c.CurrentToken()
	if !force && ok == b.active && token == b.last && b.target.Current(b.editor) {
		return
	}
	b.observe(token, ok)
	if !ok {
		c.Dismiss()
		return
	}
	c.begin(b.last, b.lookup)
}

// Refresh repeats a bound lookup after a change to the candidate source.
// An explicitly dismissed token stays dismissed.
func (c *Completion) Refresh() {
	requireMutable(c.element)
	c.refresh(true)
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
	return c.keyboardAction(Accept)
}

func (c *Completion) keyboardAction(action keymap.Action) bool {
	if action != Accept && action != Activate {
		return c.Do(action)
	}
	if c.Pending() {
		return true
	}
	if c.element.HasBeenAttached() {
		if _, ok := c.list.PresentedCurrent(); !ok {
			return true
		}
	}
	return c.Do(Accept)
}
