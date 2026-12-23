package ansi

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/Tangerg/oolong/ui/internal/identity"
)

// ErrSequenceTooLong reports a sequence refused for its length, however reads split
// it.
var ErrSequenceTooLong = fmt.Errorf("ansi: sequence exceeds %d bytes", maxSequenceBytes)

const maxSequenceBytes = 1 << 16

// Scanner assembles [Piece]s across chunks. Their strings are borrowed for the
// visitor call. The zero value is ready. A Scanner belongs to one goroutine and must
// not be copied after first use.
type Scanner struct {
	_      identity.NoCopy
	active bool
	held   strings.Builder
	cursor sequenceCursor
	// discarded is the shortest prefix that still finds the end of a refused sequence.
	discarded string
}

// Feed visits complete pieces in order. An error or a panic from visit drops the rest
// of the chunk. A sequence over the limit is skipped whole and reported as
// [ErrSequenceTooLong] once the pieces after it were visited. It panics for a nil
// visitor and inside a visitor.
func (s *Scanner) Feed(chunk string, visit func(Piece) error) error {
	s.requireIdle()
	if visit == nil {
		panic("ansi: nil Scanner visitor")
	}
	if chunk == "" {
		return nil
	}
	s.active = true
	defer func() { s.active = false }()

	var refused error
	for chunk != "" {
		prefix := s.held.String()
		if s.discarded != "" {
			prefix = s.discarded
		}
		source := fragments{prefix: prefix, chunk: chunk}
		cut := s.boundary(source)
		if cut.end == 0 {
			return errors.Join(refused, s.hold(source))
		}

		used := max(0, cut.end-len(prefix))
		// On cancellation a trailing ESC in the old prefix starts the next piece.
		carry := prefix[min(cut.end, len(prefix)):]
		skip := s.discarded != ""
		if !skip && cut.kind != Plain && cut.end > maxSequenceBytes {
			refused, skip = ErrSequenceTooLong, true
		}
		var piece Piece
		if !skip {
			piece = cut.piece(s.join(source, used, cut.end))
		}
		s.reset()
		if !skip {
			if err := visit(piece); err != nil {
				return errors.Join(refused, err)
			}
		}
		s.held.WriteString(carry)
		chunk = chunk[used:]
	}
	return refused
}

func (s *Scanner) boundary(source fragments) boundary {
	if source.at(0) == Escape {
		return s.cursor.read(source)
	}
	text := source.chunk
	if source.prefix != "" {
		// The only pending plain text is an incomplete UTF-8 character.
		text = source.prefix + text[:min(len(text), utf8.UTFMax-len(source.prefix))]
	}
	return boundary{kind: Plain, end: plainSize(text)}
}

func (s *Scanner) join(source fragments, used, end int) string {
	switch {
	case source.prefix == "":
		return source.chunk[:used]
	case used == 0:
		return source.prefix[:end]
	default:
		s.held.WriteString(source.chunk[:used])
		return s.held.String()
	}
}

func (s *Scanner) hold(source fragments) error {
	if s.discarded == "" && s.cursor.at <= maxSequenceBytes {
		s.held.WriteString(source.chunk)
		return nil
	}
	first := s.discarded == ""
	// A refused sequence resumes from its introducer and an ESC or CSI intermediate
	// that is still undecided.

	keep := [3]byte{Escape, source.at(1)}
	n := 2
	last := source.at(len(source.prefix) + len(source.chunk) - 1)
	if last == Escape || keep[1] == ControlIntroducer && intermediate(last) {
		keep[n] = last
		n++
	}
	if s.discarded != string(keep[:n]) {
		s.discarded = string(keep[:n])
	}
	s.held.Reset()
	s.cursor = sequenceCursor{}
	if first {
		return ErrSequenceTooLong
	}
	return nil
}

// Pending is the undecided suffix waiting for another chunk, valid until the next
// Feed or Reset. A sequence refused for its length is not part of it.
func (s *Scanner) Pending() string {
	return s.held.String()
}

// Reset returns the Scanner to its zero state. It panics inside a visitor.
func (s *Scanner) Reset() {
	s.requireIdle()
	s.reset()
}

func (s *Scanner) requireIdle() {
	if s.active {
		panic("ansi: scanner mutation during Feed")
	}
}

func (s *Scanner) reset() {
	s.held.Reset()
	s.cursor = sequenceCursor{}
	s.discarded = ""
}
