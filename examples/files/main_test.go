package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/kit"
	"github.com/Tangerg/oolong/ui/uitest"
)

// tree is a fixed one, so the test says what it means rather than whatever the
// working directory happened to hold.
func tree() []base.Node[entry] {
	return []base.Node[entry]{
		{
			Item: entry{name: "core", path: "core", dir: true},
			Children: []base.Node[entry]{
				{Item: entry{name: "grid.go", path: "core/grid.go"}},
			},
		},
		{Item: entry{name: "README.md", path: "README.md"}},
	}
}

func TestTheKeyboardMovesBetweenPanesAndTheBranchesOpen(t *testing.T) {
	host := uitest.New(t, uitest.Config{Width: 70, Height: 14})
	done := make(chan error, 1)
	go func() {
		app := program.ScreenConfig{Host: host, Build: func(runtime *program.Runtime) (scene.Element, error) {
			return newBrowser(runtime, tree()).Element(), nil
		}}
		done <- app.Run(t.Context())
	}()

	host.Shows(t, "core")
	host.Shows(t, "README.md")
	host.Shows(t, "is a directory")

	host.Press(input.Right)
	host.Shows(t, "grid.go")

	// The keyboard moves to the other pane, where the arrows scroll rather than
	// select: the container decides which pane an event is for, and neither pane
	// knows about the other.
	host.Press(input.Tab)
	host.Press(input.Down)
	host.Shows(t, "tab focus next")

	host.Type("q")
	if err := <-done; err != nil {
		t.Fatalf("the program ended with %v", err)
	}
}

func TestDirectoryReadErrorsReachTheRootAndPreview(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	nodes, err := read(missing, 1)
	if len(nodes) != 0 || !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing root returned %d selectable entries and error %v", len(nodes), err)
	}
	browser := newBrowser(new(program.Runtime), []base.Node[entry]{{Item: entry{path: missing, dir: true, scanErr: err}}})
	browser.show()
	lines := browser.preview.Lines()
	if len(lines) != 1 || lines[0].String() != err.Error() {
		t.Fatal("directory preview lost its scan error")
	}
}

func TestMissingFileIsAWorkerFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gone")
	lines, err := readPreview(t.Context(), path, kit.Theme{})
	if !errors.Is(err, os.ErrNotExist) || len(lines) != 0 {
		t.Fatalf("preview worker returned %v, %v", lines, err)
	}
}

func TestBrowserShowsTheReadFailureAndLoadsTheNextSelection(t *testing.T) {
	t.Chdir(t.TempDir())
	const missing, good = "gone", "next"
	_, statErr := os.Stat(missing)
	pathErr, ok := errors.AsType[*os.PathError](statErr)
	if !ok {
		t.Fatal(statErr)
	}
	if err := os.WriteFile(good, []byte("next selection loaded"), 0o600); err != nil {
		t.Fatal(err)
	}
	host := uitest.New(t, uitest.Config{Width: 160, Height: 14})
	done := make(chan error, 1)
	go func() {
		app := program.ScreenConfig{Host: host, Build: func(runtime *program.Runtime) (scene.Element, error) {
			root := newBrowser(runtime, []base.Node[entry]{
				{Item: entry{name: "gone", path: missing}}, {Item: entry{name: "next", path: good}},
			})
			return root.Element(), nil
		}}
		done <- app.Run(t.Context())
	}()
	host.Shows(t, pathErr.Err.Error())
	host.Press(input.Down)
	host.Shows(t, "next selection loaded")
	host.Type("q")
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestPreviewDoesNotFollowASelectedLink(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "target")
	const contents = "only visible when the target is selected"
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(path, link); err != nil {
		t.Skipf("cannot create a symbolic link on this host: %v", err)
	}
	lines, err := readPreview(t.Context(), link, kit.Theme{})
	if err == nil || len(lines) != 0 {
		t.Fatalf("preview followed the selected link: %v", lines)
	}
}

func TestPreviewShowsPhysicalFileLines(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes")
	if err := os.WriteFile(path, []byte("one\rtwo\r\nthree\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	lines, err := readPreview(t.Context(), path, kit.Theme{})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"one", "two", "three", ""}
	if len(lines) != len(want) {
		t.Fatalf("preview = %q, want %q", lines, want)
	}
	for i, row := range lines {
		if row.String() != want[i] {
			t.Errorf("preview row %d = %q, want %q", i, row, want[i])
		}
	}
}
