package main

import (
	"context"
	"io"
	"testing"
	"time"

	"github.com/Tangerg/oolong/ui/core/input"
)

func TestTheHintsNameTheKeysThatRunTheActions(t *testing.T) {
	h, c := startChat(t, func(ctx context.Context, _ string, _ io.Writer) error {
		<-ctx.Done()
		return context.Cause(ctx)
	})
	for _, hint := range []string{"enter send", "alt+enter newline", "ctrl+x cancel source"} {
		h.Shows(t, hint)
	}
	owner := c.runtime.Dispatcher()
	if err := owner.Invoke(t.Context(), func() error {
		c.sending.Bindings().Map().Rebind(send, input.Keys{input.Ctrl.Rune('s')})
		c.sending.Bindings().Map().Rebind(cancelSource, input.Keys{input.Ctrl.Rune('r')})
		c.leaving.Bindings().Map().Rebind(quit, input.Keys{input.Ctrl.Rune('q')})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, hint := range []string{"ctrl+s send", "alt+enter newline", "ctrl+r cancel source"} {
		h.Shows(t, hint)
	}

	h.Type("draft")
	h.Send(input.Key{Code: input.Character, Rune: 's', Mods: input.Ctrl})
	h.Shows(t, "Approve prompt")
	h.Press(input.Enter)
	awaitState(t, c, func(s state) bool { return s.active })
	h.Send(input.Key{Code: input.Character, Rune: 'r', Mods: input.Ctrl})
	awaitState(t, c, func(s state) bool { return !s.active && s.status == "cancelled" })

	h.Type("again")
	h.Send(input.Key{Code: input.Character, Rune: 's', Mods: input.Ctrl})
	h.Shows(t, "Approve prompt")
	h.Send(input.Key{Code: input.Character, Rune: 'q', Mods: input.Ctrl})
	select {
	case <-owner.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("quit did not end the program behind the approval dialog")
	}
}
