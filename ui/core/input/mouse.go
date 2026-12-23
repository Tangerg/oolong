package input

import (
	"image"

	"github.com/Tangerg/oolong/ui/core/ansi"
)

// The X10 and SGR encodings carry the same three fields.
const mouseReportFields = 3

const (
	mouseLeftButton = iota
	mouseMiddleButton
	mouseRightButton
	mouseNoButton
)

const (
	mouseShiftBit = 1 << (iota + 2)
	mouseAltBit
	mouseCtrlBit
	mouseMotionBit
	mouseWheelBit
)

const (
	mouseButtonMask = mouseNoButton
	mouseReportMask = mouseButtonMask | mouseShiftBit | mouseAltBit | mouseCtrlBit | mouseMotionBit | mouseWheelBit
	mouseWheelUp    = 0
	mouseWheelDown  = 1
)

const (
	sgrMousePress   = 'M'
	sgrMouseRelease = 'm'
)

// A terminal without SGR coordinates reports in the X10 encoding: three raw bytes
// offset by a space, without a terminator.
const (
	x10MouseIntro  = ansi.CSI + "M"
	x10MouseOffset = ' '
)

// mouseReport is a report of either encoding. Its coordinates count from one.
type mouseReport struct {
	bits     int
	x, y     int
	released bool
}

// The bytes of an incomplete report are not keys, so the end of input discards them.
func (p *Parser) advanceX10Mouse(trigger parseTrigger) (Event, bool) {
	if len(p.buf) < mouseReportFields {
		if trigger != inputEnded {
			return nil, false
		}
		p.take(len(p.buf))
		p.frame = noFrame
		return nil, true
	}
	fields := p.buf[:mouseReportFields]
	bits := int(fields[0]) - x10MouseOffset
	report := mouseReport{
		bits: bits,
		x:    int(fields[1]) - x10MouseOffset,
		y:    int(fields[2]) - x10MouseOffset,
		// X10 reports a release as no button, without saying which.
		released: bits&(mouseButtonMask|mouseMotionBit|mouseWheelBit) == mouseNoButton,
	}
	p.take(mouseReportFields)
	p.frame = noFrame
	return report.event(), true
}

func (r mouseReport) event() Event {
	if r.bits&^mouseReportMask != 0 || r.x < 1 || r.y < 1 {
		return nil
	}
	// The terminal counts from one.
	ev := Mouse{Pos: image.Pt(r.x-1, r.y-1), Mods: r.mods()}
	if r.bits&mouseWheelBit != 0 {
		action, ok := r.wheel()
		if !ok {
			return nil
		}
		ev.Action = action
		return ev
	}
	ev.Button = r.button()
	switch {
	case r.bits&mouseMotionBit != 0 && ev.Button == ButtonNone:
		ev.Action = MouseMove
	case r.bits&mouseMotionBit != 0:
		ev.Action = MouseDrag
	case r.released:
		ev.Action = MouseUp
	default:
		ev.Action = MouseDown
	}
	return ev
}

// A wheel report has its direction in the button field. The horizontal wheel is not
// supported.
func (r mouseReport) wheel() (MouseAction, bool) {
	switch r.bits & mouseButtonMask {
	case mouseWheelUp:
		return WheelUp, true
	case mouseWheelDown:
		return WheelDown, true
	default:
		return 0, false
	}
}

func (r mouseReport) button() Button {
	switch r.bits & mouseButtonMask {
	case mouseLeftButton:
		return ButtonLeft
	case mouseMiddleButton:
		return ButtonMiddle
	case mouseRightButton:
		return ButtonRight
	default:
		return ButtonNone
	}
}

func (r mouseReport) mods() Mods {
	var mods Mods
	if r.bits&mouseShiftBit != 0 {
		mods |= Shift
	}
	if r.bits&mouseAltBit != 0 {
		mods |= Alt
	}
	if r.bits&mouseCtrlBit != 0 {
		mods |= Ctrl
	}
	return mods
}
