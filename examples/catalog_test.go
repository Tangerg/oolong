package examples_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCatalogCoversEveryCommand(t *testing.T) {
	catalogs := make(map[string]string)
	for _, path := range []string{"../docs/guides/examples.md", "../docs/zh/guides/examples.md"} {
		// Paths are fixed repository documentation owned by this test.
		//nolint:gosec // G304: the test deliberately audits repository-owned files.
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		catalogs[path] = string(body)
	}

	// Go decides what is a command; a file name is only this repository's convention.
	listed, err := exec.CommandContext(t.Context(), "go", "list", "-f", `{{if eq .Name "main"}}{{.Dir}}|{{.Doc}}{{end}}`, "./...").Output()
	if err != nil {
		t.Fatal(err)
	}
	here, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	commands := 0
	for line := range strings.Lines(strings.TrimSpace(string(listed))) {
		dir, doc, _ := strings.Cut(strings.TrimSpace(line), "|")
		name, err := filepath.Rel(here, dir)
		if err != nil {
			t.Fatal(err)
		}
		name = filepath.ToSlash(name)
		commands++
		for _, file := range []string{"main.go", "main_test.go"} {
			if _, err := os.Stat(filepath.Join(dir, file)); err != nil {
				t.Errorf("command %s has no %s", name, file)
			}
		}
		entry := "| `" + name + "` | "
		link := "https://github.com/Tangerg/oolong/tree/main/examples/" + name + ")"
		for path, catalog := range catalogs {
			if n := strings.Count(catalog, entry); n != 1 {
				t.Errorf("%s contains %d entries for %s, want one", path, n, name)
			}
			for line := range strings.SplitSeq(catalog, "\n") {
				if strings.HasPrefix(line, entry) && (!strings.Contains(line, link) || !strings.Contains(line, "`go run ./examples/"+name+"`")) {
					t.Errorf("%s catalog entry for %s lacks its source link or run command", path, name)
				}
			}
		}
		if !strings.HasPrefix(doc, "Command "+name+" ") {
			t.Errorf("command %s must begin with a Command %s package comment", name, name)
		}
	}
	if commands == 0 {
		t.Fatal("no example commands found, so the catalog test proves nothing")
	}
}
