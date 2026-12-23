// Package formnavtest tests the keys of package formnav in a running example.
package formnavtest

import (
	"testing"
	"testing/synctest"

	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/uitest"
)

func CheckQuit(t *testing.T, build func(*program.Runtime) (scene.Element, error)) {
	t.Helper()
	for _, test := range []struct {
		name     string
		key      input.Key
		wantQuit bool
	}{
		{"ctrl-c", input.Key{Code: input.Character, Rune: 'c', Mods: input.Ctrl}, true},
		{"escape", input.Key{Code: input.Esc}, true},
		{"unmodified", input.Key{Code: input.Character, Rune: 'c'}, false},
		{"release", input.Key{Code: input.Character, Rune: 'c', Mods: input.Ctrl, Transition: input.Release}, false},
		{"extra-alt", input.Key{Code: input.Character, Rune: 'c', Mods: input.Ctrl | input.Alt}, false},
		{"alternate", input.Key{Code: input.Character, Rune: 'с', BaseRune: 'c', Mods: input.Ctrl}, true},
		{"extra-shift", input.Key{Code: input.Character, Rune: 'c', Mods: input.Ctrl | input.Shift}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				host := uitest.New(t, uitest.Config{Width: 50, Height: 20})
				app := program.ScreenConfig{Host: host, Build: build}
				session := uitest.Start(t, app.Run)
				synctest.Wait()
				if !host.Send(test.key) {
					t.Fatalf("host refused key %+v", test.key)
				}
				synctest.Wait()
				quit := false
				select {
				case <-session.Done():
					quit = true
					session.Wait()
				default:
				}
				if quit != test.wantQuit {
					t.Errorf("quit=%v, want %v for key %+v", quit, test.wantQuit, test.key)
				}
				if !quit {
					host.Press(input.Esc)
					synctest.Wait()
					session.Wait()
				}
			})
		})
	}
}
