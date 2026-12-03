package input

import (
	"errors"
	"fmt"
	"unicode"
	"unicode/utf8"
)

var ErrInvalidEvent = errors.New("input: invalid event")

// Validate checks an immutable terminal report and returns its queue charge:
// one unit plus its variable payload bytes. Invalid reports have zero charge.
// Terminal size policy and the meaning of query payloads belong to their owners.
// Unknown nonnegative keyboard feature bits remain valid.
func Validate(event Event) (int, error) {
	var payload int
	var err error
	switch e := event.(type) {
	case Key:
		payload, err = len(e.Text), e.validate()
	case Mouse:
		err = e.validate()
	case Paste:
		payload, err = len(e.Text), validateText(e.Text)
	case OSC:
		payload, err = len(e.Params), validateOSC(e.Command, e.Params)
	case OSCRejection:
		payload, err = len(e.Prefix), validateOSC(e.Command, e.Prefix)
	case DCS:
		payload, err = len(e.Body), validateText(e.Body)
	case APC:
		payload, err = len(e.Body), validateText(e.Body)
	case KeyboardFlags:
		if e.Features < 0 {
			err = fmt.Errorf("%w: negative keyboard features", ErrInvalidEvent)
		}
	case DeviceVersion:
		err = e.validate()
	case DeviceAttributes:
		payload = len(e.claims)
		if e.Class < 0 {
			err = fmt.Errorf("%w: negative device class", ErrInvalidEvent)
		}
	case Resize, FocusIn, FocusOut:
	default:
		err = fmt.Errorf("%w: noncanonical value %T", ErrInvalidEvent, event)
	}
	if err != nil {
		return 0, err
	}
	return eventOverhead + payload, nil
}

func (k Key) validate() error {
	if k.Transition > Release {
		return fmt.Errorf("%w: key transition %d", ErrInvalidEvent, k.Transition)
	}
	if k.Mods&^shortcutMods != 0 {
		return fmt.Errorf("%w: key modifiers %d", ErrInvalidEvent, k.Mods)
	}
	if err := k.validateIdentity(); err != nil {
		return err
	}
	if k.ShiftedRune != 0 && !k.Mods.Has(Shift) {
		return fmt.Errorf("%w: shifted identity without Shift", ErrInvalidEvent)
	}
	if k.Code == Character && k.Rune == 0 && (k.ShiftedRune != 0 || k.BaseRune != 0) {
		return fmt.Errorf("%w: alternate identity without a primary key", ErrInvalidEvent)
	}
	if err := validateText(k.Text); err != nil {
		return err
	}
	for _, r := range k.Text {
		if !associatedTextRune(r) {
			return fmt.Errorf("%w: key text contains a control character", ErrInvalidEvent)
		}
	}
	return nil
}

func (k Key) validateIdentity() error {
	if k.Code < Character || k.Code >= codeEnd {
		return fmt.Errorf("%w: key code %d", ErrInvalidEvent, k.Code)
	}
	for _, r := range [...]rune{k.Rune, k.ShiftedRune, k.BaseRune} {
		if !utf8.ValidRune(r) {
			return fmt.Errorf("%w: key identity is not a Unicode scalar", ErrInvalidEvent)
		}
		// A control character is never a key's printed identity: the keys that send
		// one have codes of their own, and modified letters keep their letter.
		if r != 0 && unicode.IsControl(r) {
			return fmt.Errorf("%w: key identity is a control character", ErrInvalidEvent)
		}
	}
	if k.Code != Character && k.Rune != 0 {
		return fmt.Errorf("%w: functional key also names a character", ErrInvalidEvent)
	}
	return nil
}

func (d DeviceVersion) validate() error {
	if d.Kind < 0 || d.Version < 0 || d.Patch < 0 {
		return fmt.Errorf("%w: negative device version field", ErrInvalidEvent)
	}
	return nil
}

func (m Mouse) validate() error {
	if m.Action > MouseCancel {
		return fmt.Errorf("%w: mouse action %d", ErrInvalidEvent, m.Action)
	}
	if m.Button > ButtonRight {
		return fmt.Errorf("%w: mouse button %d", ErrInvalidEvent, m.Button)
	}
	if m.Mods&^shortcutMods != 0 {
		return fmt.Errorf("%w: mouse modifiers %d", ErrInvalidEvent, m.Mods)
	}
	if m.Button != ButtonNone && (m.Action == MouseMove || m.Action == WheelUp || m.Action == WheelDown) {
		return fmt.Errorf("%w: non-button mouse action names a button", ErrInvalidEvent)
	}
	return nil
}

func validateText(text string) error {
	if !utf8.ValidString(text) {
		return fmt.Errorf("%w: invalid UTF-8 payload", ErrInvalidEvent)
	}
	return nil
}

func validateOSC(command int, body string) error {
	if command < 0 {
		return fmt.Errorf("%w: negative OSC command", ErrInvalidEvent)
	}
	return validateText(body)
}

func associatedTextRune(r rune) bool { return !unicode.IsControl(r) }
