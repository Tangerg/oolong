package scene

import (
	"cmp"
	"image"
	"time"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/internal/identity"
)

// Frame is a clipped area of a frame being prepared. What is staged in it becomes visible
// when the whole frame is committed.
type Frame struct {
	grid.View
	lease *paintLease
}

// Sub returns a clipped part of the same frame.
func (f Frame) Sub(area image.Rectangle) Frame {
	return Frame{View: f.View.Sub(area), lease: f.lease}
}

func (f Frame) Subs(areas []image.Rectangle) []Frame {
	children := make([]Frame, len(areas))
	for i, area := range areas {
		children[i] = f.Sub(area)
	}
	return children
}

// Snapshot is what the last frame derived for painting and input, such as geometry. It is
// not application state. T is a value or never changes what it refers to, because Value does
// not copy it deeply. A Snapshot must not be copied after first use.
type Snapshot[T any] struct {
	_        identity.NoCopy
	current  T
	revision uint64
	// staged is what the frame being prepared will publish, and nil between frames.
	staged *stagedValue[T]
	// identity is what frames know this snapshot by. They outlive the controls they
	// showed, so they must not refer to the snapshot itself.
	identity *byte
}

// stagedValue belongs to the frame that staged it, because another root can prepare one at
// the same time. Only its painter changes it, and afterwards the frames share it.
type stagedValue[T any] struct {
	tx    *transaction
	value T
}

// Value returns what the last committed frame published.
func (s *Snapshot[T]) Value() T { return s.current }

// Revision returns the layout revision that published Value.
func (s *Snapshot[T]) Revision() uint64 { return s.revision }

func (s *Snapshot[T]) publish(frame *layoutSnapshot) { frame.projections[s.identity] = s.staged }

// Presented returns what the last written frame published while element was attached with the
// content it has now. A resize, a detach and new content revoke it.
func (s *Snapshot[T]) Presented(element Element) (T, bool) {
	var zero T
	if !element.Alive() {
		return zero, false
	}
	n := element.node
	frame := n.root.writtenGeometry()
	if frame == nil || !n.root.currentGeometry(n, frame) {
		return zero, false
	}
	return s.in(frame)
}

func (s *Snapshot[T]) in(frame *layoutSnapshot) (T, bool) {
	published, ok := frame.projections[s.identity].(*stagedValue[T])
	if !ok {
		var zero T
		return zero, false
	}
	return published.value, true
}

// Stage sets the value for this frame. The returned handle can change it until the paint
// callback returns. Stage panics for a nil snapshot, outside of a frame, during a read-only
// projection, and if the value was staged already, in this frame or in an unsettled one of
// another root.
func (s *Snapshot[T]) Stage(frame Frame, value T) *Staged[T] {
	if s == nil {
		panic(ErrInvalid)
	}
	if err := frame.checkProjection(); err != nil {
		panic(err)
	}
	if s.staged != nil {
		panic("scene: snapshot has multiple candidate producers")
	}
	if s.identity == nil {
		s.identity = new(byte)
	}
	s.staged = &stagedValue[T]{tx: frame.lease.tx, value: value}
	frame.lease.tx.states = append(frame.lease.tx.states, s)
	return &Staged[T]{staged: s.staged, lease: frame.lease}
}

// Candidate returns what an earlier painter staged in this frame, such as geometry that a
// parent worked out for its children. It panics for a nil snapshot, outside the paint
// callback of frame, and if this frame staged nothing.
func (s *Snapshot[T]) Candidate(frame Frame) T {
	if s == nil {
		panic(ErrInvalid)
	}
	if err := frame.lease.check(false); err != nil {
		panic(err)
	}
	if s.staged == nil || s.staged.tx != frame.lease.tx {
		panic("scene: snapshot has no candidate in this frame")
	}
	return s.staged.value
}

// Staged can change a staged value until its paint callback returns.
type Staged[T any] struct {
	staged *stagedValue[T]
	lease  *paintLease
}

func (s *Staged[T]) valid(write bool) {
	if err := s.lease.check(write); err != nil {
		panic(err)
	}
}

// Value panics after the paint callback returned.
func (s *Staged[T]) Value() T { s.valid(false); return s.staged.value }

// Set panics after the paint callback returned and during a read-only projection.
func (s *Staged[T]) Set(value T) { s.valid(true); s.staged.value = value }

func (s *Snapshot[T]) commit(revision uint64) {
	s.current, s.revision, s.staged = s.staged.value, revision, nil
}

func (s *Snapshot[T]) abort() { s.staged = nil }

type stagedState interface {
	publish(frame *layoutSnapshot)
	commit(revision uint64)
	abort()
}
type transaction struct {
	root    *Root
	states  []stagedState
	painter *paintLease
}

