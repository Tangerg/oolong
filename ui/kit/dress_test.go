package kit_test

import (
	"errors"
	"path"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/gridtest"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
	"github.com/Tangerg/oolong/ui/kit"
)

func paths() *base.Tree[string] {
	return base.NewTree(base.TreeConfig[string]{
		Items: []string{"core", "core/grid", "README"}, Text: path.Base,
		Depth: func(item string) int { return strings.Count(item, "/") },
	})
}

func TestADressedControlFollowsItsTheme(t *testing.T) {
	scenes := scenetest.For(t)
	theme := kit.Dark(kit.ASCII())
	owner := kit.NewThemeOwner(theme)
	tree := paths()
	kit.Dress(tree, owner.Scope())
	tree.Open(0)
	root := scenes.Mount(tree)
	surface := grid.NewSurface(12, 3)
	root.Draw(surface.View())
	if cell := gridtest.CellAt(surface, 2, 0); cell.Content() != "c" || cell.Style.BG != theme.Selection.BG {
		t.Fatalf("the selected row starts with %+v, want the theme's selection", cell)
	}
	gridtest.RequireRows(t, scenes.Paint(12, 3, tree), []string{"-.core......", "....grid....", "..README...."})

	changed := root.Changes()
	owner.Set(kit.Dark(kit.Unicode()))
	select {
	case <-changed:
	default:
		t.Fatal("a theme change did not wake the scene of a dressed control")
	}
	gridtest.RequireRows(t, scenes.Paint(12, 1, tree), []string{kit.Unicode().Expanded + ".core......"})
}

func TestADressedControlsOwnRowReceivesTheTheme(t *testing.T) {
	scenes := scenetest.For(t)
	theme := kit.Dark(kit.ASCII())
	var look base.Look
	list := base.NewList(base.ListConfig[int]{Items: []int{1}, Row: func(view base.RowView, _ base.Row[int]) { look = view.Look }})
	kit.Dress(list, theme.Scope())
	scenes.Paint(8, 1, list)
	if look != theme.Look() {
		t.Fatalf("the row was painted with %+v, want the theme's look", look)
	}
}

func TestAControlCanBeDressedWhileItIsShown(t *testing.T) {
	scenes := scenetest.For(t)
	tree := paths()
	root := scenes.Mount(tree)
	gridtest.RequireRows(t, scenes.Paint(12, 1, tree), []string{"core........"})
	changed := root.Changes()
	kit.Dress(tree, kit.Dark(kit.ASCII()).Scope())
	select {
	case <-changed:
	default:
		t.Fatal("a control dressed on screen kept its earlier look")
	}
	gridtest.RequireRows(t, scenes.Paint(12, 1, tree), []string{"+.core......"})
}

func TestDressRefusesAScopeWithoutAnOwner(t *testing.T) {
	list := base.NewList(base.ListConfig[int]{})
	defer func() {
		if got := recover(); got != "kit: theme scope has no owner" || list.LookSource() != nil {
			t.Fatalf("outcome = %v, look source = %v", got, list.LookSource())
		}
	}()
	kit.Dress(list, &kit.ThemeScope{})
}

func TestADressedControlRefusesAThemeWhileItIsDrawn(t *testing.T) {
	owner := kit.NewThemeOwner(kit.Dark(kit.ASCII()))
	list := base.NewList(base.ListConfig[int]{Items: []int{1}, Row: func(base.RowView, base.Row[int]) { owner.Set(kit.Light(kit.ASCII())) }})
	kit.Dress(list, owner.Scope())
	root := scenetest.For(t).Mount(list)
	defer func() {
		if err, _ := recover().(error); !errors.Is(err, scene.ErrBusy) {
			t.Fatalf("a theme set while its rows are drawn = %v", err)
		}
	}()
	root.Draw(grid.NewSurface(8, 1).View())
}
