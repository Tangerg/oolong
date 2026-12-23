package kit_test

import (
	"context"
	"strings"
	"testing"
	"unicode"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/gridtest"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
	"github.com/Tangerg/oolong/ui/kit"
)

func TestThemeCascadeSharesOneLiveOwnerAndOwnsOverrides(t *testing.T) {
	scenes := scenetest.For(t)

	initial := kit.Dark(kit.Glyphs{})
	owner := kit.NewThemeOwner(initial)
	branchText := grid.Style{FG: grid.RGBColor(1, 2, 3)}
	branch := owner.Scope().With(kit.ThemeOverride{Text: &branchText})
	instanceText := grid.Style{} // An explicit terminal-default style is an override.
	first := kit.NewButton(kit.ButtonConfig{Behavior: base.ButtonConfig{Label: "one"}, Scope: branch})
	second := kit.NewButton(kit.ButtonConfig{Behavior: base.ButtonConfig{Label: "two"}, Scope: branch.With(kit.ThemeOverride{Text: &instanceText})})
	// Disabled buttons use Muted; supply an action so this test observes Text.
	active := func(context.Context) (scene.ActionResult[struct{}], error) {
		return scene.ActionResult[struct{}]{State: scene.Applied}, nil
	}
	third := kit.NewButton(kit.ButtonConfig{Behavior: base.ButtonConfig{Label: "three", Activate: active}, Scope: branch})
	fourth := kit.NewButton(kit.ButtonConfig{Behavior: base.ButtonConfig{Label: "four", Activate: active}, Scope: branch.With(kit.ThemeOverride{Text: &instanceText})})
	group := scene.NewGroup(scene.GroupConfig{Axis: layout.Down, Items: []scene.Item{{Element: first.Element(), Size: layout.Fixed(1)}, {Element: second.Element(), Size: layout.Fixed(1)}, {Element: third.Element(), Size: layout.Fixed(1)}, {Element: fourth.Element(), Size: layout.Fixed(1)}}})
	root := scenes.Mount(group.Element())
	testcheck.NoError(t, fourth.Element().RequestFocus())
	// A scope owns the pointed-to override, not the caller's variable.
	branchText = grid.Style{FG: grid.RGBColor(9, 8, 7)}
	instanceText = branchText
	snapshot := branch.Snapshot()
	if snapshot.Theme.Text.FG != grid.RGBColor(1, 2, 3) || snapshot.Revision != 1 {
		t.Fatal("scope retained caller-owned token pointers")
	}
	surface := grid.NewSurface(12, 4)
	root.Draw(surface.View())
	if gridtest.CellAt(surface, 0, 2).Style.FG != grid.RGBColor(1, 2, 3) {
		t.Fatal("subtree override was not used by component")
	}
	// Focus style changes accents, so read the explicit override through a separate
	// owner-free snapshot with the same instance construction in the next frame.
	wake := root.Changes()
	updated := kit.Light(kit.Glyphs{})
	owner.Set(updated)
	select {
	case <-wake:
	default:
		t.Fatal("theme change did not wake the scene")
	}
	if owner.Revision() != 2 || branch.Snapshot().Revision != 2 || branch.Snapshot().Theme.Muted != updated.Muted {
		t.Fatal("scope copied a stale application palette")
	}
	if owner.Set(updated) || owner.Revision() != 2 {
		t.Fatal("no-op palette update advanced revision")
	}
	testcheck.NoError(t, third.Element().RequestFocus())
	root.Draw(surface.View())
	if gridtest.CellAt(surface, 0, 3).Style.FG != (grid.Color{}) {
		t.Fatal("explicit instance terminal default was treated as absent")
	}
	if gridtest.CellAt(surface, 0, 0).Style.FG != updated.Muted.FG {
		t.Fatal("a component retained an independent live theme copy")
	}
}

func TestScopeInheritsAndOwnsScrimIndependentlyOfStyles(t *testing.T) {
	owner := kit.NewThemeOwner(kit.Dark(kit.Glyphs{}))
	scrim := kit.Scrim{Color: grid.RGBColor(3, 2, 1), Opacity: 0.25}
	parent := owner.Scope().With(kit.ThemeOverride{Scrim: &scrim})
	transparent := kit.Scrim{}
	style := grid.Style{Attr: grid.Bold}
	child := parent.With(kit.ThemeOverride{Scrim: &transparent, Strong: &style})
	sibling := parent.With(kit.ThemeOverride{Strong: &style})
	want := scrim
	scrim, transparent = kit.Scrim{}, want
	owner.Set(kit.Light(kit.Glyphs{}))
	if p := child.Snapshot().Theme; p.Scrim != (kit.Scrim{}) || p.Strong != style || p.Text != kit.Light(kit.Glyphs{}).Text {
		t.Fatal("the local scrim, style and inherited text did not resolve independently")
	}
	if parent.Snapshot().Theme.Scrim != want || sibling.Snapshot().Theme.Scrim != want {
		t.Fatal("editing a token or deriving a sibling changed an inherited scrim")
	}
}