// paintLease ends with the paint callback, so that a kept handle cannot change the frame
// later.
type paintLease struct{ tx *transaction }

func (p *paintLease) check(write bool) error {
	if p == nil {
		return ErrInvalid
	}
	if write && p.tx.root != nil && p.tx.root.observing != 0 {
		return ErrBusy
	}
	if p.tx.painter != p {
		return ErrInvalid
	}
	return nil
}

func (p *paintLease) writable() error { return p.check(true) }

func (f Frame) checkProjection() error { return f.lease.writable() }

func (t *transaction) commit(revision uint64) {
	for _, state := range t.states {
		state.commit(revision)
	}
	clear(t.states)
	t.states = nil
}

func (t *transaction) abort() {
	for _, state := range t.states {
		state.abort()
	}
	clear(t.states)
	t.states = nil
}

type geometry struct {
	hit     bool
	target  Target
	area    image.Rectangle
	clip    image.Rectangle
	content ContentVersion
}

// ContentVersion identifies the content a pointer hit belongs to. A change of either field
// revokes hits on earlier content.
type ContentVersion struct {
	ID       string
	Revision uint64
}

func (r *Root) contentVersion(n *node) ContentVersion {
	if n.config.Content == nil {
		return ContentVersion{}
	}
	return r.project(n.config.Content)
}

type layoutSnapshot struct {
	model    uint64
	revision uint64
	sequence uint64
	geometry []geometry
	byNode   map[NodeID]int
	// projections holds the staged values by the identity of their snapshots.
	projections map[*byte]any
	admittedAt  time.Time
	writeReady  time.Time
	hasOutput   bool
	epoch       *byte
}

// Attaching a node again can reuse its ID, so only the full target proves a hit.
func (s *layoutSnapshot) lookup(target Target) (geometry, bool) {
	if s != nil {
		if i, ok := s.byNode[target.node]; ok && s.geometry[i].target == target {
			return s.geometry[i], true
		}
	}
	return geometry{}, false
}

// Prepared is a complete frame waiting for the writer. A Prepared must not be copied after
// first use.
type Prepared struct {
	_        identity.NoCopy
	root     *Root
	tx       *transaction
	layout   *layoutSnapshot
	previous *inputGeometry
	readyAt  time.Time
}

// Commit publishes the frame under the sequence the writer gave it. Zero keeps the previous
// sequence. [Root.Wrote] may already have reported it as written.
//
// Commit panics if the frame was settled, if it belongs to another root, if the sequence
// goes backwards, and during a projection.
func (p *Prepared) Commit(sequence uint64) {
	if p.root == nil {
		panic("scene: candidate already settled")
	}
	p.requireSettlement()
	r := p.root
	p.layout.hasOutput = sequence != 0
	committed := r.committedSequence()
	sequence = cmp.Or(sequence, committed)
	if sequence < committed {
		panic("scene: writer sequence moved backwards")
	}
	p.layout.sequence = sequence
	p.tx.commit(p.layout.revision)
	r.layout = p.layout
	r.frames.admit(p.layout)
	p.layout.admittedAt = time.Now()
	if sequence > committed {
		p.layout.writeReady = p.readyAt
	}
	p.settle(p.previous.withFrame(p.layout, r.inputHistory))
	r.signal()
}

// Abort discards an unsettled frame. The model and the attachments stay as they are. It
// panics for a copy of the Prepared and during a projection.
func (p *Prepared) Abort() {
	if p.root == nil {
		return
	}
	p.requireSettlement()
	p.tx.abort()
	p.settle(p.previous)
}

// A settled handle must keep neither old projections nor the scene.
func (p *Prepared) settle(history *inputGeometry) {
	p.root.published.Store(history)
	p.root.pending = nil
	p.root, p.tx, p.layout, p.previous = nil, nil, nil, nil
}

// A projection borrows the frame, so it cannot settle it.
func (p *Prepared) requireSettlement() {
	if p.root.pending != p {
		panic("scene: candidate is not owned by this root")
	}
	if p.root.projecting() {
		panic(ErrBusy)
	}
}

