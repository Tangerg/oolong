package scene

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// Progress counts the changes of the model, the layout and what was written.
type Progress struct {
	ModelRevision       uint64
	LayoutRevision      uint64
	LayoutModelRevision uint64
	WrittenFrame        uint64
	WrittenSequence     uint64
}

// Cursor continues a traversal. The zero value starts one. Pass Observation.Next unchanged;
// the budgets may differ from page to page.
type Cursor struct{ next *continuation }

// The model revision fixes the order of the children. The path leads to the first node left
// out and records its semantic ancestors.
type continuation struct {
	origin   Target
	revision uint64
	depth    int
	path     []observationStep
	modal    Target
	root     Target
	key      string
}

type observationStep struct {
	child  int
	parent Target
}

// Query limits an observation. Zero means the default, and every limit has a maximum. Nodes
// are complete except for clipped text. If not even the first node fits, Observe fails with
// [ErrObservationBudget].
type Query struct {
	Root      Target
	RootKey   string
	Depth     int
	Limit     int
	TextLimit int
	// ByteLimit covers every string of the nodes and their actions.
	ByteLimit int
	// DetailLimit covers actions and relations together.
	DetailLimit int
	Cursor      Cursor
}

const (
	DefaultQueryLimit  = 256
	MaxQueryLimit      = 4096
	DefaultTextLimit   = 4096
	MaxTextLimit       = 1 << 20
	DefaultByteLimit   = 1 << 20
	MaxByteLimit       = 8 << 20
	DefaultDetailLimit = 4096
	MaxDetailLimit     = 1 << 16
)

var (
	ErrIncompleteObservation = errors.New("scene: incomplete observation")
	ErrNotFound              = errors.New("scene: no matching target")
	ErrAmbiguous             = errors.New("scene: more than one matching target")
	ErrObservationChanged    = errors.New("scene: observation changed between pages")
	ErrObservationBudget     = errors.New("scene: semantic node exceeds observation budget")
)

func (q Query) normalized() (Query, error) {
	if q.Depth < 0 || q.Limit < 0 || q.TextLimit < 0 || q.ByteLimit < 0 || q.DetailLimit < 0 {
		return Query{}, ErrInvalid
	}
	q.Limit = queryLimit(q.Limit, DefaultQueryLimit, MaxQueryLimit)
	q.TextLimit = queryLimit(q.TextLimit, DefaultTextLimit, MaxTextLimit)
	q.ByteLimit = queryLimit(q.ByteLimit, DefaultByteLimit, MaxByteLimit)
	q.DetailLimit = queryLimit(q.DetailLimit, DefaultDetailLimit, MaxDetailLimit)
	return q, nil
}

func queryLimit(value, fallback, maximum int) int {
	if value == 0 {
		return fallback
	}
	return min(value, maximum)
}

// Observation is a copy of part of the scene. Truncated means that nodes are missing before,
// after or below this page. Only Next leads to another page.
type Observation struct {
	Progress  Progress
	Nodes     []SemanticNode
	Truncated bool
	Next      Cursor
}

// Match selects nodes. Empty fields match everything, and an unknown role is an error.
type Match struct {
	Key  string
	Role Role
	Name string
}

type matchEvidence uint8

const (
	noMatch matchEvidence = iota
	exactMatch
	possibleMatch
)

func (m Match) evaluate(node SemanticNode) matchEvidence {
	if m.Key != "" && node.Key != m.Key || m.Role != RoleNone && node.Role != m.Role {
		return noMatch
	}
	if m.Name == "" {
		return exactMatch
	}
	if node.TruncatedText&NameTruncated != 0 {
		// A clipped name is longer than the part that is shown.
		if len(m.Name) > len(node.Name) && strings.HasPrefix(m.Name, node.Name) {
			return possibleMatch
		}
		return noMatch
	}
	if m.Name == node.Name {
		return exactMatch
	}
	return noMatch
}

// FindUnique fails if no node matches, if several do and if the observation is truncated.
func (o Observation) FindUnique(match Match) (Target, error) {
	if err := match.Role.validate(); err != nil {
		return Target{}, err
	}
	var found Target
	incomplete := o.Truncated
	for _, node := range o.Nodes {
		switch match.evaluate(node) {
		case noMatch:
		case possibleMatch:
			incomplete = true
		case exactMatch:
			if !found.IsZero() {
				return Target{}, ErrAmbiguous
			}
			found = node.Target
		}
	}
	if incomplete {
		return Target{}, ErrIncompleteObservation
	}
	if found.IsZero() {
		return Target{}, ErrNotFound
	}
	return found, nil
}

