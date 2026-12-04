package program_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/term"
)

type startupHost struct {
	program.Host
	queries int
}

func (h *startupHost) Size() (int, int, error) {
	h.queries++
	return h.Host.Size()
}

func (h *startupHost) Input() input.Source {
	h.queries++
	return h.Host.Input()
}

func (h *startupHost) Writer() term.FrameSink {
	h.queries++
	return h.Host.Writer()
}

func TestConfigurationStartsIndependentSessions(t *testing.T) {
	for _, inline := range []bool{false, true} {
		name := "screen"
		if inline {
			name = "inline"
		}
		t.Run(name, func(t *testing.T) {
			h := &startupHost{Host: newHost(t)}
			var builds []*program.Runtime
			buildErr := errors.New("builder failure")
			build := func(rt *program.Runtime) (scene.Element, error) {
				builds = append(builds, rt)
				if len(builds) == 1 {
					return scene.Element{}, buildErr
				}
				rt.Quit()
				return scene.NewElement(scene.ElementConfig{}), nil
			}
			var config interface {
				Run(ctx context.Context) error
			}
			cfg := program.Config{Host: h}
			if inline {
				config = program.InlineConfig{Config: cfg, Build: func(rt *program.InlineRuntime) (scene.Element, error) {
					return build(rt.Runtime)
				}}
			} else {
				config = program.ScreenConfig{Config: cfg, Build: build}
			}
			ctx, cancel := context.WithCancelCause(t.Context())
			cancel(errors.New("session withdrawn"))
			if err := config.Run(ctx); err != nil {
				t.Fatalf("cancelled Run = %v", err)
			}
			if h.queries != 0 || len(builds) != 0 {
				t.Errorf("cancelled session started: host queries=%d, built=%d", h.queries, len(builds))
			}
			if err := config.Run(t.Context()); !errors.Is(err, buildErr) {
				t.Fatalf("build failure = %v", err)
			}
			for attempt := 2; attempt <= 3; attempt++ {
				if err := config.Run(t.Context()); err != nil || len(builds) != attempt || builds[attempt-1] == builds[attempt-2] {
					t.Fatalf("Run %d: runtimes=%p, err=%v", attempt, builds, err)
				}
			}
		})
	}
}
