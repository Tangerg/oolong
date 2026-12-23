package program

import (
	"context"
	"errors"
	"time"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/publication"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/term"
	"github.com/Tangerg/oolong/ui/internal/identity"
)

// DefaultFrameInterval is the least time between paced frames.
const DefaultFrameInterval = 16 * time.Millisecond

// Config is what both kinds of session have in common. A nil Host opens the terminal. A
// given Host serves one Run at a time and is not closed by it.
type Config struct {
	Terminal      term.Features
	Color         grid.Depth
	Host          Host
	FrameInterval time.Duration
	// Actions limits the callbacks that wait, and Resources the accepted tasks, clocks and
	// streams. Zero means the default.
	Actions   int
	Resources int
	// InputEvents and InputBytes limit the input that waits. The default has room for every
	// event the decoder can produce.
	InputEvents int
	InputBytes  int
}

func (c Config) Validate() error {
	if err := c.Color.Validate(); err != nil {
		return err
	}
	if c.Host != nil && identity.IsNil(c.Host) {
		return errors.New("program: supplied host is nil")
	}
	if c.FrameInterval < 0 {
		return errors.New("program: frame interval cannot be negative")
	}
	if c.Actions < 0 || c.Resources < 0 || c.InputEvents < 0 || c.InputBytes < 0 {
		return errors.New("program: capacities cannot be negative")
	}
	return nil
}

// ScreenConfig describes a session on the alternate screen. Build runs once the host is
// ready.
type ScreenConfig struct {
	Config
	Build func(*Runtime) (scene.Element, error)
}

// InlineConfig describes a session in the ordinary output of the terminal.
type InlineConfig struct {
	Config
	Build       func(*InlineRuntime) (scene.Element, error)
	Publication publication.Limits
}

func (c ScreenConfig) Validate() error {
	if err := c.Config.Validate(); err != nil {
		return err
	}
	if c.Build == nil {
		return errors.New("program: screen requires Build")
	}
	return nil
}

func (c InlineConfig) Validate() error {
	if err := c.Config.Validate(); err != nil {
		return err
	}
	if c.Build == nil {
		return errors.New("program: inline requires Build")
	}
	return c.Publication.Validate()
}

// Run runs a session with a new scene and restores the terminal. A ctx that has already
// ended opens nothing.
func (c ScreenConfig) Run(ctx context.Context) error {
	if err := c.Validate(); err != nil {
		return err
	}
	return run(ctx, runConfig{Config: c.Config, build: c.Build})
}

// Run runs a session with a new scene and writes what was published before it returns. The
// terminal must satisfy the resize contract of [grid.Inline].
func (c InlineConfig) Run(ctx context.Context) error {
	if err := c.Validate(); err != nil {
		return err
	}
	return run(ctx, runConfig{
		Config: c.Config, publication: &c.Publication,
		build: func(rt *Runtime) (scene.Element, error) { return c.Build(&InlineRuntime{Runtime: rt}) },
	})
}

type runConfig struct {
	Config
	build       func(*Runtime) (scene.Element, error)
	publication *publication.Limits
}
