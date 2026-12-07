// Package diff keeps line boundaries in its edit script so consumers can render
// or apply changes without reconstructing them.
package diff

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

type Kind uint8

const (
	Context Kind = iota
	Added
	Removed
)

var ErrInvalidKind = errors.New("diff: invalid line kind")

func (k Kind) Validate() error {
	if k > Removed {
		return fmt.Errorf("%w: %d", ErrInvalidKind, k)
	}
	return nil
}

// String panics for an invalid kind so an unknown change cannot appear as context.
func (k Kind) String() string {
	if err := k.Validate(); err != nil {
		panic(err)
	}
	switch k {
	case Added:
		return "+"
	case Removed:
		return "-"
	default:
		return " "
	}
}

type Line struct {
	Kind Kind
	Text string
	// Old and New are the line's number in each text, counting from one, and zero
	// where the line is not in that text. A reader looking for what to open and where
	// needs the number in the text that still exists; a reader reading a change needs
	// both.
	Old, New int
}

// String panics for an invalid Kind so the marker cannot misrepresent the line.
func (l Line) String() string { return l.Kind.String() + l.Text }

// Script is a change to a text, as the lines that make it.
//
// It reads top to bottom as the change itself: every line of both texts appears once,
// in an order in which the removals and the additions of the same passage sit together.
// Same, String and Hunks panic for unknown line kinds so malformed input cannot be
// displayed as a different change. Validate supports error-returning input boundaries.
type Script []Line

func (s Script) Validate() error {
	for i, line := range s {
		if err := line.Kind.Validate(); err != nil {
			return fmt.Errorf("diff: line %d: %w", i, err)
		}
	}
	return nil
}

func Between(before, after []string) Script {
	// The ends first. Two versions of a file usually differ in the middle, and the
	// shortest edit script between them is found by not looking at the parts that are
	// the same.
	head := 0
	for head < len(before) && head < len(after) && before[head] == after[head] {
		head++
	}
	tail := 0
	for tail < len(before)-head && tail < len(after)-head &&
		before[len(before)-1-tail] == after[len(after)-1-tail] {
		tail++
	}

	middle := myers{
		before: before[head : len(before)-tail],
		after:  after[head : len(after)-tail],
		from:   head,
	}
	path, removed := middle.trace()
	// Every line of after appears once, plus one entry for each removal.
	out := make(Script, len(after)+removed)
	for i := range head {
		out[i] = Line{Text: before[i], Old: i + 1, New: i + 1}
	}
	middle.write(out[head:len(out)-tail], path, removed)
	for i := range tail {
		at := len(before) - tail + i
		out[len(out)-tail+i] = Line{Text: before[at], Old: at + 1, New: len(after) - tail + i + 1}
	}
	return out
}

// Same panics for any invalid line kind, even after an earlier change has already
// established that the script differs, so the answer covers the complete script.
func (s Script) Same() bool {
	if err := s.Validate(); err != nil {
		panic(err)
	}
	return !slices.ContainsFunc(s, func(line Line) bool { return line.Kind != Context })
}

// String panics for invalid line kinds so malformed input cannot acquire
// apparently valid change markers.
func (s Script) String() string {
	if err := s.Validate(); err != nil {
		panic(err)
	}
	var b strings.Builder
	for _, line := range s {
		b.WriteString(line.String())
		b.WriteByte('\n')
	}
	return b.String()
}

// Hunks is the changed parts of the script with context lines around them, and
// everything else left out.
//
// A file that changed in two places may have hundreds of unchanged lines. Overlapping runs of context
// are one hunk rather than two, because a gap of one unchanged line is not a gap worth
// drawing a break across.
//
// A context of zero is the changed lines alone. A script with nothing changed in it has
// no hunks at all, which is how "these are the same" is said.
//
// Each hunk owns its line storage and text. Retaining a small changed passage therefore
// does not retain the complete script or the source documents its lines were sliced
// from, and changing the script after this call cannot change an already-built hunk.
// Invalid line kinds panic before any hunk is constructed; every returned passage
// must describe a valid change.
func (s Script) Hunks(context int) []Hunk {
	if err := s.Validate(); err != nil {
		panic(err)
	}
	context = max(context, 0)
	var out []Hunk
	start, end := 0, 0
	for i, line := range s {
		if line.Kind == Context {
			continue
		}
		// Windows arrive in order. Merge each one once so dense changes
		// do not repeatedly mark the same context, even at MaxInt.
		left := i - min(context, i)
		right := i + 1 + min(context, len(s)-1-i)
		if end == 0 || left > end {
			if end != 0 {
				out = append(out, s.hunk(start, end))
			}
			start = left
		}
		end = right
	}
	if end != 0 {
		out = append(out, s.hunk(start, end))
	}
	return out
}