func (r *Root) Progress() Progress {
	p := Progress{ModelRevision: r.modelRevision, WrittenSequence: r.frames.writtenSequence()}
	if r.layout != nil {
		p.LayoutRevision, p.LayoutModelRevision = r.layout.revision, r.layout.model
	}
	if written := r.writtenGeometry(); written != nil {
		p.WrittenFrame = written.revision
	}
	return p
}

// Observe copies part of the scene without changing it. An element has a node if it has
// semantics, a key or actions, or is described by its relation. The children of any other
// element belong to the nearest ancestor that has one.
//
// A cursor is valid for the model revision that produced it. While a prepared frame is
// unsettled, Observe fails with [ErrBusy].
func (r *Root) Observe(query Query) (Observation, error) {
	if err := r.mutable(); err != nil {
		return Observation{}, err
	}
	query, err := query.normalized()
	if err != nil {
		return Observation{}, err
	}
	r.observing++
	defer func() { r.observing-- }()
	origin, err := r.traversal(query)
	if err != nil {
		return Observation{}, err
	}
	builder := observationBuilder{
		root: r, query: query, result: Observation{Progress: r.Progress(), Nodes: make([]SemanticNode, 0, min(query.Limit, len(r.nodes)))},
		budget: observationBudget{bytes: query.ByteLimit, details: query.DetailLimit},
	}
	if cursor := query.Cursor.next; cursor == nil {
		builder.modal = r.modal()
	} else {
		builder.resume = cursor.path
		builder.modal = r.resolve(cursor.modal)
		builder.result.Truncated = true
	}
	builder.visit(origin.relation(), Target{}, 0)
	if builder.err != nil {
		return Observation{}, builder.err
	}
	if builder.path != nil {
		next := &continuation{
			origin: origin.target(), revision: r.modelRevision, depth: query.Depth,
			root: query.Root, key: strings.Clone(query.RootKey), path: builder.path,
		}
		if builder.modal != nil {
			next.modal = builder.modal.target()
		}
		builder.result.Next = Cursor{next: next}
		builder.result.Truncated = true
	}
	return builder.result, nil
}

func (r *Root) traversal(q Query) (*node, error) {
	c := q.Cursor.next
	if c == nil {
		return r.queryRoot(q)
	}
	if c.origin.root != r || c.revision != r.modelRevision || c.depth != q.Depth {
		return nil, ErrObservationChanged
	}
	expected := r.resolve(c.origin)
	if q.Root == c.root && q.RootKey == c.key {
		return expected, nil
	}
	origin, err := r.queryRoot(q)
	if err == nil && origin != expected {
		return nil, ErrObservationChanged
	}
	return origin, err
}

func (r *Root) queryRoot(query Query) (*node, error) {
	origin := r.content.node
	if !query.Root.IsZero() {
		origin = r.resolve(query.Root)
		if origin == nil {
			return nil, ErrStale
		}
	}
	if query.RootKey == "" {
		return origin, nil
	}
	var found *node
	ambiguous := false
	r.walk(origin, func(n *node) bool {
		if n.config.Key != query.RootKey {
			return true
		}
		if found != nil {
			ambiguous = true
			return false
		}
		found = n
		return true
	})
	if ambiguous {
		return nil, ErrAmbiguous
	}
	if found == nil {
		return nil, ErrNotFound
	}
	return found, nil
}

type observationBuilder struct {
	root   *Root
	modal  *node
	query  Query
	result Observation
	resume []observationStep
	path   []observationStep
	budget observationBudget
	err    error
}

func (b *observationBuilder) visit(item Item, parent Target, depth int) bool {
	n := item.Element.node
	if n == nil {
		return true
	}
	if b.query.Depth > 0 && depth > b.query.Depth {
		b.result.Truncated = true
		return true
	}
	first := 0
	if depth < len(b.resume) {
		step := b.resume[depth]
		first, parent = step.child, step.parent
	} else {
		b.resume = nil
		var more bool
		parent, more = b.project(item, parent)
		if !more {
			if b.err == nil {
				b.path = make([]observationStep, depth)
			}
			return false
		}
	}
	if n.group == nil {
		return true
	}
	for child := first; child < len(n.group.items); child++ {
		if !b.visit(n.group.items[child], parent, depth+1) {
			if b.path != nil {
				b.path[depth] = observationStep{child: child, parent: parent}
			}
			return false
		}
	}
	return true
}

