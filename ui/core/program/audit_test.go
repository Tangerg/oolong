package program_test

import (
	"testing"

	"github.com/Tangerg/oolong/ui/core/graphics"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

type panicDraw struct{ calls int }

func (p *panicDraw) Draw(grid.View)        { p.calls++; panic("original draw failure") }
func (*panicDraw) Handle(input.Event) bool { return false }

func TestInlinePanicDoesNotDrawAgainDuringCleanup(t *testing.T) {
	host := newHost(t)
	root := &panicDraw{}
	defer func() {
		if failure := recover(); failure != "original draw failure" || root.calls != 1 {
			t.Fatalf("panic=%v, draws=%d", failure, root.calls)
		}
	}()
	_ = (program.InlineConfig{Host: host, Build: func(*program.InlineRuntime) (scene.Element, error) { return fixtureElement(root), nil }}).Run(t.Context())
	t.Fatal("draw panic was swallowed")
}

func TestImageOwnerCanReleaseTransmittedData(t *testing.T) {
	host := newHost(t)
	err := (program.ScreenConfig{Host: host, Build: func(r *program.Runtime) (scene.Element, error) {
		testcheck.NoError(t, r.Images().Release(host.imageOwner.Bind(graphics.Image{ID: 1})))
		r.Quit()
		return fixtureElement(&printer{}), nil
	}}).Run(t.Context())
	testcheck.NoError(t, err)
	if len(host.releasedImages) != 1 || host.releasedImages[0].ID != 1 {
		t.Fatal("image release did not reach host")
	}
}

type absentInputHost struct{ *host }

func (h absentInputHost) Input() input.Source { return (*host)(nil) }

func TestTypedNilTransportIsRefusedBeforeBuild(t *testing.T) {
	build := func(*program.Runtime) (scene.Element, error) {
		t.Fatal("invalid transport reached the application")
		return scene.Element{}, nil
	}
	if err := (program.ScreenConfig{Host: (*host)(nil), Build: build}).Validate(); err == nil {
		t.Fatal("typed nil host accepted")
	}
	for _, h := range []program.Host{
		&minimalHost{w: 1, h: 1},
		absentInputHost{newHost(t)},
	} {
		if err := (program.ScreenConfig{Host: h, Build: build}).Run(t.Context()); err == nil {
			t.Fatalf("%T accepted an absent transport", h)
		}
	}
}