type Hunk struct {
	Lines Script
	// Old and New are where the hunk begins in each text, counting from one. A side
	// the hunk has no lines in, as for a pure insertion, begins one past the last
	// line of that text before the hunk.
	Old, New int
}

// String panics for invalid line kinds so the passage cannot misstate a change.
func (h Hunk) String() string { return h.Lines.String() }

// hunk copies s[start:end]. Its positions come from the lines before it, so a side
// with no lines in the hunk still has a place in its text.
func (s Script) hunk(start, end int) Hunk {
	h := Hunk{Lines: make(Script, end-start), Old: 1, New: 1}
	for i, line := range s[start:end] {
		line.Text = strings.Clone(line.Text)
		h.Lines[i] = line
	}
	for _, line := range slices.Backward(s[:start]) {
		if h.Old == 1 && line.Old > 0 {
			h.Old = line.Old + 1
		}
		if h.New == 1 && line.New > 0 {
			h.New = line.New + 1
		}
		if h.Old > 1 && h.New > 1 {
			break
		}
	}
	return h
}

// maxEdits bounds the Myers search, whose cost grows with differing lines.
// Beyond this limit, the changed middle is represented as removal and addition.
const maxEdits = 512

// The common prefix and suffix have already been removed. Both texts start
// at the same line number and the first edit starts at their origin.
type myers struct {
	before, after []string
	from          int
}

// After d edits, frontier[r] is the furthest old line reached with r removals
// and d-r additions. These are the only d+1 reachable diagonals.
type frontier []int

// parent chooses the previous diagonal. A removal wins ties so searches and
// reconstructed scripts put the same change first when several paths are shortest.
func (f frontier) parent(removals int) int {
	if removals > 0 && (removals == len(f) || f[removals-1] >= f[removals]) {
		return removals - 1
	}
	return removals
}

// trace returns the frontiers preceding the chosen edits and their removal
// count. A nil path replaces the entire middle.
func (m myers) trace() ([]frontier, int) {
	n, size := len(m.before), len(m.after)
	if min(n, size) == 0 || max(n, size)-min(n, size) > maxEdits {
		return nil, n
	}
	path := []frontier{{0}}
	for edits := 1; edits <= maxEdits; edits++ {
		prev := path[edits-1]
		next := make(frontier, edits+1)
		for removals := range next {
			parent := prev.parent(removals)
			x := prev[parent] + (removals - parent)
			y := x + edits - 2*removals
			for x < n && y < size && m.before[x] == m.after[y] {
				x, y = x+1, y+1
			}
			if x == n && y == size {
				return path, removals
			}
			next[removals] = x
		}
		path = append(path, next)
	}
	return nil, n
}

func (m myers) write(out Script, path []frontier, removals int) {
	if path == nil {
		for i, line := range m.before {
			out[i] = Line{Kind: Removed, Text: line, Old: m.from + i + 1}
		}
		for i, line := range m.after {
			out[len(m.before)+i] = Line{Kind: Added, Text: line, New: m.from + i + 1}
		}
		return
	}
	x, y := len(m.before), len(m.after)
	at := len(out)
	for d, prev := range slices.Backward(path) {
		parent := prev.parent(removals)
		prevX := prev[parent]
		prevY := prevX + d - 2*parent
		for x > prevX && y > prevY {
			x, y, at = x-1, y-1, at-1
			out[at] = Line{Text: m.before[x], Old: m.from + x + 1, New: m.from + y + 1}
		}
		at--
		if removals == parent {
			y--
			out[at] = Line{Kind: Added, Text: m.after[y], New: m.from + y + 1}
		} else {
			x--
			out[at] = Line{Kind: Removed, Text: m.before[x], Old: m.from + x + 1}
		}
		removals = parent
	}
}
