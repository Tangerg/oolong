// Package termenv recognizes a terminal by the environment of its session. That environment
// can belong to a remote terminal, so it is always read through a [Lookup].
package termenv

import (
	"strings"

	"github.com/Tangerg/oolong/ui/internal/enum"
)

// Lookup reads a variable as os.LookupEnv does. A nil Lookup finds nothing.
type Lookup func(name string) (string, bool)

// Value returns an empty string for a variable that is not set.
func (l Lookup) Value(name string) string {
	if l == nil {
		return ""
	}
	value, _ := l(name)
	return value
}

// Set reports a value that is not empty. An empty variable counts as unset, as NO_COLOR
// requires.
func (l Lookup) Set(name string) bool { return l.Value(name) != "" }

// Is ignores case, because terminals write their names differently.
func (l Lookup) Is(name, want string) bool { return strings.EqualFold(l.Value(name), want) }

// Term is the terminfo name in lower case. The names follow families and no registry, so
// compare prefixes and parts of it.
func (l Lookup) Term() string { return strings.ToLower(l.Value("TERM")) }

// Identity joins the variables in which terminals name themselves, in lower case, for
// [Recognize]. The same terminal can be "iTerm.app" in TERM_PROGRAM and "iTerm2" in
// LC_TERMINAL.
func (l Lookup) Identity() string {
	return l.Term() + " " + strings.ToLower(l.Value("TERM_PROGRAM")+" "+l.Value("LC_TERMINAL"))
}

// Terminal looks for the variables only one terminal sets before it looks at names, because
// those survive a TERM that ssh or a configuration has changed.
func (l Lookup) Terminal() Terminal {
	switch {
	case l.Set("KITTY_WINDOW_ID"):
		return Kitty
	case l.Set("GHOSTTY_RESOURCES_DIR"):
		return Ghostty
	case l.Set("ALACRITTY_SOCKET"):
		return Alacritty
	case l.Set("VSCODE_INJECTION"):
		return VSCode
	default:
		return Recognize(l.Identity())
	}
}

// Multiplexed reports tmux, screen or Zellij. They encode what the outer terminal sends anew,
// so that terminal no longer describes the bytes that arrive here.
func (l Lookup) Multiplexed() bool {
	if l.Set("TMUX") || l.Set("STY") || l.Set("ZELLIJ") || l.Set("ZELLIJ_SESSION_NAME") {
		return true
	}
	term := l.Term()
	return l.Is("TERM_PROGRAM", "tmux") || strings.HasPrefix(term, "screen") || strings.HasPrefix(term, "tmux")
}

// WSL reports the Windows Subsystem for Linux, whose terminal belongs to Windows.
func (l Lookup) WSL() bool { return l.Set("WSL_INTEROP") || l.Set("WSL_DISTRO_NAME") }

// Memoized reads each variable once, so that several detectors see the same environment.
func (l Lookup) Memoized() Lookup {
	if l == nil {
		return nil
	}
	type fact struct {
		value string
		set   bool
	}
	facts := make(map[string]fact)
	return func(name string) (string, bool) {
		f, ok := facts[name]
		if !ok {
			f.value, f.set = l(name)
			facts[name] = f
		}
		return f.value, f.set
	}
}

// Terminal is a terminal that differs from others in ways no protocol reports.
type Terminal uint8

const (
	UnknownTerminal Terminal = iota
	AppleTerminal
	Alacritty
	Cursor
	Ghostty
	ITerm2
	Kitty
	Mintty
	Rio
	VSCode
	Warp
	WezTerm
	Windsurf
	Zed
)

// identifyingNames are parts of the names that terminals give themselves in the environment
// or in an XTVERSION reply. The first match wins.
var identifyingNames = [...]struct {
	name     string
	terminal Terminal
}{
	{"iterm", ITerm2},
	{"wezterm", WezTerm},
	{"mintty", Mintty},
	{"vscode", VSCode},
	{"cursor", Cursor},
	{"windsurf", Windsurf},
	{"zed", Zed},
	{"apple_terminal", AppleTerminal},
	{"ghostty", Ghostty},
	{"kitty", Kitty},
	{"alacritty", Alacritty},
	{"warp", Warp},
	{"rio", Rio},
}

// Recognize returns the terminal that name describes: one it reported itself, or
// [Lookup.Identity].
func Recognize(name string) Terminal {
	name = strings.ToLower(name)
	for _, known := range identifyingNames {
		if strings.Contains(name, known.name) {
			return known.terminal
		}
	}
	return UnknownTerminal
}

var terminalNames = [...]string{
	UnknownTerminal: "unknown", AppleTerminal: "apple_terminal", Alacritty: "alacritty", Cursor: "cursor",
	Ghostty: "ghostty", ITerm2: "iterm2", Kitty: "kitty", Mintty: "mintty", Rio: "rio", VSCode: "vscode",
	Warp: "warp", WezTerm: "wezterm", Windsurf: "windsurf", Zed: "zed",
}

func (t Terminal) String() string { return enum.Name(terminalNames[:], t, "Terminal") }
