package term

import (
	"strings"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/termenv"
)

// DetectDepth judges the color depth by the terminal's environment, which for a remote
// session is not this process's. A nonempty NO_COLOR means none, and so does an unset
// or dumb TERM. An unknown terminal counts as truecolor, because many capable ones
// only claim to be xterm.
func DetectDepth(env termenv.Lookup) grid.Depth {
	if env.Set("NO_COLOR") {
		return grid.NoColor
	}
	if env.Is("COLORTERM", "truecolor") || env.Is("COLORTERM", "24bit") {
		return grid.TrueColor
	}
	switch termName := env.Term(); {
	case termName == "" || termName == "dumb":
		return grid.NoColor
	case strings.Contains(termName, "256"):
		return grid.Depth256
	default:
		return grid.TrueColor
	}
}
