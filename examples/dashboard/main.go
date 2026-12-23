// Command dashboard keeps task data with the application while scene children own
// input and layout, so multiple presentations share one task model.
package main

import (
	"context"
	"fmt"
	"os"
	"slices"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/term"
	"github.com/Tangerg/oolong/ui/kit"
)

func main() {
	app := program.ScreenConfig{Terminal: term.Features{Probe: true, Mouse: true}, Build: buildDashboard}
	if err := app.Run(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, "dashboard:", err)
		os.Exit(1)
	}
}

func buildDashboard(runtime *program.Runtime) (scene.Element, error) {
	d, err := newDashboard(runtime)
	if err != nil {
		return scene.Element{}, err
	}
	return d.Element(), nil
}

type dashboard struct {
	runtime *program.Runtime
	theme   kit.Theme

	shortcuts *base.Shortcuts
	timer     *program.Timer
	scope     *program.Scope
	tabs      *base.Tabs
	strip     *kit.Tabs
	work      *queue
	watch     *activity
	prefs     *kit.DataTable[preference]
	motion    bool
}

type preference string

const (
	ratePreference   preference    = "rate"
	motionPreference preference    = "motion"
	quitDashboard    keymap.Action = "quit"
)

// openPane is the action that opens each pane a digit can name, in pane order.
var openPane = [...]keymap.Action{
	"pane-1", "pane-2", "pane-3", "pane-4", "pane-5", "pane-6", "pane-7", "pane-8", "pane-9",
}

func dashboardKeys() *keymap.Map {
	keys := &keymap.Map{}
	keys.Bind(quitDashboard, input.Chord{Rune: 'q'})
	for pane, action := range openPane {
		keys.Bind(action, input.Chord{Rune: '1' + rune(pane)})
	}
	return keys
}

func newDashboard(runtime *program.Runtime) (*dashboard, error) {
	theme := kit.Suited(runtime.Environment().Ground(), runtime.Environment().Locale())

	d := &dashboard{runtime: runtime, theme: theme, motion: true}
	d.work = newQueue(theme)
	d.watch = newActivity(theme, d.work)
	d.prefs = kit.NewDataTable(kit.DataTableConfig[preference]{
		Behavior: base.ListConfig[preference]{
			Items: []preference{ratePreference, motionPreference},
			Act:   d.changePreference, Keys: base.DefaultSettingsKeys(), Actions: base.DefaultSettingsActions(),
		},
		Scope: theme.Scope(),
		Columns: []kit.DataColumn[preference]{
			{Text: func(item preference) string { return string(item) }},
			{Size: layout.Measured(0, 0), Cell: d.preferenceCell},
		},
	})

	d.strip = kit.NewTabs(kit.TabsConfig{Behavior: base.TabsConfig{Items: []base.Tab{
		{Title: "tasks", Content: d.work.Element()},
		{Title: "activity", Content: d.watch.Element()},
		{Title: "settings", Content: d.prefs.Element()},
	}}, Scope: theme.Scope()})
	d.tabs = d.strip.Controller()
	footer := scene.NewElement(scene.ElementConfig{Paint: d.drawHelp})
	page := scene.NewGroup(scene.GroupConfig{Axis: layout.Down, Element: scene.ElementConfig{Key: "dashboard"}, Items: []scene.Item{
		{Element: d.strip.Element(), Size: layout.Flex(1)}, {Element: footer, Size: layout.Fixed(1)},
	}})
	d.shortcuts = base.NewShortcuts(base.ShortcutsConfig{Content: page.Element(), Keys: dashboardKeys(), Do: d.do})
	var err error
	d.scope, err = runtime.NewScope(program.ScopeConfig{})
	if err != nil {
		return nil, err
	}
	d.timer, err = d.scope.Every(dashboardTickInterval, d.advance)
	if err != nil {
		d.scope.Close()
		return nil, err
	}
	return d, nil
}

func (d *dashboard) Element() scene.Element { return d.shortcuts.Element() }

func (d *dashboard) do(action keymap.Action) bool {
	if action == quitDashboard {
		d.runtime.Quit()
		return true
	}
	pane := slices.Index(openPane[:], action)
	if pane < 0 || pane >= d.tabs.Len() {
		return false
	}
	d.tabs.Select(pane)
	if tab, ok := d.tabs.Current(); ok {
		_ = tab.Content.RequestFocusFirst()
	}
	return true
}

func (d *dashboard) drawHelp(frame scene.Frame) {
	width, height := frame.Size()
	var prefix string
	switch numbered := min(d.tabs.Len(), len(openPane)); numbered {
	case 0:
	case 1:
		prefix = "1 pane  "
	default:
		prefix = fmt.Sprintf("1-%d pane  ", numbered)
	}
	x := frame.Text(0, 0, prefix, d.theme.Subtle)
	kit.Help{
		Theme: d.theme, Keys: kit.KeySources{d.tabs.Bindings(), d.shortcuts.Bindings()},
		Show: []keymap.Action{base.PrevTab, base.NextTab, quitDashboard},
	}.Draw(frame.View.Sub(grid.Area(x, 0, width-x, height)))
}

func (d *dashboard) advance() {
	if d.work.advance(d.watch.rate.Controller().Value()) {
		d.watch.record()
	}
	completed, total := d.work.completionTotals()
	if completed >= total {
		d.timer.Stop()
		d.timer = nil
		return
	}
	if d.motion {
		d.watch.tick()
	}
}

func (d *dashboard) preferenceCell(item preference, theme kit.Theme) kit.Cell {
	return kit.LabelCell(kit.Label{
		Text: d.preferenceValue(item), Style: theme.Accent, Align: layout.End, Ellipsis: theme.Glyphs.Ellipsis,
	})
}

func (d *dashboard) preferenceValue(item preference) string {
	switch item {
	case ratePreference:
		return formatRate(d.watch.rate.Controller().Value())
	case motionPreference:
		if d.motion {
			return "on"
		}
		return "off"
	default:
		return ""
	}
}

func (d *dashboard) changePreference(ctx context.Context, item preference, action keymap.Action) (scene.ActionState, error) {
	switch item {
	case ratePreference:
		return d.watch.rate.Controller().Request(ctx, action)
	case motionPreference:
		previous := d.motion
		switch action {
		case base.Decrease:
			d.motion = false
		case base.Increase:
			d.motion = true
		case base.Activate:
			d.motion = !d.motion
		default:
			return scene.Unchanged, scene.ErrUnavailable
		}
		return scene.AppliedIf(d.motion != previous), nil
	default:
		return scene.Unchanged, scene.ErrUnavailable
	}
}
