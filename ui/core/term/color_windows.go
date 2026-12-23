//go:build windows

package term

import (
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/termenv"
)

// A Windows console sets no TERM and still shows truecolor. A TERM that is set, as
// under mintty or MSYS, decides.
func localDepth(env termenv.Lookup) grid.Depth {
	if env != nil && !env.Set("NO_COLOR") && env.Term() == "" {
		return grid.TrueColor
	}
	return DetectDepth(env)
}
