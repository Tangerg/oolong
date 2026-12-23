package term

import (
	"cmp"
	"slices"
	"strings"

	"github.com/Tangerg/oolong/ui/core/ansi"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/termenv"
)

// KeyboardCompatible is the set of keyboard features that is safe to request
// everywhere. It makes modified keys unambiguous and reports alternate keys. It does
// not report releases, and text still arrives as text.
const KeyboardCompatible = input.KeyboardDisambiguate | input.KeyboardReportAlternates

// Modes encodes the terminal modes of a session. [Config.Modes] creates one. Enter and
// Leave only return the sequences, so that any transport can send them.
type Modes struct {
	altScreen       bool
	mouse           bool
	focus           bool
	keyboard        input.KeyboardFeatures
	observeKeyboard bool
	restoreCursor   string
}

func (m Modes) restoringCursor(style ansi.CursorStyle) Modes {
	m.restoreCursor = style.Sequence()
	return m
}

// Validate reports a configuration that no session accepts. Call it before acquiring
// the terminal, when there is nothing to undo.
func (c Config) Validate() error {
	return c.RestoreCursor.Shape.Validate()
}

// Modes returns the terminal modes for c. env describes the terminal, which for a
// remote session is not this process's environment. Nil means that nothing is known.
// The error is that of [Config.Validate].
func (c Config) Modes(env termenv.Lookup) (Modes, error) {
	if err := c.Validate(); err != nil {
		return Modes{}, err
	}
	keyboard := compatibleKeyboard(c.Features.Keyboard, env)
	return Modes{
		altScreen:       c.AltScreen,
		mouse:           c.Features.Mouse,
		focus:           c.Features.Focus,
		keyboard:        keyboard,
		observeKeyboard: keyboard != 0 || c.Features.Probe,
		restoreCursor:   c.RestoreCursor.Sequence(),
	}, nil
}

func compatibleKeyboard(features input.KeyboardFeatures, env termenv.Lookup) input.KeyboardFeatures {
	features &= input.KeyboardAll
	if features.Has(input.KeyboardReportText) {
		features |= input.KeyboardReportAllAsEscapes
	}
	if features == 0 {
		return features
	}

	// VS Code's terminal under WSL accepts the keyboard protocol and then corrupts its
	// sequences.
	terminal := env.Terminal()
	if env.WSL() && terminal == termenv.VSCode {
		return 0
	}

	// iTerm2 can send a key release to the parent shell after the program has ended.
	if terminal == termenv.ITerm2 {
		features &^= input.KeyboardReportEvents
	}
	return features
}

func keyboardOn(features input.KeyboardFeatures) string {
	if features == 0 {
		return ""
	}
	return ansi.PushKeyboard(int(features))
}

type mode struct {
	on, off string
	wanted  bool
}

func decMode(m ansi.Mode, wanted bool) mode { return mode{m.Set(), m.Reset(), wanted} }

// Bracketed paste is always on, so that pasted text cannot act as shortcuts.
func (m Modes) sequence() []mode {
	return []mode{
		decMode(ansi.ModeAltScreen, m.altScreen),
		decMode(ansi.ModeAnyEventMouse, m.mouse),
		decMode(ansi.ModeSGRMouse, m.mouse),
		decMode(ansi.ModeFocusReports, m.focus),
		{keyboardOn(m.keyboard), ansi.PopKeyboard, m.keyboard != 0},
		decMode(ansi.ModeBracketedPaste, true),
	}
}

func (m Modes) Enter() string {
	var b strings.Builder
	for _, mode := range m.sequence() {
		if mode.wanted {
			b.WriteString(mode.on)
		}
	}
	if m.observeKeyboard {
		b.WriteString(ansi.QueryKeyboard)
	}
	return b.String()
}

// Leave returns the sequence that turns the modes off in reverse order, restores the
// cursor's style and shows it.
func (m Modes) Leave() string {
	seq := m.sequence()
	var b strings.Builder
	for _, mode := range slices.Backward(seq) {
		if mode.wanted {
			b.WriteString(mode.off)
		}
	}
	restore := cmp.Or(m.restoreCursor, ansi.CursorReset.Sequence())
	b.WriteString(restore)
	b.WriteString(ansi.ModeCursorVisible.Set())
	return b.String()
}
