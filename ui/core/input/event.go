// Package input decodes terminal bytes into events. The events do not depend on how
// reads split the bytes. Transports own I/O and timing.
package input

import (
	"image"
	"strconv"
	"strings"
	"time"

	"github.com/Tangerg/oolong/ui/internal/enum"
)

// Event is one terminal report: a value of a type in this package, not a pointer to one
// or a wrapper around it.
type Event interface {
	terminalEvent()
}

// Source delivers events in order, each accepted by [Validate]. Events closes after the
// last one, and only then may Err be read. It is nil after a clean end.
//
// Timed events carry their arrival on the process clock. A zero time means that the
// program's reader received them.
type Source interface {
	Events() <-chan Event
	Err() error
}

// MaxDecodedEventBytes is the most a decoded event can cost in a queue, as [Validate]
// counts it. A longer paste arrives as several events.
const MaxDecodedEventBytes = 4 << 20

const eventOverhead = 1

// Stamp sets the arrival time of a timed event that has none yet.
func Stamp(event Event, at time.Time) Event {
	switch timed := event.(type) {
	case Key:
		if timed.At.IsZero() {
			timed.At = at
		}
		return timed
	case Mouse:
		if timed.At.IsZero() {
			timed.At = at
		}
		return timed
	default:
		return event
	}
}

type Mods uint8

// The bits are Kitty's, whose field holds them plus one.
const (
	Shift Mods = 1 << iota
	Alt
	Ctrl
	// Super is Command on macOS and the Windows key elsewhere. Only the Kitty protocol
	// reports it.
	Super
	Hyper
	Meta
)

const shortcutMods = Shift | Alt | Ctrl | Super | Hyper | Meta

func (m Mods) Has(want Mods) bool { return m&want == want }

var modifierNames = [...]struct {
	mod  Mods
	name string
}{{Ctrl, "ctrl"}, {Alt, "alt"}, {Shift, "shift"}, {Super, "super"}, {Hyper, "hyper"}, {Meta, "meta"}}

func (m Mods) String() string {
	var parts []string
	for _, named := range modifierNames {
		if m.Has(named.mod) {
			parts = append(parts, named.name)
		}
	}
	return strings.Join(parts, string(modSeparator))
}

// Code identifies a key. [Character] means a key that is named by [Key.Rune].
type Code int

const (
	// Character is the zero value, so a Key with only a Rune is a character press.
	Character Code = iota
	Enter
	Esc
	Backspace
	Tab
	Up
	Down
	Left
	Right
	Home
	End
	PageUp
	PageDown
	Delete
	Insert
	F1
	F2
	F3
	F4
	F5
	F6
	F7
	F8
	F9
	F10
	F11
	F12
	F13
	F14
	F15
	F16
	F17
	F18
	F19
	F20
	F21
	F22
	F23
	F24
	F25
	F26
	F27
	F28
	F29
	F30
	F31
	F32
	F33
	F34
	F35
	Keypad0
	Keypad1
	Keypad2
	Keypad3
	Keypad4
	Keypad5
	Keypad6
	Keypad7
	Keypad8
	Keypad9
	KeypadDecimal
	KeypadDivide
	KeypadMultiply
	KeypadSubtract
	KeypadAdd
	KeypadEnter
	KeypadEqual
	KeypadSeparator
	KeypadLeft
	KeypadRight
	KeypadUp
	KeypadDown
	KeypadPageUp
	KeypadPageDown
	KeypadHome
	KeypadEnd
	KeypadInsert
	KeypadDelete
	KeypadBegin

	codeEnd
)

// String is the name [ParseChord] reads.
func (c Code) String() string {
	if name, ok := codeNames[c]; ok {
		return name
	}
	if key, ok := keypadKeys[c]; ok {
		return key.name
	}
	if c >= F1 && c <= F35 {
		return "f" + strconv.Itoa(int(c-F1)+1)
	}
	return "unknown"
}

