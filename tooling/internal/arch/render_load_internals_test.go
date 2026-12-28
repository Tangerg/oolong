package arch

import (
	"context"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"testing"

	"golang.org/x/tools/go/packages"
)

func loadRenderPackage(t *testing.T, directory, packageKey string) renderPackageModel {
	t.Helper()
	model, err := readRenderPackage(t.Context(), directory, packageKey)
	if err != nil {
		t.Fatal(err)
	}
	return model
}

func readRenderPackage(ctx context.Context, directory, packageKey string) (renderPackageModel, error) {
	pkgs, err := packages.Load(&packages.Config{Context: ctx, Dir: directory, Mode: packages.LoadSyntax}, ".")
	if err != nil {
		return renderPackageModel{}, fmt.Errorf("load rendering package in %s: %w", directory, err)
	}
	if len(pkgs) != 1 {
		return renderPackageModel{}, fmt.Errorf("rendering package query in %s returned %d packages", directory, len(pkgs))
	}
	pkg := pkgs[0]
	for dependency := range packages.Postorder(pkgs) {
		if len(dependency.Errors) != 0 {
			return renderPackageModel{}, fmt.Errorf("load rendering package in %s: %w", directory, dependency.Errors[0])
		}
	}
	if pkg.IllTyped || len(pkg.Syntax) == 0 {
		return renderPackageModel{}, fmt.Errorf("rendering package %s has no complete type-checked source", pkg.ID)
	}
	return newRenderModel(pkg.Fset, pkg.Syntax, pkg.Types, pkg.TypesInfo, packageKey), nil
}

func checkRenderSource(set *token.FileSet, file *ast.File, imports types.Importer) (renderPackageModel, error) {
	files := []*ast.File{file}
	config := types.Config{Importer: imports}
	info := &types.Info{
		Defs:       make(map[*ast.Ident]types.Object),
		Uses:       make(map[*ast.Ident]types.Object),
		Types:      make(map[ast.Expr]types.TypeAndValue),
		Selections: make(map[*ast.SelectorExpr]*types.Selection),
	}
	checked, err := config.Check("sample", set, files, info)
	if err != nil {
		return renderPackageModel{}, fmt.Errorf("type-check rendering fixture: %w", err)
	}
	return newRenderModel(set, files, checked, info, "sample"), nil
}

func renderModelFromSource(t *testing.T, source string) renderPackageModel {
	t.Helper()
	set := token.NewFileSet()
	file, err := parser.ParseFile(set, "sample.go", source, parser.SkipObjectResolution)
	if err != nil {
		t.Fatalf("parser.ParseFile: %v", err)
	}
	model, err := checkRenderSource(set, file, importer.Default())
	if err != nil {
		t.Fatalf("checkRenderSource: %v", err)
	}
	return model
}
