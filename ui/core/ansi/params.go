package ansi

import (
	"iter"
	"slices"
	"strings"
)

// Params is a parsed parameter section.
type Params struct {
	marker byte
	values []int
	ends   []int // exclusive field offsets, one per semicolon-separated group
}

// Parameter is one semicolon-separated parameter with its colon-separated
// subparameters. An empty field is zero, the protocol's default. A field that is not
// a number up to [Limit] is -1.
type Parameter struct{ values []int }

// Limit covers the 21 bits of a Unicode code point, which kitty key reports carry.
const Limit = 1 << 21

func Parse(body string) Params {
	var ps Params
	if body != "" && privateMarker(body[0]) {
		ps.marker = body[0]
		body = body[1:]
	}
	if body == "" {
		return ps
	}
	groups := strings.Count(body, ";") + 1
	ps.ends = make([]int, 0, groups)
	ps.values = make([]int, 0, groups+strings.Count(body, ":"))
	for field := range strings.SplitSeq(body, ";") {
		for sub := range strings.SplitSeq(field, ":") {
			ps.values = append(ps.values, parseParam(sub))
		}
		ps.ends = append(ps.ends, len(ps.values))
	}
	return ps
}

func parseParam(s string) int {
	if s == "" {
		return 0
	}
	value := 0
	for i := range len(s) {
		c := s[i]
		if c < '0' || c > '9' {
			return -1
		}
		value = value*10 + int(c-'0')
		if value > Limit {
			return -1
		}
	}
	return value
}

// Marker is the byte that makes the section private, such as '<' or '?', or zero.
func (ps Params) Marker() byte { return ps.marker }

// Valid reports whether every field is empty or a number up to [Limit].
func (ps Params) Valid() bool { return !slices.Contains(ps.values, -1) }

// At is the leading value of group i, or zero when the group is absent.
func (ps Params) At(i int) int {
	group := ps.Group(i)
	return group.At(0)
}

// Group is parameter i, or an empty one when the group is absent.
func (ps Params) Group(i int) Parameter {
	if i < 0 || i >= len(ps.ends) {
		return Parameter{}
	}
	start := 0
	if i > 0 {
		start = ps.ends[i-1]
	}
	return Parameter{values: ps.values[start:ps.ends[i]]}
}

func (ps Params) Len() int { return len(ps.ends) }

func (p Parameter) Len() int { return len(p.values) }

// At is field i, or zero when the field is absent.
func (p Parameter) At(i int) int {
	if i < 0 || i >= len(p.values) {
		return 0
	}
	return p.values[i]
}

func (p Parameter) Values() iter.Seq[int] { return slices.Values(p.values) }
