package graphics

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

const replyAccepted = "OK"

const queryPixelPNG = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAIAAACQd1PeAAAADElEQVR4nGNgYGAAAAAEAAH2FzhVAAAAAElFTkSuQmCC"

var (
	ErrMalformedReply = errors.New("graphics: malformed terminal reply")
	ErrRejected       = errors.New("graphics: terminal rejected image")
)

type Reply struct {
	ID, Number, Placement uint32
	Message               string
}

func (r Reply) Err() error {
	if r.Message == replyAccepted {
		return nil
	}
	return fmt.Errorf("%w: %s", ErrRejected, r.Message)
}

func (r Reply) valid() bool {
	return r.Message != "" && (r.ID != 0 || r.Message != replyAccepted && r.Number != 0)
}

// MatchReplyPrefix reports whether body begins a Kitty reply, or needs more bytes to
// tell it from typed Alt+_.
func MatchReplyPrefix(body []byte) (matched, pending bool) {
	_, matched, pending = replyFields(string(body))
	return matched, pending
}

func replyFields(body string) (fields string, matched, pending bool) {
	if body == "" {
		return "", false, true
	}
	if body[0] != graphicsCommand {
		return "", false, false
	}
	// After a failed allocation Kitty may leave out i and still write the separator.
	fields, _ = strings.CutPrefix(body[1:], ",")
	if fields == "" {
		return "", false, true
	}
	if fields[0] != imageIDField[0] && fields[0] != imageNumberField[0] {
		return "", false, false
	}
	if len(fields) == 1 {
		return "", false, true
	}
	return fields, fields[1] == '=', false
}

// ParseReply returns the request number even when another field is malformed, so that
// the request can be failed.
func ParseReply(body string) (Reply, error) {
	header, message, _ := strings.Cut(body, ";")
	fields, introduced, _ := replyFields(header)
	if !introduced {
		return Reply{}, ErrMalformedReply
	}
	valid := true
	var id, number, placement replyNumber
	for field := range strings.SplitSeq(fields, ",") {
		key, raw, _ := strings.Cut(field, "=")
		var target *replyNumber
		switch key {
		case imageIDField:
			target = &id
		case imageNumberField:
			target = &number
		case placementField:
			target = &placement
		default:
			valid = false
			continue
		}
		if !target.read(raw) {
			valid = false
		}
	}
	reply := Reply{ID: id.value, Number: number.value, Placement: placement.value, Message: message}
	if !valid || !reply.valid() {
		return reply, ErrMalformedReply
	}
	return reply, nil
}

type replyNumber struct {
	value uint32
	seen  bool
}

func (n *replyNumber) read(raw string) bool {
	if n.seen {
		n.value = 0
		return false
	}
	n.seen = true
	value, err := strconv.ParseUint(raw, 10, wireIntegerBits)
	if err != nil {
		return false
	}
	n.value = uint32(value)
	return true
}

// QueryPNG asks whether the terminal accepts a PNG the way [Transmit] sends it. It
// neither stores nor replaces an image.
func QueryPNG(w io.Writer, id uint32) error {
	if id == 0 {
		return errImageIdentity
	}
	return writeCommand(w, fmt.Appendf(nil, queryFormat, id, queryPixelPNG))
}
