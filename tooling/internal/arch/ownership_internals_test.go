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

// go vet decides which types must not be copied, and the documentation has to agree with
// it.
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
		t.Fatalf("filepath.EvalSymlinks: %v", pathErr)
	}
	temp := t.TempDir()
	probeFile := filepath.Join(temp, "assignments.go")
	var contracts []copyContract
	replacements := make(map[string]string)
	packages := make(map[string]bool)
	walk(t, root, func(dir, path string) {
		source, err := readRepositoryFile(path)
		if err != nil {
			t.Fatalf("readRepositoryFile: %v", err)
		}
		set := token.NewFileSet()
		file, err := parser.ParseFile(set, path, source, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("parser.ParseFile: %v", err)
		}
		start := len(contracts)
		// The generated names must not collide with those of the file.
		probe := copyProbe{file: probeFile, prefix: "_oolongCopy", source: source, set: set}
		for bytes.Contains(source, []byte(probe.prefix)) {
			probe.prefix += "_"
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
				probe.write(&additions, spec, len(contracts))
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
		t.Fatalf("json.Marshal: %v", err)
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
				t.Fatalf("cmd.Output: %v", err)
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

// copyProbe makes copies of the types that one source file declares. In the output of vet
// they stand in file, and prefix begins every generated name.
type copyProbe struct {
	file, prefix string
	source       []byte
	set          *token.FileSet
}

// write adds a function that copies a value of the type. The type is a constraint there, so
// that interfaces with a type set work too. The line directive makes id the line of the copy.
func (p copyProbe) write(out *strings.Builder, spec *ast.TypeSpec, id int) {
	out.WriteString("\nfunc _[")
	var names []string
	if fields := spec.TypeParams; fields != nil {
		for _, field := range fields.List {
			constraint := p.source[p.set.Position(field.Type.Pos()).Offset:p.set.Position(field.Type.End()).Offset]
			for _, ident := range field.Names {
				name := ident.Name
				if name == "_" {
					name = p.prefix + strconv.Itoa(len(names))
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
	fmt.Fprintf(out, "%[1]sType %[2]s%[3]s](%[1]sValue *%[1]sType) {\n//line %[4]s:%[5]d:1\n_ = *%[1]sValue\n}\n", p.prefix, spec.Name.Name, args, p.file, id)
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
			t.Fatalf("json.UnmarshalDecode: %v", err)
		}
		for _, pkg := range packages {
			for _, diagnostic := range pkg.Copylocks {
				if rest, ok := strings.CutPrefix(diagnostic.Posn, probeFile+":"); ok {
					line, _, _ := strings.Cut(rest, ":")
					id, err := strconv.Atoi(line)
					if err != nil {
						t.Fatalf("strconv.Atoi: %v", err)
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
		t.Fatalf("copy contract problems = %v, want Guard, Nested and FalsePromise", problems)
	}
}
