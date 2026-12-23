// Package ansi splits terminal bytes into escape sequences and text, and encodes
// sequences. It does not interpret them.
package ansi

import (
	"strings"
	"unicode/utf8"
)

const (
	Escape = 0x1b
	// Bell also ends an OSC string, for terminals that do not send ST.
	Bell   = 0x07
	Delete = 0x7f

	ControlIntroducer = '['

	escapeText            = string(rune(Escape))
	stringTerminatorFinal = '\\'
)

func C0(b byte) bool { return b < ' ' }

// Body reports whether b is a parameter or an intermediate byte.
func Body(b byte) bool { return intermediate(b) || parameter(b) }

func intermediate(b byte) bool { return b >= ' ' && b <= '/' }

func parameter(b byte) bool { return b >= '0' && b <= '?' }

func privateMarker(b byte) bool { return b >= '<' && b <= '?' }

func Final(b byte) bool { return b >= '@' && b <= '~' }

// Without a parameter section, ECMA-48 counts the parameter bytes as finals.
func escapeFinal(b byte) bool { return b >= '0' && b <= '~' }

type Kind uint8

const (
	Plain Kind = iota
	// Control is CSI, parameters, intermediates and a final byte.
	Control
	// String is a command with a body and a terminator. [Piece.Family] says which.
	String
	// Other is Escape, intermediates and a final byte.
	Other
	// Malformed began like a sequence and cannot be one. It is not text either:
	// showing it would print the introducer.
	Malformed
)

type Piece struct {
	Kind Kind
	// Raw is every byte of the piece, with its introducer and terminator.
	Raw string
	// Parameters belongs to a [Control] piece.
	Parameters string
	// Intermediates belongs to a [Control] piece, such as the space of DECSCUSR.
	Intermediates string
	// Body is what a [String] piece carries between introducer and terminator.
	Body string
	// Family belongs to a [String] piece.
	Family StringFamily
	// Final ends a [Control] or [Other] piece and selects its function.
	Final byte
}

// Next returns the first piece of s and its size. It reports false while s could
// still grow into a sequence or a UTF-8 character.
func Next(s string) (p Piece, n int, ok bool) {
	if s == "" {
		return Piece{}, 0, false
	}
	var cut boundary
	if s[0] == Escape {
		var cursor sequenceCursor
		cut = cursor.read(fragments{chunk: s})
	} else {
		cut = boundary{kind: Plain, end: plainSize(s)}
	}
	if cut.end == 0 {
		return Piece{}, 0, false
	}
	return cut.piece(s[:cut.end]), cut.end, true
}

func plainSize(s string) int {
	if i := strings.IndexByte(s, Escape); i >= 0 {
		return i
	}
	return completeText(s)
}

// completeText leaves out only a character that more bytes could finish. Invalid
// bytes are complete.
func completeText(s string) int {
	start := len(s) - 1
	for start > 0 && !utf8.RuneStart(s[start]) {
		start--
	}
	if utf8.FullRuneInString(s[start:]) {
		return len(s)
	}
	return start
}

// fragments is a pending prefix and the next chunk, read as one string without
// joining them.
type fragments struct{ prefix, chunk string }

func (s fragments) at(i int) byte {
	if i < len(s.prefix) {
		return s.prefix[i]
	}
	return s.chunk[i-len(s.prefix)]
}

type boundary struct {
	kind   Kind
	end    int // zero while undecided
	middle int // first intermediate for CSI, start of terminator for strings
}

func (b boundary) piece(raw string) Piece {
	p := Piece{Kind: b.kind, Raw: raw}
	switch b.kind {
	case Control:
		p.Parameters, p.Intermediates = raw[2:b.middle], raw[b.middle:len(raw)-1]
		p.Final = raw[len(raw)-1]
	case String:
		p.Family, p.Body = StringFamily(raw[1]), raw[2:b.middle]
	case Other:
		p.Final = raw[len(raw)-1]
	case Plain, Malformed:
	}
	return p
}

// at counts the bytes known to belong to the escape. A trailing ESC in a string is
// not one of them until the next byte makes it ST or the start of another sequence.
type sequenceCursor struct{ at, paramsEnd int }

func (c *sequenceCursor) read(s fragments) boundary {
	end := len(s.prefix) + len(s.chunk)
	if end < 2 {
		c.at = 1
		return boundary{}
	}
	intro := s.at(1)
	switch {
	case intro == ControlIntroducer:
		return c.control(s, end)
	case StringFamily(intro).Valid():
		return c.command(s, end, StringFamily(intro))
	default:
		c.at = max(c.at, 1)
		for c.at < end && intermediate(s.at(c.at)) {
			c.at++
		}
		if c.at == end {
			return boundary{}
		}
		if !escapeFinal(s.at(c.at)) {
			return boundary{kind: Malformed, end: c.at}
		}
		return boundary{kind: Other, end: c.at + 1}
	}
}

func (c *sequenceCursor) control(s fragments, end int) boundary {
	c.at = max(c.at, 2)
	if c.paramsEnd == 0 {
		for c.at < end && parameter(s.at(c.at)) {
			c.at++
		}
		if c.at == end {
			return boundary{}
		}
		c.paramsEnd = c.at
	}
	for c.at < end && intermediate(s.at(c.at)) {
		c.at++
	}
	if c.at == end {
		return boundary{}
	}
	if !Final(s.at(c.at)) {
		return boundary{kind: Malformed, end: c.at}
	}
	return boundary{kind: Control, end: c.at + 1, middle: c.paramsEnd}
}

func (c *sequenceCursor) command(s fragments, end int, family StringFamily) boundary {
	for c.at = max(c.at, 2); c.at < end; c.at++ {
		n, result := family.Step(s.at(c.at), s.at(min(c.at+1, end-1)), c.at+1 < end)
		switch result {
		case StringTerminated:
			return boundary{kind: String, end: c.at + n, middle: c.at}
		case StringCanceled:
			return boundary{kind: Malformed, end: c.at + n}
		case StringIncomplete:
			return boundary{}
		case StringContent:
		}
	}
	return boundary{}
}