func (b *observationBuilder) project(item Item, parent Target) (Target, bool) {
	n := item.Element.node
	if n.config.Semantics == nil && n.config.Key == "" && len(n.config.Actions) == 0 && item.Describe == nil {
		return parent, true
	}
	if len(b.result.Nodes) == b.query.Limit {
		return parent, false
	}
	semantic, err := item.semantic()
	if err != nil {
		b.err = err
		return parent, false
	}
	remaining := b.budget
	entry := b.semanticNode(n, parent, semantic, &remaining)
	if remaining.err != nil {
		if len(b.result.Nodes) == 0 {
			b.err = remaining.err
		}
		return parent, false
	}
	b.budget = remaining
	b.result.Nodes = append(b.result.Nodes, entry)
	return n.target(), true
}

func (i Item) semantic() (Semantic, error) {
	var semantic Semantic
	if declare := i.Element.node.config.Semantics; declare != nil {
		semantic = declare()
	}
	if i.Describe != nil {
		semantic = i.Describe(semantic)
	}
	return semantic, semantic.validate()
}

func (b *observationBuilder) semanticNode(n *node, parent Target, semantic Semantic, budget *observationBudget) SemanticNode {
	r := b.root
	var truncated TextTruncation
	clip := func(value string, field TextTruncation) string {
		if len(value) > b.query.TextLimit {
			truncated |= field
		}
		return budget.text(textPrefix(value, b.query.TextLimit))
	}
	semantic.Name = clip(semantic.Name, NameTruncated)
	semantic.Description = clip(semantic.Description, DescriptionTruncated)
	if semantic.Sensitive {
		semantic.Value = ""
	} else {
		semantic.Value = clip(semantic.Value, ValueTruncated)
	}
	content := r.contentVersion(n)
	content.ID = budget.text(content.ID)
	semantic.Relations = b.relations(semantic.Relations, budget)
	access := r.eligibilityIn(n, b.modal)
	allowed := access == eligible
	if r.focus == n.target() {
		semantic.State |= StateFocused
	}
	if !allowed {
		semantic.State |= StateDisabled
	}
	entry := SemanticNode{
		Target: budget.target(n.target()), Parent: budget.target(parent), Key: budget.text(n.config.Key),
		Content: content, Semantic: semantic, TruncatedText: truncated,
	}
	if r.current(just(r.layout)) {
		if placement, ok := r.layout.lookup(n.target()); ok {
			entry.Bounds, entry.HasBounds = placement.clip, true
		}
	}
	for _, action := range n.config.Actions {
		if !budget.detail() {
			break
		}
		entry.Actions = append(entry.Actions, b.actionDescription(action, access, budget))
	}
	return entry
}

func (b *observationBuilder) relations(relations []Relation, budget *observationBudget) []Relation {
	var live []Relation
	for _, relation := range relations {
		if !b.root.Valid(relation.Target) {
			continue
		}
		if !budget.detail() {
			break
		}
		relation.Target = budget.target(relation.Target)
		live = append(live, relation)
	}
	return live
}

func (b *observationBuilder) actionDescription(action ActionBinding, access eligibility, budget *observationBudget) ActionDescription {
	var available Availability
	needs := action.discover == nil
	if access != eligible {
		available = Unavailable(access.reason())
	} else if !needs {
		available = action.discover()
	}
	var truncated TextTruncation
	if len(action.label) > b.query.TextLimit {
		truncated |= LabelTruncated
	}
	if len(available.Reason()) > b.query.TextLimit {
		truncated |= ReasonTruncated
	}
	return ActionDescription{
		ID:            ActionID(budget.text(string(action.id))),
		Label:         budget.text(textPrefix(action.label, b.query.TextLimit)),
		ParameterType: budget.text(action.parameter.String()), ResultType: budget.text(action.result.String()),
		Disabled: available.Disabled(), Reason: budget.text(textPrefix(available.Reason(), b.query.TextLimit)),
		RequiresParameters: needs, TruncatedText: truncated,
	}
}

// observationBudget is provisional until its node is admitted, so no page ends inside a
// node.
type observationBudget struct {
	bytes   int
	details int
	err     error
}

func (b *observationBudget) target(target Target) Target {
	target.part = PartID(b.text(string(target.part)))
	return target
}

func (b *observationBudget) text(value string) string {
	if b.err != nil {
		return ""
	}
	if len(value) > b.bytes {
		b.err = fmt.Errorf("%w: string bytes exceed ByteLimit", ErrObservationBudget)
		return ""
	}
	b.bytes -= len(value)
	return strings.Clone(value)
}

func (b *observationBudget) detail() bool {
	if b.err != nil {
		return false
	}
	if b.details == 0 {
		b.err = fmt.Errorf("%w: actions and relations exceed DetailLimit", ErrObservationBudget)
		return false
	}
	b.details--
	return true
}

func textPrefix(value string, maximum int) string {
	if len(value) <= maximum {
		return value
	}
	end := maximum
	for end > 0 && !utf8.RuneStart(value[end]) {
		end--
	}
	return value[:end]
}
