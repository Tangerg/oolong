// Command files previews the selected file while it is still being read elsewhere. Only
// the latest selection has a preview: moving on ends the read before it.
package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Tangerg/oolong/examples/internal/regularfile"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/term"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

const (
	directoryScanDepth               = 2
	maxPreviewBytes                  = 64 << 10
	maxPreviewRows                   = 200
	quitBrowser        keymap.Action = "quit"
)

func main() {
	root := "."
	if len(os.Args) > 1 {
		root = os.Args[1]
	}
	app := program.ScreenConfig{Terminal: term.Features{Probe: true, Mouse: true}, Build: func(runtime *program.Runtime) (scene.Element, error) {
		entries, readErr := read(root, 0)
		if readErr != nil {
			return scene.Element{}, readErr
		}
		return newBrowser(runtime, entries).Element(), nil
	}}
	if err := app.Run(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, "files:", err)
		os.Exit(1)
	}
}

// entry is something in a directory, depth directories below the one being browsed.
type entry struct {
	name    string
	path    string
	depth   int
	dir     bool
	scanErr error
}

// content is what reading a file came to.
type content struct {
	lines []text.Line
	err   error
}

// The tree owns the selection, and the lookup which selected file is being read.
type browser struct {
	runtime *program.Runtime
	theme   kit.Theme

	tree      *base.Tree[entry]
	reading   *base.Lookup[string, content]
	preview   *kit.Paragraph
	window    *base.Viewport
	treeBox   *kit.Panel
	viewBox   *kit.Panel
	body      *scene.Group
	shortcuts *base.Shortcuts
}

func newBrowser(runtime *program.Runtime, entries []entry) *browser {
	theme := kit.Suited(runtime.Environment().Ground(), runtime.Environment().Locale())
	b := &browser{
		runtime: runtime,
		theme:   theme,
		preview: &kit.Paragraph{},
	}
	b.tree = base.NewTree(base.TreeConfig[entry]{
		Items: entries,
		Key:   func(e entry) string { return e.path },
		Text:  func(e entry) string { return e.name },
		Depth: func(e entry) int { return e.depth },
	})
	kit.Dress(b.tree, theme.Scope())
	b.reading = base.NewLookup(base.LookupConfig[string, content]{
		Source: b.load, Answered: func(_ string, loaded content) { b.showPreview(loaded.lines, loaded.err) },
	})
	preview := scene.Passive(b.preview)
	preview.Key = "file-preview"
	previewElement := scene.NewElement(preview)
	b.window = base.NewViewport(base.ViewportConfig{Content: previewElement})
	b.treeBox = kit.NewPanel(kit.PanelConfig{Scope: theme.Scope(), Frame: kit.Frame{Title: "files"}, Content: b.tree.Element()})
	b.viewBox = kit.NewPanel(kit.PanelConfig{Scope: theme.Scope(), Frame: kit.Frame{Title: "preview"}, Content: b.window.Element()})
	b.body = scene.NewGroup(scene.GroupConfig{Axis: layout.Across, Gap: 1, Items: []scene.Item{
		{Size: layout.Part(2, 5), Element: b.treeBox.Element()},
		{Size: layout.Flex(1), Element: b.viewBox.Element()},
	}})
	footer := scene.NewElement(scene.ElementConfig{Paint: func(frame scene.Frame) {
		actions := []keymap.Action{base.FocusNext, quitBrowser}
		if b.tree.Element().FocusedWithin() {
			actions = []keymap.Action{base.FocusNext, base.Expand, base.Collapse, quitBrowser}
		}
		kit.Help{Theme: b.theme, Keys: kit.KeySources{b.tree.Bindings(), b.shortcuts.Bindings()}, Show: actions}.Draw(frame.View)
	}})
	unsubscribe := b.tree.Subscribe(b.show)
	page := scene.NewGroup(scene.GroupConfig{Axis: layout.Down, Element: scene.ElementConfig{
		Key: "files",
		Detached: func() {
			unsubscribe()
			b.reading.Stop()
		},
	}, Items: []scene.Item{
		{Size: layout.Flex(1), Element: b.body.Element()},
		{Size: layout.Fixed(1), Element: footer},
	}})
	keys := base.DefaultFocusKeys()
	keys.Bind(quitBrowser, input.Chord{Rune: 'q'})
	b.shortcuts = base.NewShortcuts(base.ShortcutsConfig{Content: page.Element(), Keys: keys, Do: func(keymap.Action) bool {
		runtime.Quit()
		return true
	}})
	b.show()
	return b
}

func (b *browser) Element() scene.Element { return b.shortcuts.Element() }

func (b *browser) show() {
	b.window.Scroll().ToTop()
	selected, ok := b.tree.Current()
	switch {
	case !ok:
		b.reading.Stop()
		b.preview.SetText(nil)
	case selected.dir:
		b.reading.Stop()
		b.showPreview([]text.Line{text.Of(selected.path+" is a directory", b.theme.Muted)}, selected.scanErr)
	default:
		b.preview.SetText([]text.Line{text.Of("Loading "+selected.path, b.theme.Muted)})
		b.reading.Ask(selected.path)
	}
}

// load reads a file beside the interface. The scope follows ctx, so a file that is no
// longer selected stops being read.
func (b *browser) load(ctx context.Context, path string, deliver func(content)) {
	scope, err := b.runtime.NewScope(program.ScopeConfig{Context: ctx}) //nolint:contextcheck // ScopeConfig carries the context.
	if err == nil {
		_, err = scope.Start(program.Work[[]text.Line]{
			Run:   func(ctx context.Context) ([]text.Line, error) { return readPreview(ctx, path, b.theme) },
			Apply: func(lines []text.Line, err error) { deliver(content{lines, err}) },
		})
	}
	if err != nil {
		deliver(content{err: err})
	}
}

func (b *browser) showPreview(lines []text.Line, err error) {
	if err != nil {
		lines = []text.Line{text.Of(err.Error(), b.theme.Danger)}
	}
	b.preview.SetText(lines)
}

func readPreview(ctx context.Context, path string, theme kit.Theme) ([]text.Line, error) {
	body, err := regularfile.ReadPrefix(ctx, path, maxPreviewBytes)
	if err != nil {
		return nil, err
	}
	var lines []text.Line
	for row := range text.LogicalLines(string(body)) {
		if len(lines) >= maxPreviewRows {
			break
		}
		lines = append(lines, text.Of(row, theme.Text))
	}
	return lines, nil
}

// read lists a directory in the order a tree shows it: each directory, then what is in
// it.
func read(root string, depth int) ([]entry, error) {
	if depth > directoryScanDepth {
		return nil, nil
	}
	items, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(items, func(a, b os.DirEntry) int {
		if a.IsDir() != b.IsDir() {
			if a.IsDir() {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Name(), b.Name())
	})

	var entries []entry
	for _, item := range items {
		if strings.HasPrefix(item.Name(), ".") {
			continue
		}
		found := entry{name: item.Name(), path: filepath.Join(root, item.Name()), depth: depth, dir: item.IsDir()}
		var inside []entry
		if found.dir {
			inside, found.scanErr = read(found.path, depth+1)
		}
		entries = append(append(entries, found), inside...)
	}
	return entries, nil
}
