package kit_test

import (
	"cmp"
	"context"
	"errors"
	"image"
	"math"
	"slices"
	"strconv"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/gridtest"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
	"github.com/Tangerg/oolong/ui/kit"
)

type fileRow struct {
	name string
	size int
}

// files is a table whose name and size can be sorted by and whose note cannot.
func files(items ...fileRow) *kit.DataTable[fileRow] {
	return kit.NewDataTable(kit.DataTableConfig[fileRow]{
		Behavior: base.ListConfig[fileRow]{Items: items},
		Scope:    kit.Dark(kit.ASCII()).Scope(),
		Columns: []kit.DataColumn[fileRow]{
			{Title: "name", Text: func(f fileRow) string { return f.name }, Compare: func(a, b fileRow) int { return cmp.Compare(a.name, b.name) }},
			{
				Title: "size", Align: layout.End, Size: layout.Measured(0, 0),
				Text:    func(f fileRow) string { return strconv.Itoa(f.size) },
				Compare: func(a, b fileRow) int { return cmp.Compare(a.size, b.size) },
			},
			{Title: "note", Size: layout.Fixed(4)},
		},
	})
}

func TestAPressOnATitleSortsByTheColumnUnderIt(t *testing.T) {
	scenes := scenetest.For(t)
	table := files(fileRow{"b", 10}, fileRow{"a", 200}, fileRow{"c", 3})
	press := func(x int) {
		t.Helper()
		scenes.Mount(table).Handle(input.Mouse{Pos: image.Pt(x, 0), Action: input.MouseDown, Button: input.ButtonLeft})
	}
	gridtest.RequireRows(t, scenes.Paint(16, 4, table), []string{
		"name...size.note", "b........10.....", "a.......200.....", "c.........3.....",
	})
	scenes.Mount(table).Handle(input.Mouse{Pos: image.Pt(1, 0), Action: input.MouseDown, Button: input.ButtonRight})
	if _, sorted := table.Controller().Sorted(); sorted {
		t.Fatal("the right button sorted")
	}
	press(1)
	gridtest.RequireRows(t, scenes.Paint(16, 4, table), []string{
		"name^..size.note", "a.......200.....", "b........10.....", "c.........3.....",
	})
	// The mark widens a fitted column, and the next press counts from what is shown.
	press(9)
	gridtest.RequireRows(t, scenes.Paint(16, 4, table), []string{
		"name..size^.note", "c.........3.....", "b........10.....", "a.......200.....",
	})
	press(6)
	gridtest.RequireRows(t, scenes.Paint(16, 4, table), []string{
		"name..sizev.note", "a.......200.....", "b........10.....", "c.........3.....",
	})
	// Neither the gap nor a column without an order answers.
	press(5)
	press(13)
	if order, _ := table.Controller().Sorted(); order != (base.SortOrder{Column: 1, Descending: true}) {
		t.Fatalf("a press beside the sortable titles sorted by %+v", order)
	}
}

func TestTheTitlesStayWhileTheRowsScroll(t *testing.T) {
	scenes := scenetest.For(t)
	table := files(fileRow{"a", 1}, fileRow{"b", 2}, fileRow{"c", 3})
	if height := table.HeightForWidth(16); height != 4 || table.Element().Measure(layout.Down, 16) != height {
		t.Fatalf("three rows under their titles measure %d", height)
	}
	scenes.Paint(16, 3, table)
	table.Controller().Select(2)
	gridtest.RequireRows(t, scenes.Paint(16, 3, table), []string{"name...size.note", "b.........2.....", "c.........3....."})
	scenes.Mount(table).Handle(input.Mouse{Pos: image.Pt(1, 1), Action: input.MouseDown, Button: input.ButtonLeft})
	if at := table.Controller().Selected(); at != 1 {
		t.Fatalf("a press on the first row shown selected %d", at)
	}
}