// Prepare paints a frame without publishing it. A panic of a painter discards the frame and
// propagates.
func (r *Root) Prepare(view grid.View) (prepared *Prepared, err error) {
	if err := r.mutable(); err != nil {
		return nil, err
	}
	if len(r.frames.inFlight) >= r.maxPendingFrames {
		return nil, ErrBusy
	}
	candidate := &layoutSnapshot{
		model:    r.modelRevision,
		revision: r.layoutRevision() + 1,
		epoch:    r.geometryEpoch,
		geometry: make([]geometry, 0, len(r.nodes)),
		byNode:   make(map[NodeID]int, len(r.nodes)),
	}
	tx := &transaction{root: r}
	prepared = &Prepared{root: r, tx: tx, layout: candidate}
	succeeded := false
	defer func() {
		r.preparing = false
		tx.painter = nil
		tx.root = nil
		if !succeeded {
			tx.abort()
		}
	}()
	r.preparing = true
	if r.content.node != nil {
		r.paint(Item{Element: r.content}, view, tx, image.Point{}, candidate)
	}
	candidate.projections = make(map[*byte]any, len(tx.states))
	for _, state := range tx.states {
		state.publish(candidate)
	}
	r.pending = prepared
	// A fast writer can finish before Commit returns, so a report may already belong to
	// this frame.
	prepared.readyAt = time.Now()
	prepared.previous = r.published.Swap(&inputGeometry{pending: candidate})
	succeeded = true
	return prepared, nil
}

func (r *Root) paint(item Item, view grid.View, tx *transaction, origin image.Point, into *layoutSnapshot) {
	n := item.Element.node
	placed := geometry{
		target:  n.target(),
		area:    view.Bounds().Add(origin),
		clip:    view.Visible().Add(origin),
		hit:     r.enabled(n) && (n.config.Handle != nil || n.config.Preview != nil),
		content: r.contentVersion(n),
	}
	into.byNode[placed.target.node] = len(into.geometry)
	into.geometry = append(into.geometry, placed)
	paint := item.Paint
	if paint == nil {
		paint = n.config.Paint
	}
	if paint != nil {
		lease := &paintLease{tx: tx}
		tx.painter = lease
		paint(Frame{View: view.RestrictWrites(lease.writable), lease: lease})
		tx.painter = nil
	}
	if g := n.group; g != nil {
		width, height := view.Size()
		areas := r.project(func() []image.Rectangle {
			return g.rectangles(Space{Point: image.Pt(width, height), origin: origin, frame: into})
		})
		for i, item := range g.items {
			r.paint(item, view.Sub(areas[i]), tx, origin.Add(areas[i].Min), into)
		}
	}
}

// Wrote reports that the writer has finished with everything up to sequence. This does not
// prove that the terminal shows it. It panics during paint or observation.
func (r *Root) Wrote(sequence uint64) {
	if r.closed {
		return
	}
	if r.projecting() {
		panic(ErrBusy)
	}
	if r.frames.wrote(sequence) {
		r.signal()
	}
}

// committedSequence is the sequence no later commit may precede.
func (r *Root) committedSequence() uint64 {
	if r.layout == nil {
		return 0
	}
	return r.layout.sequence
}

// InvalidateGeometry refuses coordinates until a new frame is written, for example after a
// resize. It panics during a projection and while a prepared frame is unsettled.
func (r *Root) InvalidateGeometry() {
	if r.closed {
		return
	}
	if err := r.mutable(); err != nil {
		panic(err)
	}
	r.geometryEpoch = new(byte)
	r.published.Store(nil)
	if n := r.resolve(r.hover); n != nil {
		r.revokeHover(n)
	}
	previous := r.capture
	r.capture.phase = captureRevoked
	r.signal()
	if n := r.resolve(previous.target); n != nil && previous.phase != captureRevoked {
		previous.cancel(n)
	}
}

type inputGeometry struct {
	layouts []*layoutSnapshot
	// pending may be copied by a reader on another goroutine, which must not look inside
	// before the frame is settled.
	pending *layoutSnapshot
}

func (g *inputGeometry) withFrame(snapshot *layoutSnapshot, limit int) *inputGeometry {
	var previous []*layoutSnapshot
	if g != nil {
		start := max(0, len(g.layouts)-limit+1)
		previous = g.layouts[start:]
	}
	layouts := make([]*layoutSnapshot, len(previous)+1)
	copy(layouts, previous)
	layouts[len(previous)] = snapshot
	return &inputGeometry{layouts: layouts}
}

// current is the rule for everything that reads coordinates: snapshot is committed and was
// not invalidated.
func (r *Root) current(snapshot *layoutSnapshot) bool {
	return snapshot != nil && snapshot.epoch == r.geometryEpoch
}

// A resize invalidates the coordinates even if the frame is written later. It still counts
// as evidence of which modal layer was shown.
func (r *Root) writtenGeometry() *layoutSnapshot {
	if frame := r.frames.written; r.current(frame) {
		return frame
	}
	return nil
}

func (r *Root) layoutRevision() uint64 {
	if r.layout == nil {
		return 0
	}
	return r.layout.revision
}
