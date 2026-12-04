package ansi

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/Tangerg/oolong/ui/internal/identity"
)

// ErrSequenceTooLong bounds retained escape syntax. The bound applies to whole
// sequences as well as incomplete ones so acceptance cannot depend on read splits.
var ErrSequenceTooLong = fmt.Errorf("ansi: sequence exceeds %d bytes", maxSequenceBytes)

const maxSequenceBytes = 1 << 16

// Scanner assembles [Piece]s across arbitrary input chunks. Pieces are borrowed
// only during the visitor call; retained strings must be cloned. Incomplete escapes
// and UTF-8 stay pending. The zero value is ready. A Scanner belongs to one goroutine
// and must not be copied after first use. Visitors may read Pending; reentering
// Feed or Reset panics.
type Scanner struct {
	_      identity.NoCopy
	active bool
	held   strings.Builder
	cursor sequenceCursor
	// The minimal prefix that still recognizes the end of a refused sequence.
	discarded string
}

// Feed visits complete pieces in order. Visitor errors stop scanning; panics
// propagate. Both discard the remainder because a rejected chunk cannot resume
// safely. [ErrSequenceTooLong] instead consumes the entire refused sequence and
// continues, preventing its body from becoming text. A later visitor failure is
// joined with any earlier framing error. A nil visitor panics before consuming bytes.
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
	// Resume a refused sequence from its introducer and any ambiguous ESC
	// or CSI intermediate. Its payload can be dropped immediately.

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

// Pending is the undecided suffix waiting for another chunk. The returned string
// is valid until the next call to Feed or Reset.
//
// A sequence already refused for its length is not part of it: an owner settling the
// end of a stream is asking what it still owes its consumer, and a refused sequence
// is owed to nobody.
func (s *Scanner) Pending() string {
	return s.held.String()
}

// Reset drops an undecided suffix and returns the Scanner to its zero state.
// It panics when called from this Scanner's active visitor.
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
