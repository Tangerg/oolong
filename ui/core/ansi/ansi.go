// Package ansi owns escape-sequence syntax shared by terminal input and output
// decoders. Semantic interpretation remains with each consumer.
package ansi

import (
	"strings"
	"unicode/utf8"
)

const (
	Escape = 0x1b
	// Bell remains necessary for OSC peers that do not send ST.
	Bell = 0x07
	// Delete is outside both control sets, yet no sequence can contain it either.
	Delete = 0x7f

	// ControlIntroducer is the byte after Escape that begins a [Control] sequence.
	ControlIntroducer = '['

	// escapeText is Escape as text, so composed sequences spell each byte once.
	escapeText = string(rune(Escape))
	// stringTerminatorFinal is the byte after Escape that ends a [String] sequence.
	stringTerminatorFinal = '\\'
)

// C0 reports the seven-bit control set, which can interrupt a sequence but
// never continue one.
func C0(b byte) bool { return b < ' ' }

// Body accepts both parameter and intermediate bytes so scanners can share the
// framing rule; Piece keeps those sections separate for semantic decoding.
func Body(b byte) bool { return intermediate(b) || parameter(b) }

func intermediate(b byte) bool { return b >= ' ' && b <= '/' }

func parameter(b byte) bool { return b >= '0' && b <= '?' }

// privateMarker opens a parameter section that only private sequences use.
func privateMarker(b byte) bool { return b >= '<' && b <= '?' }

func Final(b byte) bool { return b >= '@' && b <= '~' }

// escapeFinal ends an escape sequence that has no parameter section, so the
// parameter bytes are finals here rather than continuation.
func escapeFinal(b byte) bool { return b >= '0' && b <= '~' }

type Kind uint8

const (
	Plain Kind = iota
	// Control is ESC [ — parameters and a final byte. Styling, cursor movement,
	// erasure and mode changes are all this shape.
	Control
	// String is a command with a body and a terminator: an operating system
	// command, a device control string, and the three like them. [Piece.Family]
	// says which.
	String
	// Other is an escape with intermediates and a final byte and no parameters:
	// selecting a character set, entering keypad mode, saving the cursor.
	Other
	// Malformed is bytes that began like a sequence and cannot be one. They are a
	// piece of their own rather than text, because a reader that fell back to
	// reading them as text would print the introducer.
	Malformed
)

type Piece struct {
	Kind Kind
	// Raw is the piece's own bytes, whole. For a sequence it includes the
	// introducer and the terminator, so that a reader passing what it does not
	// understand through to a terminal can pass it on exactly as it came.
	Raw string
	// Parameters is the parameter-byte section of a [Control] piece. Keeping it
	// separate from Intermediates prevents a semantic decoder from trying to parse
	// an intermediate byte as a number.
	Parameters string
	// Intermediates selects a variant of a [Control] piece. DECSCUSR, for example,
	// is CSI Ps SP q and therefore carries one space here.
	Intermediates string
	// Body is a [String] piece's payload without its introducer or terminator. It is
	// empty for the other piece kinds.
	Body string
	// Family is the kind of command a [String] piece is. It is zero for the other
	// piece kinds.
	Family StringFamily
	// Final is the byte that ended a [Control] or [Other] piece and says what it
	// was. It is zero for the other piece kinds.
	Final byte
}

// Next consumes nothing while the prefix could still grow into a sequence or
// UTF-8 character. Scanner retains that undecided suffix across arbitrary chunks.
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

// completeText returns the end of the complete UTF-8 prefix of s. Invalid bytes
// are complete input and remain a semantic decoder's decision; only a valid rune
// prefix missing its final bytes must wait for the next chunk.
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

// A suspended sequence can end anywhere in the incoming read. Inspect both
// fragments in place so a short pending prefix never requires copying the read.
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

// at counts bytes known to belong to this escape. A trailing ESC in a string
// remains undecided until the next byte selects ST or starts another sequence.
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
