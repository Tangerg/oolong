//go:build !windows

package term

import (
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/termenv"
)

func localDepth(env termenv.Lookup) grid.Depth { return DetectDepth(env) }
