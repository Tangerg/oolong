package program_test

import (
	"context"
	"errors"
	"io"
	"math"
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/publication"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/term"
)

func TestInvalidColorConfigurationFailsBeforeOpeningTheSession(t *testing.T) {
	cfg := program.Config{Color: grid.Depth(math.MaxUint8)}
	if err := (program.ScreenConfig{Config: cfg, Build: func(*program.Runtime) (scene.Element, error) {
		t.Fatal("invalid configuration invoked the builder")
		return scene.Element{}, nil
	}}).Validate(); !errors.Is(err, grid.ErrInvalidDepth) {
		t.Fatalf("screen configuration = %v", err)
	}
	if err := (program.InlineConfig{Config: cfg, Build: func(*program.InlineRuntime) (scene.Element, error) {
		t.Fatal("invalid configuration invoked the builder")
		return scene.Element{}, nil
	}}).Validate(); !errors.Is(err, grid.ErrInvalidDepth) {
		t.Fatalf("inline configuration = %v", err)
	}
}

func TestInvalidHostColorCannotEnterTheEnvironment(t *testing.T) {
	for _, override := range []grid.Depth{grid.Auto, grid.TrueColor} {
		writer := term.NewWriter(term.WriterConfig{Destination: io.Discard})
		t.Cleanup(func() { _ = writer.Close() })
		host := &partialHost{
			minimalHost: &minimalHost{events: make(chan input.Event), writer: writer, w: 2, h: 1},
			colorAnswer: grid.Depth(math.MaxUint8),
		}
		err := (program.ScreenConfig{Host: host, Color: override, Build: func(*program.Runtime) (scene.Element, error) {
			t.Fatal("invalid host color invoked the builder")
			return scene.Element{}, nil
		}}).Run(t.Context())
		if !errors.Is(err, grid.ErrInvalidDepth) || writer.Queued() != 0 {
			t.Errorf("override=%d: frames=%d err=%v", override, writer.Queued(), err)
		}
	}
}

func TestSessionConfigurationPreflightsTheWholeRun(t *testing.T) {
	host := &startupHost{Host: newHost(t)}
	build := func(*program.InlineRuntime) (scene.Element, error) {
		t.Fatal("invalid configuration reached Build")
		return scene.Element{}, nil
	}
	for _, test := range []struct {
		name string
		cfg  interface {
			Validate() error
			Run(ctx context.Context) error
		}
	}{
		{"missing screen builder", program.ScreenConfig{Host: host}},
		{"missing inline builder", program.InlineConfig{Host: host}},
		{"negative publication budget", program.InlineConfig{Host: host, Build: build, Publication: publication.Limits{MaxItems: -1}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := test.cfg.Validate()
			if err == nil {
				t.Fatal("Validate accepted an unusable session configuration")
			}
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			if runErr := test.cfg.Run(ctx); runErr == nil || runErr.Error() != err.Error() {
				t.Fatalf("Run = %v, Validate = %v", runErr, err)
			}
		})
	}
	if host.queries != 0 {
		t.Fatalf("preflight queried the host %d times", host.queries)
	}
}
