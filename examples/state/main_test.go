package main

import (
	"fmt"
	"image"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/examples/internal/formnav/formnavtest"
	"github.com/Tangerg/oolong/ui/kit"

	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/uitest"
)

func TestOwnedDraftsValidateBeforePublishingANormalizedSubmission(t *testing.T) {
	var values answers
	form, local := fields(&values)
	host := uitest.New(t, uitest.Config{Width: 70, Height: 18})
	app := program.ScreenConfig{Host: host, Build: func(runtime *program.Runtime) (scene.Element, error) {
		return dress(runtime, form), nil
	}}
	session := uitest.Start(t, app.Run)

	host.Shows(t, "Who owns this text?")
	host.Type("draft")
	host.Press(input.Tab)
	host.Type("owner")
	host.Press(input.Tab)
	host.Type("mixed")
	host.Press(input.Tab)
	guardedValue := strings.Repeat("x", maxGuardedRunes)
	host.Type(guardedValue + "x")
	host.Press(input.Enter)
	host.Shows(t, fmt.Sprintf("at most %d characters", maxGuardedRunes))
	host.Shows(t, guardedValue+"x")
	host.Press(input.Backspace)
	host.Press(input.Enter)

	session.Wait()
	if got := local.Text(); got != "draft" {
		t.Fatalf("local value = %q, want draft", got)
	}
	if values.exact != "owner" || values.normalized != "MIXED" || values.guarded != guardedValue {
		t.Fatalf("submitted values = %+v", values)
	}
}

func TestTheFieldAndTheButtonShareOneValue(t *testing.T) {
	form, _ := fields(new(answers))
	host := uitest.New(t, uitest.Config{Width: 70, Height: 18})
	app := program.ScreenConfig{Host: host, Build: func(runtime *program.Runtime) (scene.Element, error) {
		return dress(runtime, form), nil
	}}
	session := uitest.Start(t, app.Run)
	host.Shows(t, "application-owned notifications")
	for range 4 {
		host.Press(input.Tab)
	}
	host.Type(" ")
	host.Shows(t, "● on")
	for _, x := range []int{3, 21} {
		host.Pointer(input.Mouse{Pos: image.Pt(x, 17), Action: input.MouseDown, Button: input.ButtonLeft})
		host.Pointer(input.Mouse{Pos: image.Pt(x, 17), Action: input.MouseUp, Button: input.ButtonLeft})
		if x == 3 {
			host.Shows(t, "○ on")
		}
	}
	host.Press(input.Esc)
	session.Wait()
	if form.notifications.Get() || form.notifications.Revision() != 2 {
		t.Fatalf("notifications on = %t after %d changes, want one to turn them on and one to silence them",
			form.notifications.Get(), form.notifications.Revision())
	}
	if got := form.theme.Scope().Snapshot(); got.Theme != kit.Light(kit.Unicode()) || got.Revision != 3 {
		t.Fatalf("theme action did not publish one application palette: %+v", got)
	}
}

func TestQuitUsesCanonicalShortcuts(t *testing.T) {
	formnavtest.CheckQuit(t, func(runtime *program.Runtime) (scene.Element, error) {
		form, _ := fields(new(answers))
		return dress(runtime, form), nil
	})
}