// Every skin used to keep its own glyph set, so changing the application's left the
// ones nobody told drawing the old characters.
func TestAThemeChangeReachesTheGlyphsOfEverySkin(t *testing.T) {
	scenes := scenetest.For(t)
	owner := kit.NewThemeOwner(kit.Dark(kit.Unicode()))
	scope, long := owner.Scope(), strings.Repeat("long ", 10)
	tree := paths()
	kit.Dress(tree, scope)
	field, _ := lineField(long, "", nil)
	kit.Dress(field, scope)
	skins := map[string]any{
		"button": kit.NewButton(kit.ButtonConfig{Behavior: base.ButtonConfig{Label: long}, Scope: scope}),
		"dialog": kit.NewDialog(kit.DialogConfig{Behavior: base.DialogConfig{Initial: true}, Scope: scope}),
		"editor": kit.NewEditor(kit.EditorConfig{Scope: scope, Prompt: kit.Glyphs.Prompt}),
		"field":  field,
		"form":   kit.NewForm(kit.FormConfig{Behavior: base.FormConfig{Fields: []*base.Field{base.NewField(base.FieldConfig{Control: yesOrNo(nil)})}}, Scope: scope}),
		"panel":  kit.NewPanel(kit.PanelConfig{Scope: scope}),
		"picker": kit.NewPicker(kit.PickerConfig[string]{Scope: scope}),
		"table": kit.NewDataTable(kit.DataTableConfig[string]{
			Behavior: base.ListConfig[string]{Items: []string{long}}, Columns: []kit.DataColumn[string]{{Text: strings.TrimSpace}}, Scope: scope,
		}),
		"slider": kit.NewSlider(kit.SliderConfig{Behavior: base.SliderConfig{Maximum: 10}, Scope: scope}),
		"tabs":   kit.NewTabs(kit.TabsConfig{Behavior: base.TabsConfig{Items: []base.Tab{{Title: "one"}}}, Scope: scope}),
		"tree":   tree,
	}
	ascii := func(skin any) bool {
		return !strings.ContainsFunc(strings.Join(scenes.Paint(20, 6, skin), ""), func(r rune) bool { return r > unicode.MaxASCII })
	}
	for name, skin := range skins {
		if ascii(skin) {
			t.Errorf("%s: the fixture draws no Unicode glyph", name)
		}
	}
	woken := map[string]<-chan struct{}{}
	for name, skin := range skins {
		woken[name] = scenes.Mount(skin).Changes()
	}
	owner.Set(kit.Dark(kit.ASCII()))
	for name, skin := range skins {
		select {
		case <-woken[name]:
		default:
			t.Errorf("%s did not ask to be drawn again", name)
		}
		if !ascii(skin) {
			t.Errorf("%s kept a glyph of the earlier theme", name)
		}
	}
}

func TestABranchKeepsItsOwnGlyphsWhileItsColoursFollow(t *testing.T) {
	owner := kit.NewThemeOwner(kit.Dark(kit.Unicode()))
	ascii := kit.ASCII()
	branch := owner.Scope().With(kit.ThemeOverride{Glyphs: &ascii})
	ascii = kit.Glyphs{}
	owner.Set(kit.Light(kit.Unicode()))
	if got := branch.Snapshot().Theme; got != kit.Light(kit.ASCII()) {
		t.Fatal("a branch lost its glyphs or kept the earlier colours")
	}
}

func TestASkinWithoutAScopeDrawsWhatEveryTerminalCan(t *testing.T) {
	scenes := scenetest.For(t)
	rows := scenes.Paint(8, 3, kit.NewPanel(kit.PanelConfig{Frame: kit.Frame{Title: "a"}}))
	gridtest.RequireRows(t, rows, []string{"+-a----+", "|......|", "+------+"})
}

func TestThemeUpdateDuringPaintIsRejectedBeforeVersionOrPaletteChanges(t *testing.T) {
	scenes := scenetest.For(t)

	initial := kit.Dark(kit.Glyphs{})
	owner := kit.NewThemeOwner(initial)
	button := kit.NewButton(kit.ButtonConfig{Behavior: base.ButtonConfig{Label: "save"}, Scope: owner.Scope()})
	button.Element().SetPaint(func(scene.Frame) { owner.Set(kit.Light(kit.Glyphs{})) })
	root := scenes.Mount(button)
	func() {
		defer func() {
			if recover() == nil {
				t.Error("theme changed during Paint")
			}
		}()
		root.Draw(grid.NewSurface(10, 1).View())
	}()
	if owner.Revision() != 1 || owner.Scope().Snapshot().Theme != initial {
		t.Fatal("rejected update partially changed theme")
	}
}

