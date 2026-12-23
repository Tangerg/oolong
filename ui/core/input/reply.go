package input

import (
	"bytes"
	"strings"

	"github.com/Tangerg/oolong/ui/core/ansi"
	"github.com/Tangerg/oolong/ui/core/graphics"
)

// maxStringBody has room for a whole clipboard in base64. It is a limit because a
// terminal may open a string and never end it.
const maxStringBody = 1 << 20

// dcsHead decides whether the bytes after the DCS introducer are a reply: ">" begins a
// version, and a digit before "$" or "+" the answer to a setting or capability query.
// Nobody types those after Alt+Shift+P. They belong to the body, so size covers the
// introducer only.
func dcsHead(b []byte) (size int) {
	const marker = introducerLen
	if len(b) <= marker {
		return 0
	}
	switch {
	case b[marker] == versionReplyMarker:
		return introducerLen
	case b[marker] >= '0' && b[marker] <= '9':
		if len(b) <= marker+1 {
			return 0
		}
		if b[marker+1] == statusReplyMarker || b[marker+1] == capabilityReplyMarker {
			return introducerLen
		}
		return -1
	default:
		return -1
	}
}

// What follows the leading digit in an answer to a setting query (DECRQSS) and to a
// capability query (XTGETTCAP).
const (
	statusReplyMarker     = '$'
	capabilityReplyMarker = '+'
)

func graphicsHead(b []byte) int {
	matched, pending := graphics.MatchReplyPrefix(b[introducerLen:])
	if pending {
		return 0
	}
	if matched {
		return introducerLen
	}
	return -1
}

// controlString is the string a stringFrame reads. A refused one keeps its framing and
// the first parameter of an OSC.
type controlString struct {
	family  ansi.StringFamily
	command int
	body    []byte
	refused bool
}

func (p *Parser) introduceString(b []byte, family ansi.StringFamily, cmd, size int) (int, Event, bool) {
	switch {
	case size < 0:
		return decodeAlt(b)
	case size == 0:
		return 0, nil, false
	default:
		p.frame, p.str = stringFrame, controlString{family: family, command: cmd}
		return size, nil, true
	}
}

func (p *Parser) readString() (Event, bool) {
	for i := 0; i < len(p.buf); {
		n, result := p.str.family.Step(p.buf[i], p.buf[min(i+1, len(p.buf)-1)], i+1 < len(p.buf))
		switch result {
		case ansi.StringTerminated:
			p.take(i + n)
			return p.endString(), true
		case ansi.StringIncomplete:
			p.take(i)
			return nil, false
		case ansi.StringCanceled:
			p.take(i + n)
			p.abandonString()
			return nil, true
		case ansi.StringContent:
			i++
			if p.str.refused {
				continue
			}
			p.str.body = append(p.str.body, p.buf[i-1])
			if len(p.str.body) >= maxStringBody {
				// The rest is dropped as it arrives.
				p.take(i)
				p.str.refuse()
				return nil, true
			}
		}
	}
	p.take(len(p.buf))
	return nil, false
}

func (s *controlString) refuse() {
	var header []byte
	if s.family == ansi.OSC {
		if end := bytes.IndexByte(s.body, ';'); end >= 0 && end < maxParameterBytes {
			header = bytes.Clone(s.body[:end+1])
		}
	}
	s.body, s.refused = header, true
}

func (p *Parser) endString() Event {
	str := p.str
	p.abandonString()
	return str.event()
}

func (s *controlString) event() Event {
	body := strings.ToValidUTF8(string(s.body), replacement)
	switch {
	case s.refused && s.family == ansi.OSC:
		return OSCRejection{Command: s.command, Prefix: body}
	case s.refused:
		return nil
	case s.family == ansi.APC:
		return APC{Body: body}
	case s.family == ansi.DCS:
		return DCS{Body: body}
	default:
		return OSC{Command: s.command, Params: body}
	}
}

func (p *Parser) abandonString() {
	p.frame, p.str = noFrame, controlString{}
}