func TestOneFrameMeasuresEachCellOnce(t *testing.T) {
	scenes := scenetest.For(t)
	measured := 0
	table := kit.NewDataTable(kit.DataTableConfig[int]{
		Behavior: base.ListConfig[int]{Items: make([]int, 100)},
		Columns: []kit.DataColumn[int]{{Title: "n", Size: layout.Measured(0, 0), Cell: func(int, kit.Theme) kit.Cell {
			measured++
			return kit.Cell{Preferred: 1}
		}}},
	})
	// Two of the hundred rows are drawn as well.
	if scenes.Paint(8, 3, table); measured != 102 {
		t.Fatalf("a frame asked for %d cells, want each once for its width and once more where it is drawn", measured)
	}
}

func TestATableWithoutTitlesListsSettings(t *testing.T) {
	scenes := scenetest.For(t)
	problem := errors.New("save failed")
	values, outcome := map[string]string{"theme": "dark", "wrap": "on"}, error(nil)
	settings := kit.NewDataTable(kit.DataTableConfig[string]{
		Behavior: base.ListConfig[string]{
			Items: []string{"theme", "wrap"}, Keys: base.DefaultSettingsKeys(), Actions: base.DefaultSettingsActions(),
			Act: func(_ context.Context, name string, action keymap.Action) (scene.ActionState, error) {
				if action != base.Increase {
					return scene.Unchanged, scene.ErrUnavailable
				}
				values[name] = "off"
				return scene.Applied, outcome
			},
		},
		Columns: []kit.DataColumn[string]{
			{Text: func(name string) string { return name }},
			{Align: layout.End, Size: layout.Measured(0, 0), Text: func(name string) string { return values[name] }},
		},
	})
	gridtest.RequireRows(t, scenes.Paint(16, 2, settings), []string{"theme.......dark", "wrap..........on"})
	root := scenes.Mount(settings)
	root.Handle(input.Key{Code: input.Down})
	scenes.Paint(16, 2, settings)
	outcome = problem
	if !root.Handle(input.Key{Code: input.Right}) || settings.HeightForWidth(16) != 3 {
		t.Fatalf("a failed change measures %d rows, want one more to say so", settings.HeightForWidth(16))
	}
	gridtest.RequireRows(t, scenes.Paint(16, 3, settings), []string{"theme.......dark", "wrap.........off", "save failed....."})

	// Automation makes the adjustments the keys make and finds no order to ask for.
	observed, err := root.Observe(scene.Query{Root: settings.Controller().Element().Target()})
	testcheck.NoError(t, err)
	offers := func(id scene.ActionID) bool {
		return slices.ContainsFunc(observed.Nodes[0].Actions, func(offered scene.ActionDescription) bool { return offered.ID == id })
	}
	if !offers(scene.ActionIncrement) || !offers(scene.ActionDecrement) || offers(base.ActionSort) || offers(base.ActionClearSort) {
		t.Fatalf("offered %+v", observed.Nodes[0].Actions)
	}
}

func TestADataTableRefusesWhatItWouldNotUse(t *testing.T) {
	for name, behavior := range map[string]base.ListConfig[int]{
		"row":  {Row: func(base.RowView, base.Row[int]) {}},
		"look": {Look: base.Look{}},
		"sort": {SortColumns: []func(a, b int) int{cmp.Compare[int]}},
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("the configuration was accepted and ignored")
				}
			}()
			kit.NewDataTable(kit.DataTableConfig[int]{Behavior: behavior})
		})
	}
	expectLayoutConfigPanic(t, layout.ErrInvalidAlign, func() {
		kit.NewDataTable(kit.DataTableConfig[int]{Columns: []kit.DataColumn[int]{{Align: layout.Align(math.MaxUint8)}}})
	})
}

func TestATableRowKeepsItsSelectionUnderEveryCell(t *testing.T) {
	theme := kit.Dark(kit.ASCII())
	table := files(fileRow{"a", 1})
	surface := grid.NewSurface(16, 2)
	scenetest.For(t).Mount(table).Draw(surface.View())
	for x := range 16 {
		if got := gridtest.CellAt(surface, x, 1).Style.BG; got != theme.Selection.BG {
			t.Fatalf("column %d of the selected row has background %+v", x, got)
		}
	}
}