var codeNames = map[Code]string{
	Character: "char",
	Enter:     "enter",
	Esc:       "esc",
	Backspace: "backspace",
	Tab:       "tab",
	Up:        "up",
	Down:      "down",
	Left:      "left",
	Right:     "right",
	Home:      "home",
	End:       "end",
	PageUp:    "pageup",
	PageDown:  "pagedown",
	Delete:    "delete",
	Insert:    "insert",
}

type Transition uint8

const (
	// Press is all that a terminal without event types reports.
	Press Transition = iota
	Repeat
	Release
)

// Key is one keystroke. Ctrl with a letter arrives as the lower-case letter with [Ctrl]
// in Mods.
type Key struct {
	Code Code
	Rune rune
	// ShiftedRune is what Shift makes of the key in the active layout. BaseRune is the
	// same key in the PC-101 layout. Zero means that the terminal did not say.
	ShiftedRune rune
	BaseRune    rune
	Mods        Mods
	Transition  Transition
	// Text is what the key produced, if the terminal reports it. It can hold several code
	// points. [Key.Typed] decides what a key enters.
	Text string
	// At is when the first byte arrived. Zero means unknown.
	At time.Time
}

func (Key) terminalEvent() {}

// Is requires exactly mods.
func (k Key) Is(code Code, mods Mods) bool {
	return k.Code == code && k.Mods == mods
}

func (k Key) IsRune(r rune, mods Mods) bool {
	return k.Code == Character && k.Rune == r && k.Mods == mods
}

// Down reports a press or a repeat. A handler that checks for Press alone ignores a
// held key on terminals that report repeats.
func (k Key) Down() bool { return k.Transition == Press || k.Transition == Repeat }

func (k Key) String() string { return k.Chord().String() }

type MouseAction uint8

const (
	MouseDown MouseAction = iota
	MouseUp
	MouseDrag
	MouseMove
	WheelUp
	WheelDown
	// MouseLeave is sent by a container to the child the pointer left. It ends hover, not
	// a gesture.
	MouseLeave
	// MouseCancel is sent by a container that ends a gesture without a release. It is not
	// a click.
	MouseCancel
)

type Button uint8

const (
	// ButtonNone means no button for movement and the wheel, and an unknown one for
	// MouseUp.
	ButtonNone Button = iota
	ButtonLeft
	ButtonMiddle
	ButtonRight
)

// Mouse is a mouse event. Pos is in cells from the top left.
type Mouse struct {
	Pos    image.Point
	Action MouseAction
	Button Button
	Mods   Mods
	// At is when the first byte arrived. Zero means unknown.
	At time.Time
	// Wheel is how the terminal batches wheel reports, which the session fills in. Other
	// actions ignore it.
	Wheel Wheel
}

func (Mouse) terminalEvent() {}

func (m Mouse) Presses(button Button) bool { return m.Action == MouseDown && m.Button == button }

// Releases reports whether this releases button. An event with ButtonNone may release
// any.
func (m Mouse) Releases(button Button) bool {
	return m.Action == MouseUp && m.matchesButton(button)
}

// Drags reports whether this drags button. An event with ButtonNone may drag any.
func (m Mouse) Drags(button Button) bool {
	return m.Action == MouseDrag && m.matchesButton(button)
}

func (m Mouse) matchesButton(button Button) bool {
	return m.Button == ButtonNone || m.Button == button
}

// Paste is pasted text, of which nothing is a keystroke.
type Paste struct{ Text string }

func (Paste) terminalEvent() {}

type OSC struct {
	Command int
	// Params is everything after the command number and its semicolon, as the terminal
	// wrote it, with invalid UTF-8 replaced.
	Params string
}

func (OSC) terminalEvent() {}

// OSCRejection reports a complete OSC that was too long to keep. Prefix is its first
// parameter with the semicolon, or empty if that was too long as well.
type OSCRejection struct {
	Command int
	Prefix  string
}

func (OSCRejection) terminalEvent() {}

// DCS is a device-control reply. Only known replies are recognized, so that Alt+Shift+P
// stays a key.
type DCS struct{ Body string }

func (DCS) terminalEvent() {}

// APC is a Kitty graphics reply.
type APC struct{ Body string }

