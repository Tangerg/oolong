package ansi

import (
	"iter"
	"slices"
	"strings"
)

// Params owns shared parameter syntax so decoders cannot disagree about empty,
// malformed, or out-of-range fields.
type Params struct {
	marker byte
	values []int
	ends   []int // exclusive field offsets, one per semicolon-separated group
}

// Parameter is one semicolon-separated parameter and its colon-separated
// subparameters.
//
// A field left empty is the protocol's default, which is zero. A field that is not
// a number, or is far larger than any parameter legitimately gets, is -1: a decoder
// can then refuse the sequence instead of acting on a value invented for it.
// Parameter is an immutable view into its [Params]; its methods do not expose the
// parser's storage.
type Parameter struct{ values []int }

// Limit includes the full 21-bit space needed for Kitty Unicode key reports;
// a smaller bound would reject valid keys in the last Unicode plane.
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

// Marker is the byte a private sequence begins with — '<' for a mouse report, '?'
// for a terminal's answer about a mode — or zero for an ordinary sequence.
func (ps Params) Marker() byte { return ps.marker }

// Valid reports whether every parameter field was numeric and within [Limit]. Empty
// fields are valid protocol defaults; malformed and excessive fields are represented
// by a negative value and make the complete parameter section invalid.
func (ps Params) Valid() bool { return !slices.Contains(ps.values, -1) }

// At is the leading value of group i, or zero when the group is absent.
func (ps Params) At(i int) int {
	group := ps.Group(i)
	return group.At(0)
}

// Group is parameter i and its subparameters, or an empty parameter when i is
// outside the sequence.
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

// At returns field i, or zero when i is outside the parameter. Zero is also the
// protocol default for an omitted field.
func (p Parameter) At(i int) int {
	if i < 0 || i >= len(p.values) {
		return 0
	}
	return p.values[i]
}

// Values visits the parameter's fields in wire order without exposing mutable
// parser storage.
func (p Parameter) Values() iter.Seq[int] { return slices.Values(p.values) }
