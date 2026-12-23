// Package diff compares texts line by line.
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

// String panics for an unknown kind.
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
	// Old and New are the line's numbers in the two texts, counted from one. Zero means
	// that text does not have the line.
	Old, New int
}

// String is the line behind its marker. It panics for an unknown kind.
func (l Line) String() string { return l.Kind.String() + l.Text }

// Script holds every line of both texts once, with the removals of a passage before
// its additions. Validate checks a script from elsewhere.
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

// Same reports whether the texts are equal. It panics for an unknown kind.
func (s Script) Same() bool {
	if err := s.Validate(); err != nil {
		panic(err)
	}
	return !slices.ContainsFunc(s, func(line Line) bool { return line.Kind != Context })
}

// String panics for an unknown kind.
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

// Hunks returns the changed passages with up to context unchanged lines on each side.
// Passages whose context meets become one, and an unchanged script has none. The hunks
// own their text, so keeping one does not keep the script or its sources. Hunks panics
// for an unknown kind.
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
		// Adding context to i first would overflow for MaxInt.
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
	// Old and New are where the hunk begins in each text, counted from one. For a text
	// without a line in the hunk that is the place after its last line before it.
	Old, New int
}

// String panics for an unknown kind.
func (h Hunk) String() string { return h.Lines.String() }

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

// maxEdits bounds a search whose cost grows with the differences. Beyond it, the
// changed middle becomes one removal and one addition.
const maxEdits = 512

// myers compares what is left between the common prefix and suffix, which both begin
// at line from.
type myers struct {
	before, after []string
	from          int
}

// After d edits, frontier[r] is the furthest old line reached with r removals and
// d-r additions.
type frontier []int

// parent chooses the previous diagonal. A removal wins ties, both in the search and in
// the script written from it.
func (f frontier) parent(removals int) int {
	if removals > 0 && (removals == len(f) || f[removals-1] >= f[removals]) {
		return removals - 1
	}
	return removals
}

// trace returns the frontier before each edit and the number of removals. The path is
// nil when the search gave up.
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
