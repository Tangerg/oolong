package program_test

import (
	"testing"
	"time"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/scene"
)

func fixtureElement(component interface {
	Draw(view grid.View)
	Handle(event input.Event) bool
},
) scene.Element {
	if component == nil {
		return scene.Element{}
	}
	return scene.NewElement(scene.ElementConfig{
		Paint: func(frame scene.Frame) { component.Draw(frame.View) },
		Handle: func(event scene.Event) scene.EventResult {
			return scene.EventResult{Consumed: component.Handle(event.Input())}
		},
	})
}

func publish(runtime *program.InlineRuntime, body grid.Drawable) error {
	_, err := runtime.Publisher().TryPublish(body)
	return err
}

// after runs on the UI goroutine, where FailNow must not be called.
func after(t *testing.T, runtime *program.Runtime, delay time.Duration, fn func()) func() {
	t.Helper()
	scope, err := runtime.NewScope(program.ScopeConfig{})
	if err != nil {
		t.Errorf("runtime.NewScope: %v", err)
		return func() {}
	}
	timer, err := scope.After(delay, func() { defer scope.Close(); fn() })
	if err != nil {
		scope.Close()
		t.Errorf("scope.After: %v", err)
		return func() {}
	}
	return func() { timer.Stop(); scope.Close() }
}

func every(t *testing.T, runtime *program.Runtime, interval time.Duration, fn func()) func() {
	t.Helper()
	scope, err := runtime.NewScope(program.ScopeConfig{})
	if err != nil {
		t.Errorf("runtime.NewScope: %v", err)
		return func() {}
	}
	timer, err := scope.Every(interval, fn)
	if err != nil {
		scope.Close()
		t.Errorf("scope.Every: %v", err)
		return func() {}
	}
	return func() { timer.Stop(); scope.Close() }
}
