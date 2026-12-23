package term

import (
	"time"
	"unicode/utf16"
	"unicode/utf8"
)

// consoleInputRecord is INPUT_RECORD with its KEY_EVENT_RECORD member. With virtual
// terminal input, each record holds one UTF-16 unit of the byte stream.
type consoleInputRecord struct {
	eventType uint16
	_         uint16
	key       consoleKeyEvent
}

type consoleKeyEvent struct {
	keyDown         int32
	repeatCount     uint16
	virtualKeyCode  uint16
	virtualScanCode uint16
	unicodeChar     uint16
	controlKeyState uint32
}

const consoleKeyEventType = 0x0001

// consoleText decodes records already taken from the console. A repeat count or a
// surrogate pair can go on in the next read.
type consoleText struct {
	records []consoleInputRecord
	at      time.Time
	leading consoleSurrogate
}

type consoleSurrogate struct {
	unit uint16
	at   time.Time
}

func (c *consoleText) reset() {
	c.leading = consoleSurrogate{}
}

func (c *consoleText) read() readResult {
	out := readResult{at: c.at}
	for len(out.data)+utf8.UTFMax <= readChunkBytes {
		unit, ok := c.peek()
		if !ok {
			break
		}
		if c.leading.unit != 0 {
			leading := c.leading
			c.leading = consoleSurrogate{}
			if !leading.at.Equal(c.at) {
				out.firstAt = &leading.at
			}
			if trailingSurrogate(unit) {
				c.consume()
				out.data = utf8.AppendRune(out.data, utf16.DecodeRune(rune(leading.unit), rune(unit)))
			} else {
				// unit may be a character of its own, so leave it for the next round.
				out.data = utf8.AppendRune(out.data, utf8.RuneError)
			}
			continue
		}
		c.consume()
		switch {
		case leadingSurrogate(unit):
			c.leading = consoleSurrogate{unit: unit, at: c.at}
		case trailingSurrogate(unit):
			out.data = utf8.AppendRune(out.data, utf8.RuneError)
		default:
			out.data = utf8.AppendRune(out.data, rune(unit))
		}
	}
	return out
}

func (c *consoleText) peek() (uint16, bool) {
	for len(c.records) > 0 {
		record := &c.records[0]
		key := &record.key
		// Virtual terminal records have scan code zero, even for the NUL of Ctrl+Space. A
		// zero character with a scan code is a key without text, such as a modifier.
		if record.eventType == consoleKeyEventType && key.keyDown != 0 &&
			key.repeatCount != 0 && (key.unicodeChar != 0 || key.virtualScanCode == 0) {
			return key.unicodeChar, true
		}
		c.records = c.records[1:]
	}
	return 0, false
}

func (c *consoleText) consume() {
	key := &c.records[0].key
	key.repeatCount--
	if key.repeatCount == 0 {
		c.records = c.records[1:]
	}
}

// Package utf16 does not tell which half of a pair a lone unit is.
const (
	leadingSurrogateFirst, leadingSurrogateLast   = 0xd800, 0xdbff
	trailingSurrogateFirst, trailingSurrogateLast = 0xdc00, 0xdfff
)

func leadingSurrogate(unit uint16) bool {
	return unit >= leadingSurrogateFirst && unit <= leadingSurrogateLast
}

func trailingSurrogate(unit uint16) bool {
	return unit >= trailingSurrogateFirst && unit <= trailingSurrogateLast
}