func (APC) terminalEvent() {}

// KeyboardFlags is the terminal's answer about which enhancements are on. A terminal
// may accept a request and grant only part of it.
type KeyboardFlags struct{ Features KeyboardFeatures }

func (KeyboardFlags) terminalEvent() {}

// KeyboardFeatures is a set of enhancements of the Kitty keyboard protocol. Zero is the
// legacy encoding.
type KeyboardFeatures int

const (
	// KeyboardDisambiguate tells keys apart that send the same legacy byte, such as Enter
	// and Shift+Enter.
	KeyboardDisambiguate KeyboardFeatures = 1 << iota
	// KeyboardReportEvents adds repeats and releases.
	KeyboardReportEvents
	KeyboardReportAlternates
	KeyboardReportAllAsEscapes
	// KeyboardReportText adds the text a key produced. The protocol requires
	// KeyboardReportAllAsEscapes with it, which a session therefore turns on too.
	KeyboardReportText

	// KeyboardAll is every enhancement known here. [KeyboardFlags] may hold others.
	KeyboardAll = KeyboardDisambiguate | KeyboardReportEvents | KeyboardReportAlternates |
		KeyboardReportAllAsEscapes | KeyboardReportText
)

func (k KeyboardFeatures) Has(features KeyboardFeatures) bool { return k&features == features }

// DeviceVersion holds raw numbers, because every terminal encodes its version its own
// way.
type DeviceVersion struct {
	Kind           int
	Version, Patch int
}

func (DeviceVersion) terminalEvent() {}

// DeviceAttributes is the answer to DA1. Every terminal gives it, so queries sent
// before it that have no answer yet will get none.
type DeviceAttributes struct {
	// Class is the terminal class, such as 62 for a VT220.
	Class int
	// A slice would make comparing Event values panic.
	claims string
}

func Attributes(class int, features ...int) DeviceAttributes {
	var b strings.Builder
	for _, n := range features {
		if n <= 0 {
			continue
		}
		if b.Len() > 0 {
			b.WriteByte(';')
		}
		b.WriteString(strconv.Itoa(n))
	}
	return DeviceAttributes{Class: class, claims: b.String()}
}

func (DeviceAttributes) terminalEvent() {}

// Features are the extensions the terminal claims, such as 4 for sixel. A claim is not
// proof.
func (d DeviceAttributes) Features() []int {
	if d.claims == "" {
		return nil
	}
	fields := strings.Split(d.claims, ";")
	out := make([]int, 0, len(fields))
	for _, field := range fields {
		if n, err := strconv.Atoi(field); err == nil {
			out = append(out, n)
		}
	}
	return out
}

func (d DeviceAttributes) Has(n int) bool {
	if n <= 0 {
		return false
	}
	for field := range strings.SplitSeq(d.claims, ";") {
		if claimed, err := strconv.Atoi(field); err == nil && claimed == n {
			return true
		}
	}
	return false
}

// Resize reports the size in cells. The size can be unchanged, after a change of pixel
// size or a handover, and the screen still needs to be redrawn.
type Resize struct{ Width, Height int }

func (Resize) terminalEvent() {}

type FocusIn struct{}

func (FocusIn) terminalEvent() {}

type FocusOut struct{}

func (FocusOut) terminalEvent() {}

var transitionNames = [...]string{Press: "press", Repeat: "repeat", Release: "release"}

func (t Transition) String() string { return enum.Name(transitionNames[:], t, "Transition") }

var mouseActionNames = [...]string{
	MouseDown: "down", MouseUp: "up", MouseDrag: "drag", MouseMove: "move",
	WheelUp: "wheel-up", WheelDown: "wheel-down", MouseLeave: "leave", MouseCancel: "cancel",
}

func (a MouseAction) String() string { return enum.Name(mouseActionNames[:], a, "MouseAction") }

var buttonNames = [...]string{ButtonNone: "none", ButtonLeft: "left", ButtonMiddle: "middle", ButtonRight: "right"}

func (b Button) String() string { return enum.Name(buttonNames[:], b, "Button") }