func TestKitButtonUsesOneControllerForKeysPointerAndAX(t *testing.T) {
	scenes := scenetest.For(t)

	calls := 0
	button := kit.NewButton(kit.ButtonConfig{Behavior: base.ButtonConfig{Label: "Save", Activate: func(context.Context) (scene.ActionResult[struct{}], error) {
		calls++
		return scene.ActionResult[struct{}]{State: scene.Applied}, nil
	}}})
	if button.Element() != button.Controller().Element() {
		t.Fatal("skin created a second behaviour identity")
	}
	root := scenes.Mount(button)
	root.Draw(grid.NewSurface(10, 1).View())
	root.Handle(input.Key{Code: input.Enter})
	root.Handle(input.Mouse{Button: input.ButtonLeft, Action: input.MouseDown})
	if calls != 1 {
		t.Fatal("button activated before matching release")
	}
	root.Handle(input.Mouse{Button: input.ButtonLeft, Action: input.MouseUp})
	invocation, err := root.Invoke(context.Background(), button.Element().Target(), scene.ActionActivate, struct{}{})
	if err != nil || invocation.State != scene.Applied || calls != 3 {
		t.Fatalf("calls=%d invocation=%v err=%v", calls, invocation, err)
	}
}

func TestThemePublicationWakesEverySceneDespiteAnInterruptedPredicate(t *testing.T) {
	scenes := scenetest.For(t)

	owner := kit.NewThemeOwner(kit.Dark(kit.Glyphs{}))
	first := kit.NewEditor(kit.EditorConfig{Scope: owner.Scope()})
	second := kit.NewEditor(kit.EditorConfig{Scope: owner.Scope()})
	armed := false
	first.Element().SetFocusable(func() bool {
		if armed {
			armed = false
			panic("theme predicate")
		}
		return true
	})
	a, b := scenes.Mount(first.Element()), scenes.Mount(second.Element())
	defer a.Root.Close()
	defer b.Root.Close()
	wake := b.Changes()
	armed = true
	func() {
		defer func() {
			if recover() != "theme predicate" {
				t.Fatal("unexpected predicate outcome")
			}
		}()
		owner.Set(kit.Light(kit.Glyphs{}))
	}()
	select {
	case <-wake:
	default:
		t.Fatal("a committed theme left a consumer asleep")
	}
}

func TestThemeHandleReassignmentCannotRebindMountedConsumers(t *testing.T) {
	scenes := scenetest.For(t)

	owner := kit.NewThemeOwner(kit.Dark(kit.Glyphs{}))
	branch := owner.Scope()
	descendant := branch.With(kit.ThemeOverride{})
	button := kit.NewButton(kit.ButtonConfig{Behavior: base.ButtonConfig{Label: "one"}, Scope: branch})
	root := scenes.Mount(button)
	other := kit.NewThemeOwner(kit.Light(kit.Glyphs{}))
	*branch = *other.Scope()
	if descendant.Snapshot().Theme != kit.Dark(kit.Glyphs{}) || owner.Scope().Snapshot().Theme != kit.Dark(kit.Glyphs{}) {
		t.Error("a caller-owned handle rewired an existing scope")
	}
	surface := grid.NewSurface(12, 1)
	root.Draw(surface.View())
	if gridtest.CellAt(surface, 0, 0).Style.FG != kit.Dark(kit.Glyphs{}).Muted.FG {
		t.Fatal("button silently changed palette")
	}
	wake := root.Changes()
	next := kit.Dark(kit.Glyphs{})
	next.Muted = grid.Style{FG: grid.RGBColor(2, 3, 4)}
	owner.Set(next)
	select {
	case <-wake:
	default:
		t.Fatal("original owner no longer wakes the consumer")
	}
	root.Draw(surface.View())
	if gridtest.CellAt(surface, 0, 0).Style.FG != next.Muted.FG {
		t.Fatal("invalidation and palette came from different owners")
	}
}

func TestZeroThemeOwnerCanPublishThroughItsScope(t *testing.T) {
	var owner kit.ThemeOwner
	scope := owner.Scope()
	if !owner.Set(kit.Dark(kit.Glyphs{})) || scope.Snapshot().Theme != kit.Dark(kit.Glyphs{}) || scope.Snapshot().Revision != owner.Revision() {
		t.Fatal("theme scope lost the zero owner's publication")
	}
}

func TestLiveSkinRejectsAnUnownedThemeScopeAtConstruction(t *testing.T) {
	defer func() {
		if got := recover(); got != "kit: theme scope has no owner" {
			t.Errorf("constructor outcome = %v, want missing theme owner panic", got)
		}
	}()
	kit.NewTranscript(kit.TranscriptConfig{Scope: &kit.ThemeScope{}})
}
