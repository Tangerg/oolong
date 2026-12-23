package main

import (
	"testing"

	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/uitest"
)

func TestTypingNarrowsAndEnterPicks(t *testing.T) {
	chosen := ""
	host := uitest.New(t, uitest.Config{Width: 60, Height: 12})
	app := program.ScreenConfig{Host: host, Build: func(runtime *program.Runtime) (scene.Element, error) {
		return newPicker(runtime, files(), &chosen).Element(), nil
	}}
	session := uitest.Start(t, app.Run)

	host.Shows(t, "type to narrow")
	host.Shows(t, "25 of 25")

	host.Type("termwri")
	host.Shows(t, "1 of 25")
	// "ter.go" and not "writer.go": the characters that answered the query are drawn
	// in another style, so the row reaches the terminal in pieces. That is the
	// feature, and a test that asserted on the whole word would be asserting that it
	// is not there.
	host.Shows(t, "ter.go")

	host.Press(input.Enter)
	session.Wait()
	if chosen != "ui/core/term/writer.go" {
		t.Fatalf("picked %q", chosen)
	}
}

func TestTheArrowsMoveTheListWhileTheQueryKeepsTheKeyboard(t *testing.T) {
	chosen := ""
	host := uitest.New(t, uitest.Config{Width: 60, Height: 12})
	app := program.ScreenConfig{Host: host, Build: func(runtime *program.Runtime) (scene.Element, error) {
		return newPicker(runtime, []string{"first", "second", "third"}, &chosen).Element(), nil
	}}
	session := uitest.Start(t, app.Run)
	host.Shows(t, "3 of 3")
	host.Press(input.Down)
	host.Press(input.Down)
	host.Type("ir")
	host.Shows(t, "2 of 3")
	host.Press(input.Down)
	// Enter takes only a row the reader has seen under the cursor.
	if _, err := host.Repaint(t.Context()); err != nil {
		t.Fatal(err)
	}
	host.Press(input.KeypadEnter)
	session.Wait()
	if chosen != "third" {
		t.Fatalf("picked %q", chosen)
	}
}
