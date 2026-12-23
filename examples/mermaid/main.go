// Command mermaid previews a diagram as terminal graphics or Unicode text.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/Tangerg/oolong/extensions/markdown"
	"github.com/Tangerg/oolong/extensions/mermaid"
	"github.com/Tangerg/oolong/ui/core/graphics"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/term"
	"github.com/Tangerg/oolong/ui/kit"
)

const (
	flowchart = "flowchart LR\n A[Source] --> B[Sketch] --> C[Terminal]"
	sequence  = "sequenceDiagram\n Owner->>Worker: Prepare source\n Worker-->>Owner: Diagram\n Owner->>Terminal: Upload accepted image"
)

func main() {
	if err := run(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, "mermaid:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) (err error) {
	terminal, err := term.Open(term.Config{AltScreen: true, Features: term.Features{Probe: true, Mouse: true}})
	if err != nil {
		return err
	}
	defer func() { err = terminal.CloseAfter(err) }()
	return runScreen(ctx, terminal, flowchart)
}

// The host outlives Run so its image owner can release the final resource.
func runScreen(ctx context.Context, host program.Host, source string) (err error) {
	var screen *diagramScreen
	defer func() {
		if screen != nil {
			err = errors.Join(err, screen.close())
		}
	}()
	images, _ := host.(program.ImageHost)
	//nolint:contextcheck // Every scope the screen opens derives from the session context Run(ctx) creates.
	app := program.ScreenConfig{Host: host, Build: func(runtime *program.Runtime) (scene.Element, error) {
		screen = newDiagramScreen(runtime, images)
		screen.show(source)
		return screen.Element(), runtime.SetFramePreparation(screen.prepareFrame)
	}}
	return app.Run(ctx)
}

type diagramScreen struct {
	element    scene.Element
	runtime    *program.Runtime
	config     mermaid.Config
	renderSlot chan struct{}
	textOnly   bool
	open       func(context.Context, string) error
	theme      kit.Theme
	keys       *keymap.Map
	images     imageLedger
	toolbar    scene.Snapshot[[]toolbarButton]
	doc        *markdown.Snapshot
	current    diagram
}

func newDiagramScreen(runtime *program.Runtime, images program.ImageHost) *diagramScreen {
	s := &diagramScreen{
		runtime:    runtime,
		config:     mermaid.Config{Theme: "flexoki-dark"},
		renderSlot: make(chan struct{}, 1),
		open:       openImage,
		theme:      kit.Suited(runtime.Environment().Ground(), runtime.Environment().Locale()),
		keys:       diagramKeys(),
		images:     imageLedger{host: images, pending: make(map[graphics.Resource]struct{})},
	}
	if runtime.Environment().Ground().Light() {
		s.config.Theme = "flexoki"
	}
	s.element = scene.NewElement(scene.ElementConfig{
		Key:       "mermaid",
		Focusable: func() bool { return true },
		Paint:     s.paint,
		Handle:    s.handle,
	})
	return s
}

func (s *diagramScreen) Element() scene.Element { return s.element }

func (s *diagramScreen) paint(frame scene.Frame) {
	view := frame.View
	width, height := view.Size()
	if height < 1 {
		return
	}
	_, pictures := s.runtime.Images().LiveCell()
	s.toolbar.Stage(frame, drawToolbar(view, s.keys, s.theme.Accent, pictures))
	footer := s.footer()
	top := max(1, height-footer.HeightForWidth(width))
	s.doc.Draw(view.Sub(grid.Area(0, 1, width, top-1)))
	footer.Draw(view.Sub(grid.Area(0, top, width, height-top)))
}

func (s *diagramScreen) footer() grid.Drawable {
	switch {
	case s.current.notice != "":
		return kit.NewParagraph(s.current.notice, s.theme.Subtle)
	case s.current.failure != nil:
		return kit.NewParagraph(s.current.failure.Error(), s.theme.Danger)
	case s.current.preparing:
		return kit.Label{Text: "Preparing Mermaid…", Style: s.theme.Subtle}
	default:
		return kit.Help{Theme: s.theme, Keys: s.keys, Show: []keymap.Action{replaceDiagramSource, quitDiagram}}
	}
}

func (s *diagramScreen) handle(event scene.Event) scene.EventResult {
	action, ok := s.actionFor(event)
	if !ok || !s.act(action) {
		return scene.EventResult{}
	}
	s.element.Invalidate()
	return scene.EventResult{Consumed: true}
}

// actionFor resolves a click against the toolbar of the frame it arrived in,
// which is the toolbar the user aimed at even if the bindings changed since.
func (s *diagramScreen) actionFor(event scene.Event) (keymap.Action, bool) {
	switch in := event.Input().(type) {
	case input.Mouse:
		if in.Action != input.MouseDown || in.Button != input.ButtonLeft {
			return "", false
		}
		buttons, _ := event.Read(&s.toolbar)
		return buttonAt(buttons, in.Pos)
	case input.Key:
		return s.keys.ActionFor(in)
	default:
		return "", false
	}
}

func (s *diagramScreen) act(action keymap.Action) bool {
	switch action {
	case quitDiagram:
		s.runtime.Quit()
	case replaceDiagramSource:
		if s.current.source == sequence {
			s.show(flowchart)
		} else {
			s.show(sequence)
		}
	case copyDiagramSource:
		s.current.notice = s.copy(s.current.source, "Source")
	case copyDiagramPath, openDiagram:
		s.export(".svg", action == openDiagram)
	case copyPNGPath:
		s.export(".png", false)
	case toggleText:
		if _, ok := s.runtime.Images().LiveCell(); !ok {
			return false
		}
		s.textOnly = !s.textOnly
	default:
		return false
	}
	return true
}

func (s *diagramScreen) copy(value, subject string) string {
	if err := s.runtime.Clipboard().Copy(value); err != nil {
		return "Clipboard unavailable"
	}
	return subject + " copy queued"
}

// close runs after Run has returned, when the program has already revoked every
// pending delivery, so no result can still reach the screen.
func (s *diagramScreen) close() error {
	if s.current.work != nil {
		s.current.work.Close()
	}
	s.doc = nil
	return s.images.releaseAll()
}
