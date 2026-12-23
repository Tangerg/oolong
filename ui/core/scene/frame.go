package scene

import (
	"cmp"
	"image"
	"time"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/internal/identity"
)

// Frame borrows the candidate drawing space. Derived presentation state staged
// here becomes observable only after the entire frame is admitted and committed.
type Frame struct {
	grid.View
	lease *paintLease
}

// Sub creates a clipped child frame sharing the same atomic preparation transaction.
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

// Snapshot is derived geometry, never mutable application state. T must be a
// value or own immutable backing storage: Value does not deep-copy arbitrary T.
// A Snapshot must not be copied after first use.
type Snapshot[T any] struct {
	_        identity.NoCopy
	current  T
	revision uint64
	// staged is what the frame being prepared will publish, and nil between frames.
	staged *stagedValue[T]
	// identity is what frames know this snapshot by. A frame outlives the controls it
	// showed, so it must not refer to the one this snapshot is part of.
	identity *byte
}

// stagedValue belongs to the transaction of the frame that staged it. Another root can
// be preparing a frame at the same time and may not read it. Its painter alone can
// refine it, so from then on the frames that published it share it.
type stagedValue[T any] struct {
	tx    *transaction
	value T
}

// Value returns the last admitted immutable projection; it does not prepare or publish anything.
func (s *Snapshot[T]) Value() T { return s.current }

// Revision returns the layout revision that last published this projection.
func (s *Snapshot[T]) Revision() uint64 { return s.revision }

// publish enters the staged value in the record of its frame.
func (s *Snapshot[T]) publish(frame *layoutSnapshot) { frame.projections[s.identity] = s.staged }

// Presented reads a projection from the last written frame for this attachment
// and content. A resize, detach or content replacement revokes that evidence.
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

// in reads what a frame published for this snapshot, and whether it published anything.
func (s *Snapshot[T]) in(frame *layoutSnapshot) (T, bool) {
	published, ok := frame.projections[s.identity].(*stagedValue[T])
	if !ok {
		var zero T
		return zero, false
	}
	return published.value, true
}

// Stage reserves the sole producer of this snapshot in a candidate frame.
// The returned handle can refine that producer's value until its paint callback returns.
// It panics for a nil snapshot, outside an active Prepare, during read-only
// projection, or when a second producer stages the same snapshot, in this frame or
// in one another root has not settled.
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

// Candidate reads what an earlier painter staged in this frame, such as geometry a
// parent worked out for the children it is about to have painted. It panics for a nil
// snapshot, outside the paint callback frame belongs to, or when this frame has staged
// nothing, whatever another root is preparing.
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

// Staged is a temporary capability for refining one projection during its producing paint callback.
type Staged[T any] struct {
	staged *stagedValue[T]
	lease  *paintLease
}

func (s *Staged[T]) valid(write bool) {
	if err := s.lease.check(write); err != nil {
		panic(err)
	}
}

// Value reads the candidate. It panics after its painter returns.
func (s *Staged[T]) Value() T { s.valid(false); return s.staged.value }

// Set refines the candidate. It panics outside the issuing paint callback or
// while that callback has entered a read-only projection.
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

// Cells and staged geometry carry the same borrow; neither can be changed by a
// later painter or by a nested measurement using a saved handle.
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

// ContentVersion identifies the model content addressed by a pointer hit.
// A change to either field revokes hits on earlier content.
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
	// projections has the staged value of every snapshot in the frame by its identity.
	projections map[*byte]any
	admittedAt  time.Time
	writeReady  time.Time
	hasOutput   bool
	epoch       *byte
}

// The index addresses paint order in this frame. Remounting can reuse a node ID,
// so only the full attachment stored at that position can authorize a hit.
func (s *layoutSnapshot) lookup(target Target) (geometry, bool) {
	if s != nil {
		if i, ok := s.byNode[target.node]; ok && s.geometry[i].target == target {
			return s.geometry[i], true
		}
	}
	return geometry{}, false
}

// Prepared owns one complete candidate. Commit publishes only prepared values;
// it performs no user callbacks and cannot reject already-admitted output.
// A Prepared must not be copied after first use.
type Prepared struct {
	_        identity.NoCopy
	root     *Root
	tx       *transaction
	layout   *layoutSnapshot
	previous *inputGeometry
	readyAt  time.Time
}

// Commit atomically publishes the candidate after writer admission. Zero inherits
// the previous writer sequence without creating transport completion. Physical
// input still needs the writer's evidence; Wrote updates owner-side progress.
// Completion already reported through Wrote also applies to this admission.
// It panics if the candidate has already settled, is foreign, regresses the writer sequence, or settlement interrupts a pure phase.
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

// Abort discards an unsettled candidate without undoing model or attachment changes.
// It panics if called on a copy of a live candidate or during a pure projection.
func (p *Prepared) Abort() {
	if p.root == nil {
		return
	}
	p.requireSettlement()
	p.tx.abort()
	p.settle(p.previous)
}

// A settled handle owns no frame. Retaining it must not pin obsolete projections
// or the live scene, and losing the owner is itself the terminal state.
func (p *Prepared) settle(history *inputGeometry) {
	p.root.published.Store(history)
	p.root.pending = nil
	p.root, p.tx, p.layout, p.previous = nil, nil, nil, nil
}

// A projection borrows candidate storage; settlement cannot revoke or publish
// that storage from inside the read that currently owns the borrow.
func (p *Prepared) requireSettlement() {
	if p.root.pending != p {
		panic("scene: candidate is not owned by this root")
	}
	if p.root.projecting() {
		panic(ErrBusy)
	}
}

// Prepare paints a complete candidate without publishing geometry. A panic aborts every staged projection before propagating.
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
	// A fast writer can complete before Commit returns. A physical report
	// can retain this candidate's identity, never the previous hit map.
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

// Wrote advances transport completion. It is distinct from logical layout and
// does not claim that a physical terminal has displayed the bytes. It panics during
// paint or observation; report writer progress between these pure phases.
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

// committedSequence is the writer sequence of the newest committed frame, which
// a later commit may not precede.
func (r *Root) committedSequence() uint64 {
	if r.layout == nil {
		return 0
	}
	return r.layout.sequence
}

// InvalidateGeometry refuses coordinate input until a complete replacement frame
// is written, for example after a terminal resize or uncertain external output.
// It panics during a pure phase or while a prepared candidate awaits settlement.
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
	// Readers outside the owner may copy this pointer but must not inspect
	// the candidate. Only the owner can resolve it after settlement.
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

// current reports whether snapshot is admitted geometry that no invalidation has
// revoked. It is the one rule every coordinate reader applies.
func (r *Root) current(snapshot *layoutSnapshot) bool {
	return snapshot != nil && snapshot.epoch == r.geometryEpoch
}

// A resize invalidates coordinates even when the corresponding write receipt
// arrives later. The same receipt still establishes which modal was shown.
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
