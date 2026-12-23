package main

import (
	"context"
	"testing"
	"time"

	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/uitest"
)

func TestSessionKeysAnswerFromAnywhereAsTheHintsNameThem(t *testing.T) {
	host := uitest.New(t, uitest.Config{Width: 90, Height: 24})
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	ready := make(chan *agent, 1)
	app := program.InlineConfig{Host: host, Build: func(runtime *program.InlineRuntime) (scene.Element, error) {
		a, err := newAgent(runtime, mockBackend{})
		if err != nil {
			return scene.Element{}, err
		}
		ready <- a
		return a.Element(), nil
	}}
	session := uitest.Start(t, app.Run)
	a := uitest.Await(session, "agent construction", ready)
	for _, hint := range []string{"enter send", "ctrl+x cancel source", "ctrl+c quit"} {
		host.Shows(t, hint)
	}
	if err := a.runtime.Dispatcher().Invoke(ctx, func() error {
		a.sending.Bindings().Map().Rebind(sendPrompt, input.Keys{input.Ctrl.Rune('s')})
		a.session.Bindings().Map().Rebind(cancelSource, input.Keys{input.Ctrl.Rune('r')})
		a.session.Bindings().Map().Rebind(quitAgent, input.Keys{input.Ctrl.Rune('q')})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, hint := range []string{"ctrl+s send", "ctrl+r cancel source", "ctrl+q quit"} {
		host.Shows(t, hint)
	}

	host.Type("draft")
	host.Send(input.Key{Code: input.Character, Rune: 's', Mods: input.Ctrl})
	host.Shows(t, "Review tool call")
	// The review holds the keyboard, and the session's keys reach around it.
	host.Send(input.Key{Code: input.Character, Rune: 'r', Mods: input.Ctrl})
	host.Shows(t, "cancelled")

	host.Type("/he")
	host.Shows(t, "show the commands")
	host.Send(input.Key{Code: input.Character, Rune: 'q', Mods: input.Ctrl})
	select {
	case <-session.Done():
		session.Wait()
	case <-ctx.Done():
		t.Fatal("quit did not end the agent with a completion open")
	}
}
