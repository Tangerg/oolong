// Package puritytest checks that drawing and measuring leave a component's meaning
// unchanged and repeat exactly. Each package supplies its cases and the meaning it
// protects; this package discovers which declared entry points need a case.
package puritytest

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
)

// Case exercises one receiver. Presentation snapshots and layout caches stay out
// of State: they describe the frame just built, while State says what the
// component means.
type Case struct {
	// Receiver spells the declaring type as a method receiver does, "*Editor" or "Table".
	Receiver      string
	Width, Height int
	Draw          func(grid.View)
	// Measure exercises HeightForWidth, which a receiver declaring it requires.
	Measure func(int) int
	State   func() any
}

// Widget mounts widget and measures it through HeightForWidth when it has one.
func Widget(scenes *scenetest.Scope, receiver string, widget any, state func() any) Case {
	root := scenes.Mount(widget)
	var measure func(int) int
	if sized, ok := widget.(interface{ HeightForWidth(width int) int }); ok {
		measure = sized.HeightForWidth
	}
	return Case{Receiver: receiver, Width: 24, Height: 6, Draw: root.Draw, Measure: measure, State: state}
}

// Run requires a case for every Draw* and HeightForWidth method declared in the
// package under test, then measures and draws each case twice from one state.
func Run(t *testing.T, cases []Case) {
	t.Helper()
	requireCoverage(t, cases)
	for _, tc := range cases {
		t.Run(strings.TrimPrefix(tc.Receiver, "*"), func(t *testing.T) { tc.check(t) })
	}
}

func (tc Case) check(t *testing.T) {
	t.Helper()
	var before any
	if tc.State != nil {
		before = tc.State()
	}
	unchanged := func(phase string) {
		t.Helper()
		if tc.State == nil {
			return
		}
		if after := tc.State(); !reflect.DeepEqual(after, before) {
			t.Fatalf("%s changed semantic state\n before: %#v\n  after: %#v", phase, before, after)
		}
	}
	if tc.Measure != nil {
		first := tc.Measure(tc.Width)
		unchanged("first HeightForWidth")
		if second := tc.Measure(tc.Width); second != first {
			t.Fatalf("two HeightForWidth calls from the same state returned %d and %d", first, second)
		}
		unchanged("second HeightForWidth")
	}
	first := capture(t, tc.Width, tc.Height, tc.Draw)
	unchanged("first Draw")
	second := capture(t, tc.Width, tc.Height, tc.Draw)
	unchanged("second Draw")
	if first != second {
		t.Fatal("two Draw calls from the same state produced different frames")
	}
}

type frame struct {
	bytes  string
	cursor grid.Cursor
}

func capture(t *testing.T, width, height int, draw func(grid.View)) frame {
	t.Helper()
	screen := grid.NewScreen(width, height)
	draw(screen.Frame())
	var output bytes.Buffer
	if err := screen.Flush(&output); err != nil {
		t.Fatalf("flush captured frame: %v", err)
	}
	return frame{bytes: output.String(), cursor: screen.Cursor()}
}

func requireCoverage(t *testing.T, cases []Case) {
	t.Helper()
	drawn, measured := declaredEntryPoints(t)
	drawCases, measureCases := map[string]bool{}, map[string]bool{}
	for _, tc := range cases {
		if drawCases[tc.Receiver] {
			t.Fatalf("receiver %s has two purity cases", tc.Receiver)
		}
		drawCases[tc.Receiver] = true
		measureCases[tc.Receiver] = tc.Measure != nil
		if !drawn[tc.Receiver] && !measured[tc.Receiver] {
			t.Errorf("purity case %s has no production Draw or HeightForWidth entry point", tc.Receiver)
		}
	}
	for receiver := range drawn {
		if !drawCases[receiver] {
			t.Errorf("Draw entry point of %s has no purity case", receiver)
		}
	}
	for receiver := range measured {
		if !measureCases[receiver] {
			t.Errorf("%s.HeightForWidth has no purity case that measures it", receiver)
		}
	}
}

func declaredEntryPoints(t *testing.T) (drawn, measured map[string]bool) {
	t.Helper()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	drawn, measured = map[string]bool{}, map[string]bool{}
	files := token.NewFileSet()
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		file, err := parser.ParseFile(files, entry.Name(), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, declaration := range file.Decls {
			fn, ok := declaration.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || len(fn.Recv.List) != 1 {
				continue
			}
			receiver := receiverName(fn.Recv.List[0].Type)
			switch {
			case strings.HasPrefix(fn.Name.Name, "Draw"):
				drawn[receiver] = true
			case fn.Name.Name == "HeightForWidth":
				measured[receiver] = true
			}
		}
	}
	return drawn, measured
}

func receiverName(expression ast.Expr) string {
	switch expression := expression.(type) {
	case *ast.StarExpr:
		return "*" + receiverName(expression.X)
	case *ast.IndexExpr:
		return receiverName(expression.X)
	case *ast.IndexListExpr:
		return receiverName(expression.X)
	case *ast.Ident:
		return expression.Name
	default:
		return "<unknown>"
	}
}
