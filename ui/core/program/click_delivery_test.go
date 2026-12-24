package program_test

import (
	"context"
	"image"
	"slices"
	"strconv"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/term"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

// slowSink keeps the program busy between preparing a frame and committing it.
type slowSink struct{ *term.Writer }

func (s slowSink) Queue(frame []byte) (uint64, error) {
	time.Sleep(time.Millisecond)
	defer time.Sleep(2 * time.Millisecond)
	return s.Writer.Queue(frame)
}

type slowOutput time.Duration

func (o slowOutput) Write(frame []byte) (int, error) {
	time.Sleep(time.Duration(o))
	return len(frame), nil
}

func TestEveryClickArrivesWhileOtherPartsOfTheScreenChange(t *testing.T) {
	for _, output := range []struct {
		name  string
		write time.Duration
	}{
		{"written before the commit", time.Millisecond},
		{"committed during the write", 5 * time.Millisecond},
	} {
		t.Run(output.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var heard []input.MouseAction
				writer := term.NewWriter(term.WriterConfig{Destination: slowOutput(output.write)})
				defer func() { testcheck.NoError(t, writer.Close()) }()
				host := &protocolHost{events: make(chan input.Event), writer: slowSink{writer}}
				config := program.ScreenConfig{Host: host, Build: func(runtime *program.Runtime) (scene.Element, error) {
					ticks := 0
					clock := scene.NewElement(scene.ElementConfig{Paint: func(frame scene.Frame) {
						frame.Text(0, 0, strconv.Itoa(ticks), grid.Style{})
					}})
					button := scene.NewElement(scene.ElementConfig{Handle: func(event scene.Event) scene.EventResult {
						mouse, pointer := event.Input().(input.Mouse)
						if pointer && mouse.Action != input.MouseLeave {
							heard = append(heard, mouse.Action)
						}
						return event.Result(pointer)
					}})
					scope, err := runtime.NewScope(program.ScopeConfig{})
					if err != nil {
						return scene.Element{}, err
					}
					if _, err = scope.Every(7*time.Millisecond, func() { ticks++; clock.Invalidate() }); err != nil {
						return scene.Element{}, err
					}
					return scene.NewGroup(scene.GroupConfig{Items: []scene.Item{
						{Element: clock, Size: layout.Fixed(1)},
						{Element: button, Size: layout.Fixed(1)},
					}}).Element(), nil
				}}
				ctx, cancel := context.WithCancel(t.Context())
				finished := make(chan error, 1)
				go func() { finished <- config.Run(ctx) }()
				time.Sleep(50 * time.Millisecond)
				const clicks = 200
				gesture := []input.MouseAction{input.MouseDown, input.MouseDrag, input.MouseUp}
				for range clicks {
					for _, action := range gesture {
						host.events <- input.Mouse{Action: action, Button: input.ButtonLeft, Pos: image.Pt(1, 1)}
						time.Sleep(1300 * time.Microsecond)
					}
				}
				time.Sleep(50 * time.Millisecond)
				cancel()
				testcheck.NoError(t, <-finished)
				if !slices.Equal(heard, slices.Repeat(gesture, clicks)) {
					count := make(map[input.MouseAction]int)
					for _, action := range heard {
						count[action]++
					}
					t.Fatalf("%d clicks reached the control as %v", clicks, count)
				}
			})
		})
	}
}
