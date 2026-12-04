package main

import (
	"testing"

	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/uitest"
)

func TestTheDocumentReflowsAndQuits(t *testing.T) {
	host := uitest.New(t, uitest.Config{Width: 72, Height: 20})
	app := program.ScreenConfig{Host: host, Build: buildMarkdown}
	session := uitest.Start(t, app.Run)

	host.Shows(t, "Structured text stays structured")
	host.Shows(t, "immutable blocks")
	host.Shows(t, "final grid")
	host.Resize(44, 20)
	host.Shows(t, "Parsing, measuring, drawing")

	host.Type("q")
	session.Wait()
}
