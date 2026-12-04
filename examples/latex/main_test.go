package main

import (
	"testing"

	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/uitest"
)

func TestTheFormulaDrawsDirectlyAndQuits(t *testing.T) {
	host := uitest.New(t, uitest.Config{Width: 72, Height: 16})
	app := program.ScreenConfig{Host: host, Build: buildLatex}
	session := uitest.Start(t, app.Run)

	host.Shows(t, "LaTeX")
	host.Shows(t, "√")
	host.Shows(t, "±")
	host.Shows(t, "q quit")

	host.Type("q")
	session.Wait()
}
