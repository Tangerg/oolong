package drawtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"strings"
	"testing"
)

// RunPackage also checks that every receiver with a Draw method (including
// Draw variants) or HeightForWidth in the current package has an executable
// case. Use the declared type name, optionally prefixed by a pointer star.
// All non-test Go files in the working directory participate across build tags.
func RunPackage(t *testing.T, cases []Case) {
	t.Helper()
	receivers := drawingReceivers(t)
	for _, tc := range cases {
		name := strings.TrimPrefix(tc.Name, "*")
		methods := receivers[name]
		if !methods.draw {
			t.Errorf("missing draw method or repeated case for %s", tc.Name)
		}
		if methods.measure && tc.Measure == nil {
			t.Errorf("%s.HeightForWidth has no measurement in its case", tc.Name)
		}
		delete(receivers, name)
	}
	for receiver := range receivers {
		t.Errorf("%s has no draw case", receiver)
	}
	Run(t, cases)
}

type methods struct{ draw, measure bool }

func drawingReceivers(t *testing.T) map[string]methods {
	t.Helper()
	files, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	set := token.NewFileSet()
	receivers := make(map[string]methods)
	for _, entry := range files {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(set, name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv == nil {
				continue
			}
			receiver := receiverName(fn.Recv.List[0].Type)
			entry := receivers[receiver]
			switch {
			case strings.HasPrefix(fn.Name.Name, "Draw"):
				entry.draw = true
			case fn.Name.Name == "HeightForWidth":
				entry.measure = true
			default:
				continue
			}
			receivers[receiver] = entry
		}
	}
	return receivers
}

// Both receiver forms and different type parameter names belong to the same type.
func receiverName(expr ast.Expr) string {
	switch e := ast.Unparen(expr).(type) {
	case *ast.StarExpr:
		return receiverName(e.X)
	case *ast.IndexExpr:
		return receiverName(e.X)
	case *ast.IndexListExpr:
		return receiverName(e.X)
	default:
		return types.ExprString(e)
	}
}
