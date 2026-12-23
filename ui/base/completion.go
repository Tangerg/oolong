package base

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/Tangerg/oolong/ui/core/grid"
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
// Construct it with [NewCompletion]. A Completion must not be copied after first use.
type Completion struct {
	currentToken func() (Token, bool)
	renderer     CompletionRenderer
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
	// Look is what the candidates are drawn with. Nil draws them with the zero [Look].
	Look LookSource
	// CurrentToken ties an offer to a live editing position. Cursor movement alone
	// can invalidate it without an edit-session notification. The query must be pure.
	CurrentToken func() (Token, bool)
	// Renderer owns the one-row layout and its intrinsic width. Nil uses
	// DefaultCompletionRenderer. Callbacks must be observationally pure.
	Renderer CompletionRenderer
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
	c := &Completion{currentToken: config.CurrentToken, renderer: config.Renderer, accept: config.Accept}
	policy := rowsPolicy[Candidate]{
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
		Text: Candidate.DisplayLabel, Look: config.Look, MaxRows: cmp.Or(config.MaxRows, DefaultCompletionRows),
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
	requireMutable(c.Element())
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
	requireMutable(c.Element())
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
	requireMutable(c.Element())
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
	requireMutable(c.Element())
	return c.replace(completionQuery{}, nil)
}

func (c *Completion) suppress() bool {
	return c.replace(completionQuery{token: c.query.token, suppressed: true}, nil)
}

func (c *Completion) replace(next completionQuery, candidates []Candidate) (current bool) {
	var published uint64
	if cancel := c.query.cancel; cancel != nil {
		defer func() {
			cancel()
			current = current && published == c.list.contentRevision
		}()
	}
	current = c.list.publish(func() ([]int, int) {
		c.query = next
		c.list.items = ownCandidates(c.list.items, candidates)
		c.list.scroll.toTop()
		return nil, 0
	})
	published = c.list.contentRevision
	return current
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

func (c *Completion) Draw(frame scene.Frame) {
	if !c.Open() {
		return
	}
	width, height := frame.Size()
	renderer := c.resolvedRenderer()
	c.list.DrawRows(frame.Sub(grid.Area(0, 0, width, min(height, c.MaxRows()))), func(view RowView, row Row[Candidate]) {
		renderer.DrawRow(view.View, row.Item, row.Selected, view.Look)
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

func (c *Completion) Renderer() CompletionRenderer { return c.renderer }

func (c *Completion) SetRenderer(value CompletionRenderer) {
	setting.Replace(c.Element(), &c.renderer, value)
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

// Bind follows document, cursor, selection and focus changes through CurrentToken.
// The lookup runs on the owner and may Resolve immediately or return a function
// cancelling its outstanding work. Acceptance does not reopen its own replacement.
// The binding owns the popup until detached. The returned function stops
// observing the editor and revokes the current request or offer. An interrupted
// initial lookup performs the same cleanup before the panic propagates.
// Bind panics for a nil editor, lookup or CurrentToken, or a second active binding.
func (c *Completion) Bind(editor *Editor, lookup func(CompletionRequest, Token) func()) (detach func()) {
	requireMutable(c.Element())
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
		requireMutable(c.Element())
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
	requireMutable(c.Element())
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
