package program_test

import (
	"context"
	"fmt"
	"time"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/scene"
)

// Validate checks the configuration without acquiring a terminal. Run invokes
// Build after the host is ready.
func ExampleScreenConfig_Validate() {
	cfg := program.ScreenConfig{Build: func(runtime *program.Runtime) (scene.Element, error) {
		now := time.Now()
		scope, err := runtime.NewScope(program.ScopeConfig{})
		if err != nil {
			return scene.Element{}, err
		}
		if _, err := scope.Every(time.Second, func() { now = time.Now() }); err != nil {
			return scene.Element{}, err
		}
		return scene.NewElement(scene.ElementConfig{
			Paint: func(frame scene.Frame) { frame.Text(0, 0, now.Format(time.TimeOnly), grid.Style{}) },
			Handle: func(event scene.Event) scene.EventResult {
				if key, ok := event.Input().(input.Key); ok && key.Down() && key.Rune == 'q' {
					runtime.Quit()
					return scene.EventResult{Consumed: true}
				}
				return scene.EventResult{}
			},
		}), nil
	}}
	fmt.Println(cfg.Validate())
	// Output: <nil>
}

func ExampleInlineConfig_Validate() {
	cfg := program.InlineConfig{Build: func(_ *program.InlineRuntime) (scene.Element, error) {
		return scene.NewElement(scene.ElementConfig{Paint: func(frame scene.Frame) { frame.Text(0, 0, "Working", grid.Style{}) }}), nil
	}}
	fmt.Println(cfg.Validate())
	// Output: <nil>
}

func ExampleScope_Start() {
	type result struct{ count int }
	load := func(scope *program.Scope, apply func(result, error)) (*program.Task, error) {
		return scope.Start(program.Work[result]{
			Run: func(ctx context.Context) (result, error) {
				if err := ctx.Err(); err != nil {
					return result{}, context.Cause(ctx)
				}
				return result{count: 42}, nil
			},
			Apply: apply,
		})
	}
	_ = load
	fmt.Println("worker execution and UI delivery have separate lifetimes")
	// Output: worker execution and UI delivery have separate lifetimes
}
