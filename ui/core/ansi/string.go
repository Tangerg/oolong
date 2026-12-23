package ansi

import (
	"strconv"
	"strings"
)

type StringFamily byte

const (
	OSC StringFamily = ']'
	DCS StringFamily = 'P'
	APC StringFamily = '_'
	PM  StringFamily = '^'
	SOS StringFamily = 'X'
)

const (
	OSCIntroducer = escapeText + string(OSC)
	DCSIntroducer = escapeText + string(DCS)
	APCIntroducer = escapeText + string(APC)
)

const (
	// OSCTitle sets the icon and window titles together.
	OSCTitle     = 0
	OSCDirectory = 7
	OSCHyperlink = 8
	// OSCNotify posts a notification, or reports progress to ConEmu.
	OSCNotify     = 9
	OSCForeground = 10
	OSCBackground = 11
	OSCClipboard  = 52
	// OSCiTerm2 carries iTerm2 metadata and inline files.
	OSCiTerm2 = 1337
	// OSC9Progress selects ConEmu's progress command inside OSC 9.
	OSC9Progress = "4;"
)

// OSCPrefix starts an OSC sequence. The caller adds parameters and a terminator.
func OSCPrefix(command int) string { return OSCIntroducer + strconv.Itoa(command) + ";" }

// OSCHeader reads the command of an OSC sequence that may be incomplete. The size
// covers the introducer and the separator after the command. It is zero while more
// bytes are needed and -1 when they cannot help.
func OSCHeader[S ~string | ~[]byte](s S) (command, size int) {
	for i := range len(OSCIntroducer) {
		if i == len(s) {
			return 0, 0
		}
		if s[i] != OSCIntroducer[i] {
			return 0, -1
		}
	}
	const maxDigits = 5
	for i := len(OSCIntroducer); i < len(s); i++ {
		c := s[i]
		if c >= '0' && c <= '9' {
			if i-len(OSCIntroducer) == maxDigits {
				return 0, -1
			}
			command = command*10 + int(c-'0')
			continue
		}
		if i > len(OSCIntroducer) {
			switch c {
			case ';':
				return command, i + 1
			case Bell, Escape:
				return command, i
			}
		}
		return 0, -1
	}
	return 0, 0
}

// OSC returns the command and parameters of a complete OSC piece.
func (p Piece) OSC() (command int, params string, ok bool) {
	if p.Kind != String || p.Family != OSC {
		return 0, "", false
	}
	command, size := OSCHeader(p.Raw)
	start := size - len(OSCIntroducer)
	if start < 0 || start > len(p.Body) {
		return 0, "", false
	}
	return command, p.Body[start:], true
}

// OSC9Notification reports whether OSC 9 carries notification text. ConEmu reserves
// bodies that start with a number for commands, and some of those print text.
func OSC9Notification(params string) bool {
	body := strings.TrimSpace(params)
	return body == "" || body[0] < '0' || body[0] > '9'
}

// xterm's palette, special and dynamic colors change appearance without moving the
// cursor. The 100-series addresses the same colors.
func colorOSC(command int) bool {
	const (
		palette             = 4
		specialColorMode    = 6
		highlightForeground = 19
		colorControlOffset  = 100
	)
	if command >= colorControlOffset {
		command -= colorControlOffset
	}
	return command >= palette && command <= specialColorMode ||
		command >= OSCForeground && command <= highlightForeground
}

// OSCPreservesText reports whether p leaves cell text and cursor position alone.
// Set atLineStart only when the cursor is known to be at the left margin.
func (p Piece) OSCPreservesText(atLineStart bool) bool {
	command, params, ok := p.OSC()
	if !ok {
		return false
	}
	const (
		iconTitle        = 1
		windowTitle      = 2
		shellIntegration = 133
		vsCode           = 633
	)
	if colorOSC(command) {
		return true
	}
	switch command {
	case OSCTitle, iconTitle, windowTitle, OSCDirectory, OSCHyperlink, OSCClipboard:
		return true
	case OSCNotify:
		return OSC9Notification(params) || strings.HasPrefix(params, OSC9Progress) || strings.HasPrefix(params, "9;")
	case shellIntegration, vsCode:
		marker, _, _ := strings.Cut(params, ";")
		switch marker {
		case "A":
			// WezTerm starts a fresh line here. Other terminals only mark the prompt.
			return atLineStart
		case "B", "C", "D", "P":
			return true
		case "E":
			return command == vsCode
		}
	case OSCiTerm2:
		return strings.HasPrefix(params, "CurrentDir=") || params == "SetMark"
	}
	return false
}

func (f StringFamily) Valid() bool {
	switch f {
	case OSC, DCS, APC, PM, SOS:
		return true
	default:
		return false
	}
}

type StringResult uint8

const (
	StringContent StringResult = iota
	StringTerminated
	StringCanceled
	StringIncomplete
)

const (
	cancel     = 0x18
	substitute = 0x1a
)

// Step reads one position of a string body and returns how many bytes it consumed.
// An Escape that cancels the string is not consumed: it starts the next sequence. The
// C1 ST does not end a string, because its byte occurs inside UTF-8 text.
func (f StringFamily) Step(current, next byte, hasNext bool) (int, StringResult) {
	switch {
	case current == Bell && f == OSC:
		return 1, StringTerminated
	case current == cancel || current == substitute:
		return 1, StringCanceled
	case current != Escape:
		return 1, StringContent
	case !hasNext:
		return 0, StringIncomplete
	case next == stringTerminatorFinal:
		return 2, StringTerminated
	default:
		return 0, StringCanceled
	}
}
