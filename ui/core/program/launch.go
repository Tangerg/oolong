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

// DefaultFrameInterval coalesces bursts without delaying ordinary interactive updates.
const DefaultFrameInterval = 16 * time.Millisecond

// Config describes the session resources shared by both rendering modes. A nil
// Host opens the local terminal. A supplied host retains its own lifecycle and must be exclusive to each active Run.
type Config struct {
	Terminal      term.Features
	Color         grid.Depth
	Host          Host
	FrameInterval time.Duration
	// Actions bounds ordinary pending callbacks; Resources bounds accepted tasks,
	// clocks and ingress streams. Zero selects the documented finite defaults.
	Actions   int
	Resources int
	// InputEvents and InputBytes bound the normalized-input queue. The default
	// byte budget accommodates every event emitted by the terminal decoder.
	InputEvents int
	InputBytes  int
}

// Validate rejects impossible resource policies without opening a host.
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

// ScreenConfig builds an attached scene after the alternate-screen host is ready.
type ScreenConfig struct {
	Config
	Build func(*Runtime) (scene.Element, error)
}

// InlineConfig adds a bounded publisher to an ordinary-screen session.
type InlineConfig struct {
	Config
	Build       func(*InlineRuntime) (scene.Element, error)
	Publication publication.Limits
}

// Validate checks the builder and resource policies without opening a terminal.
func (c ScreenConfig) Validate() error {
	if err := c.Config.Validate(); err != nil {
		return err
	}
	if c.Build == nil {
		return errors.New("program: screen requires Build")
	}
	return nil
}

// Validate checks the builder, resource policies and publication limits without opening a terminal.
func (c InlineConfig) Validate() error {
	if err := c.Config.Validate(); err != nil {
		return err
	}
	if c.Build == nil {
		return errors.New("program: inline requires Build")
	}
	return c.Publication.Validate()
}

// Run starts an alternate-screen session and restores an owned terminal on exit.
// Each call builds a fresh scene. An already cancelled context acquires nothing.
func (c ScreenConfig) Run(ctx context.Context) error {
	if err := c.Validate(); err != nil {
		return err
	}
	return run(ctx, runConfig{Config: c.Config, build: c.Build})
}

// Run starts an ordinary-screen session and drains accepted permanent content on exit.
// Each call builds a fresh scene. The terminal must satisfy [grid.Inline]'s resize contract.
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

func (c runConfig) openHost() (hostSession, error) {
	if c.Host != nil {
		return hostSession{Host: c.Host}, nil
	}
	terminal, err := term.Open(term.Config{Features: c.Terminal, AltScreen: c.publication == nil})
	if err != nil {
		return hostSession{}, err
	}
	return hostSession{Host: terminal, release: terminal.Close}, nil
}
