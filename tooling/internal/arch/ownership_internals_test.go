package arch

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

type copyContract struct {
	name       string
	position   token.Position
	documented bool
}

// Vet decides whether an assignment copies a lock, including locks acquired
// through another package, a type alias or a generic instantiation. The only
// repository-specific rule is that this fact and the public documentation agree.
func TestNonCopyableOwnersStateAndEnforceTheirContract(t *testing.T) {
	root := repoRoot(t)
	for _, problem := range copyContractProblems(t, root, filepath.Join(root, "go.work"), runtimeHostSystems[:]) {
		t.Error(problem)
	}
}

func copyContractProblems(t *testing.T, root, workspace string, systems []string) []string {
	t.Helper()
	root, pathErr := filepath.EvalSymlinks(root)
	if pathErr != nil {
		t.Fatal(pathErr)
	}
	temp := t.TempDir()
	probeFile := filepath.Join(temp, "assignments.go")
	var contracts []copyContract
	replacements := make(map[string]string)
	packages := make(map[string]bool)
	walk(t, root, func(dir, path string) {
		source, err := readRepositoryFile(path)
		if err != nil {
			t.Fatal(err)
		}
		set := token.NewFileSet()
		file, err := parser.ParseFile(set, path, source, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		start := len(contracts)
		// Generated names must not shadow constraints or type parameters in this file.
		prefix := "_oolongCopy"
		for bytes.Contains(source, []byte(prefix)) {
			prefix += "_"
		}
		var additions strings.Builder
		for _, decl := range file.Decls {
			group, ok := decl.(*ast.GenDecl)
			if !ok || group.Tok != token.TYPE {
				continue
			}
			for _, raw := range group.Specs {
				spec := raw.(*ast.TypeSpec)
				doc := spec.Doc
				if doc == nil && len(group.Specs) == 1 {
					doc = group.Doc
				}
				documented := strings.Contains(strings.ToLower(strings.Join(strings.Fields(doc.Text()), " ")), "must not be copied")
				if !documented && !spec.Name.IsExported() {
					continue
				}
				contracts = append(contracts, copyContract{spec.Name.Name, set.Position(spec.Name.Pos()), documented})
				writeCopyProbe(&additions, spec, source, set, probeFile, prefix, len(contracts))
			}
		}
		if start != len(contracts) {
			packages["./"+filepath.ToSlash(filepath.Join(dir, "..."))] = true
			backing := filepath.Join(temp, strconv.Itoa(start)+".go")
			writeCopyFile(t, backing, append(source, additions.String()...))
			replacements[path] = backing
		}
	})
	overlay := filepath.Join(temp, "overlay.json")
	data, err := json.Marshal(struct{ Replace map[string]string }{replacements})
	if err != nil {
		t.Fatal(err)
	}
	writeCopyFile(t, overlay, data)
	patterns := slices.Sorted(maps.Keys(packages))
	covered := make(map[string]bool)
	var problems []string
	for _, system := range systems {
		run := func(args ...string) []byte {
			t.Helper()
			//nolint:gosec // Fixed Go commands inspect module files in this checkout or the test's temporary fixture.
			cmd := exec.CommandContext(t.Context(), "go", append(args, patterns...)...)
			cmd.Dir = root
			cmd.Env = append(os.Environ(), "GOWORK="+workspace, "GOOS="+system, "GOARCH=amd64", "CGO_ENABLED=0")
			out, err := cmd.Output()
			if err != nil {
				if exit, ok := errors.AsType[*exec.ExitError](err); ok {
					t.Fatalf("%s %v: %v\n%s", system, args, err, exit.Stderr)
				}
				t.Fatal(err)
			}
			return out
		}
		files := make(map[string]bool)
		for file := range strings.Lines(string(run("list", "-f", `{{range .GoFiles}}{{$.Dir}}/{{.}}{{"\n"}}{{end}}{{range .CgoFiles}}{{$.Dir}}/{{.}}{{"\n"}}{{end}}`))) {
			path := filepath.Clean(strings.TrimRight(file, "\r\n"))
			files[path], covered[path] = true, true
		}
		locked := copyDiagnostics(t, run("vet", "-json", "-copylocks", "-overlay="+overlay), probeFile)
		for id, contract := range contracts {
			if files[contract.position.Filename] && contract.documented != locked[id+1] {
				problems = append(problems, fmt.Sprintf("%s %s: %s documents non-copyable=%t, go vet detects copy=%t", system, contract.position, contract.name, contract.documented, locked[id+1]))
			}
		}
	}
	for path := range replacements {
		if !covered[path] {
			problems = append(problems, "no checked build target includes "+path)
		}
	}
	slices.Sort(problems)
	return problems
}

// Reuse the declaration's parameter constraints and imports. The last parameter
// permits even type-set interfaces to appear in a probe. Line directives identify
// each assignment without parsing vet's prose or changing a tracked source file.
func writeCopyProbe(out *strings.Builder, spec *ast.TypeSpec, source []byte, set *token.FileSet, probeFile, prefix string, id int) {
	out.WriteString("\nfunc _[")
	var names []string
	if fields := spec.TypeParams; fields != nil {
		for _, field := range fields.List {
			constraint := source[set.Position(field.Type.Pos()).Offset:set.Position(field.Type.End()).Offset]
			for _, ident := range field.Names {
				name := ident.Name
				if name == "_" {
					name = prefix + strconv.Itoa(len(names))
				}
				fmt.Fprintf(out, "%s %s, ", name, constraint)
				names = append(names, name)
			}
		}
	}
	args := ""
	if len(names) > 0 {
		args = "[" + strings.Join(names, ", ") + "]"
	}
	fmt.Fprintf(out, "%sType %s%s](%sValue *%sType) {\n//line %s:%d:1\n_ = *%sValue\n}\n", prefix, spec.Name.Name, args, prefix, prefix, probeFile, id, prefix)
}

func copyDiagnostics(t *testing.T, data []byte, probeFile string) map[int]bool {
	t.Helper()
	locked := make(map[int]bool)
	decoder := jsontext.NewDecoder(bytes.NewReader(data))
	for {
		var packages map[string]struct {
			Copylocks []struct {
				Posn string `json:"posn"`
			} `json:"copylocks"`
		}
		if err := json.UnmarshalDecode(decoder, &packages); err != nil {
			if errors.Is(err, io.EOF) {
				return locked
			}
			t.Fatal(err)
		}
		for _, pkg := range packages {
			for _, diagnostic := range pkg.Copylocks {
				if rest, ok := strings.CutPrefix(diagnostic.Posn, probeFile+":"); ok {
					line, _, _ := strings.Cut(rest, ":")
					id, err := strconv.Atoi(line)
					if err != nil {
						t.Fatal(err)
					}
					locked[id] = true
				}
			}
		}
	}
}

func writeCopyFile(t *testing.T, path string, data []byte) {
	t.Helper()
	//nolint:gosec // Every destination is generated under this test's private temporary directory.
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestCopyContractsFollowTheCompiledValue(t *testing.T) {
	root := t.TempDir()
	writeCopyFile(t, filepath.Join(root, "go.mod"), []byte("module example.com/owners\n\ngo 1.27.0\n"))
	writeCopyFile(t, filepath.Join(root, "owner.go"), []byte(`package owners
import "sync"
type box[T any] struct { value T }
type Guard = box[sync.Mutex]
type Nested struct { guard [2]Guard }
type Borrow struct { guard *Guard }
// FalsePromise must not be copied.
type FalsePromise struct { mu *sync.Mutex }
// Owner must not be copied.
type Owner[T comparable] struct { value T; guard Guard }
type Constraint interface{ ~string }
type Pair[_ any, _oolongCopy any,] struct { value _oolongCopy }
`))
	problems := copyContractProblems(t, root, "off", []string{"linux"})
	if len(problems) != 3 || !strings.Contains(problems[0], "Guard documents") ||
		!strings.Contains(problems[1], "Nested documents") || !strings.Contains(problems[2], "FalsePromise documents") {
		t.Fatalf("unexpected ownership diagnostics: %v", problems)
	}
}
