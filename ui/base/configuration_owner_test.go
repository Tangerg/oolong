package base_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func configurationFailure(change func()) (failure any) {
	defer func() { failure = recover() }()
	change()
	return nil
}

func TestMountedConfigurationChangesShareTheOwnersMutationBoundary(t *testing.T) {
	field, multi := fieldOf(newObservedControl()), base.NewMultiSelect(base.MultiSelectConfig[int]{})
	choice := base.NewSelect(base.SelectConfig[int]{})
	editor := base.NewEditor(base.EditorConfig{})
	list := base.NewList(base.ListConfig[int]{})
	tree := base.NewTree(base.TreeConfig[int]{})
	slider := base.NewSlider(base.SliderConfig{})
	tabs := base.NewTabs(base.TabsConfig{})
	form := base.NewForm(base.FormConfig{})
	viewport := base.NewViewport(base.ViewportConfig{})
	completion := base.NewCompletion(base.CompletionConfig{})
	transcript := base.NewTranscript(base.TranscriptConfig{})
	t.Cleanup(transcript.Close)
	sticky := transcript.Sticky()
	var keys keymap.Map
	look := base.Look{Ellipsis: "..."}
	cursor := grid.CursorStyle{Shape: grid.CursorBar}
	clipboard := new(directedClipboard)
	gutter := numberedGutter{}
	scenes := scenetest.For(t)
	for _, test := range []struct {
		name    string
		element scene.Element
		change  func()
		read    func() any
		want    any
	}{
		{"field label", field.Element(), func() { field.SetLabel("name") }, func() any { return field.Label() }, "name"},
		{"field look", field.Element(), func() { field.SetLook(look) }, func() any { return field.Look() }, look},
		{"select rows", choice.Element(), func() { choice.SetMaxRows(2) }, func() any { return choice.MaxRows() }, 2},
		{"select wrap", choice.Element(), func() { choice.SetWrap(true) }, func() any { return choice.Wrap() }, true},
		{"select look", choice.Element(), func() { choice.SetLook(look) }, func() any { return choice.Look() }, look},
		{"select row", choice.Element(), func() { choice.SetRow(func(base.RowView, base.Row[base.Option[int]]) {}) }, func() any { return choice.Row() != nil }, true},
		{"select keys", choice.Element(), func() { choice.Bindings().SetMap(&keys) }, func() any { return choice.Bindings().Map() }, &keys},
		{"multi limit", multi.Element(), func() { multi.SetLimit(2) }, func() any { return multi.Limit() }, 2},
		{"multi keys", multi.Element(), func() { multi.Bindings().SetMap(&keys) }, func() any { return multi.Bindings().Map() }, &keys},
		{"editor placeholder", editor.Element(), func() { editor.SetPlaceholder("hint") }, func() any { return editor.Placeholder() }, "hint"},
		{"editor look", editor.Element(), func() { editor.SetLook(look) }, func() any { return editor.Look() }, look},
		{"editor rows", editor.Element(), func() { editor.SetMaxRows(2) }, func() any { return editor.MaxRows() }, 2},
		{"editor clipboard", editor.Element(), func() { editor.SetClipboard(clipboard) }, func() any { return editor.Clipboard() }, clipboard},
		{"editor gutter", editor.Element(), func() { editor.SetGutter(gutter) }, func() any { return editor.Gutter() }, gutter},
		{"editor cursor", editor.Element(), func() { editor.SetCursorStyle(cursor) }, func() any { return editor.CursorStyle() }, cursor},
		{"editor keys", editor.Element(), func() { editor.Bindings().SetMap(&keys) }, func() any { return editor.Bindings().Map() }, &keys},
		{"list row", list.Element(), func() { list.SetRow(func(base.RowView, base.Row[int]) {}) }, func() any { return list.Row() != nil }, true},
		{"list wrap", list.Element(), func() { list.SetWrap(true) }, func() any { return list.Wrap() }, true},
		{"list keys", list.Element(), func() { list.Bindings().SetMap(&keys) }, func() any { return list.Bindings().Map() }, &keys},
		{"tree row", tree.Element(), func() { tree.SetRow(func(base.RowView, base.Row[int]) {}) }, func() any { return tree.Row() != nil }, true},
		{"tree keys", tree.Element(), func() { tree.Bindings().SetMap(&keys) }, func() any { return tree.Bindings().Map() }, &keys},
		{"slider look", slider.Element(), func() { slider.SetLook(look) }, func() any { return slider.Look() }, look},
		{"slider keys", slider.Element(), func() { slider.Bindings().SetMap(&keys) }, func() any { return slider.Bindings().Map() }, &keys},
		{"tabs wrap", tabs.Element(), func() { tabs.SetNoWrap(true) }, func() any { return tabs.NoWrap() }, true},
		{"tabs keys", tabs.Element(), func() { tabs.Bindings().SetMap(&keys) }, func() any { return tabs.Bindings().Map() }, &keys},
		{"form look", form.Element(), func() { form.SetLook(look) }, func() any { return form.Look() }, look},
		{"form gap", form.Element(), func() { form.SetGap(2) }, func() any { return form.Gap() }, 2},
		{"form keys", form.Element(), func() { form.Bindings().SetMap(&keys) }, func() any { return form.Bindings().Map() }, &keys},
		{"viewport keys", viewport.Element(), func() { viewport.Bindings().SetMap(&keys) }, func() any { return viewport.Bindings().Map() }, &keys},
		{"sticky minimum", transcript.Element(), func() { sticky.SetMinHeight(2) }, func() any { return sticky.MinHeight() }, 2},
		{"sticky gap", transcript.Element(), func() { sticky.SetGap(2) }, func() any { return sticky.Gap() }, 2},
		{"completion look", completion.Element(), func() { completion.SetLook(look) }, func() any { return completion.Look() }, look},
		{"completion token", completion.Element(), func() {
			completion.SetCurrentToken(func() (base.Token, bool) { return base.Token{Query: "query"}, true })
		}, func() any { token, _ := completion.CurrentToken(); return token.Query }, "query"},
		{"completion rows", completion.Element(), func() { completion.SetMaxRows(2) }, func() any { return completion.MaxRows() }, 2},
		{"completion accept", completion.Element(), func() { completion.SetAccept(func(base.Candidate, base.Token) {}) }, func() any { return completion.Accept() != nil }, true},
		{"completion keys", completion.Element(), func() { completion.Bindings().SetMap(&keys) }, func() any { return completion.Bindings().Map() }, &keys},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := scenes.Mount(test.element)
			before := test.read()
			if reflect.DeepEqual(before, test.want) {
				t.Fatal("fixture does not change configuration")
			}
			revision, changed := root.Progress().ModelRevision, root.Changes()
			failure, _ := configurationFailure(func() { test.element.ReadOnly(test.change) }).(error)
			if !errors.Is(failure, scene.ErrBusy) {
				t.Fatalf("pure mutation failure = %v", failure)
			}
			pending, err := root.Prepare(grid.NewSurface(20, 4).View())
			testcheck.NoError(t, err)
			failure, _ = configurationFailure(test.change).(error)
			pending.Abort()
			if !errors.Is(failure, scene.ErrBusy) || !reflect.DeepEqual(test.read(), before) || root.Progress().ModelRevision != revision {
				t.Fatalf("rejected mutation changed configuration: failure=%v before=%v after=%v", failure, before, test.read())
			}
			select {
			case <-changed:
				t.Fatal("rejected configuration change notified its scene")
			default:
			}
			test.change()
			if !reflect.DeepEqual(test.read(), test.want) || root.Progress().ModelRevision <= revision {
				t.Fatalf("configuration was not published by its owner: got %v, want %v", test.read(), test.want)
			}
			select {
			case <-changed:
			default:
				t.Fatal("configuration change did not wake its scene")
			}
		})
	}
}

func TestLabelChangeInvalidatesSemanticPagination(t *testing.T) {
	first, _ := lineField("first", "", nil)
	second, editor := lineField("second", "", nil)
	group := scene.NewGroup(scene.GroupConfig{Items: []scene.Item{{Element: first.Element()}, {Element: second.Element()}}})
	root := semanticOwner(t, group.Element())
	page, err := root.Observe(scene.Query{Limit: 1})
	if err != nil || !page.Truncated {
		t.Fatalf("first page = %+v, %v", page, err)
	}
	second.SetLabel("renamed")
	if _, err = root.Observe(scene.Query{Limit: 1, Cursor: page.Next}); !errors.Is(err, scene.ErrObservationChanged) {
		t.Fatalf("stale semantic cursor accepted: %v", err)
	}
	observation, err := root.Observe(scene.Query{Root: editor.Element().Target()})
	if err != nil || len(observation.Nodes) != 1 || observation.Nodes[0].Name != "renamed" || observation.Progress.ModelRevision <= page.Progress.ModelRevision {
		t.Fatalf("renamed field = %+v, %v", observation, err)
	}
}

func TestBorrowedKeyMapChecksEveryConsumerAndNotifiesOnlyCurrentBorrowers(t *testing.T) {
	var keys, replacement keymap.Map
	first := base.NewList(base.ListConfig[int]{Items: []int{1, 2}, Keys: &keys})
	second := base.NewList(base.ListConfig[int]{Items: []int{1, 2}, Keys: &keys})
	scenes := scenetest.For(t)
	a, b := scenes.Mount(first), scenes.Mount(second)
	scenes.Focus(first, true)
	scenes.Focus(second, true)
	pending, err := b.Prepare(grid.NewSurface(10, 2).View())
	testcheck.NoError(t, err)
	t.Cleanup(pending.Abort)
	beforeA, beforeB := a.Progress().ModelRevision, b.Progress().ModelRevision
	for _, change := range []func(){
		func() { keys.Bind(base.SelectNext, input.Chord{Rune: 'n'}) },
		func() { keys.SetTimeout(2 * time.Second) },
		func() { keys.SetResolver(func(time.Duration, func()) func() { return func() {} }) },
	} {
		failure, _ := configurationFailure(change).(error)
		if !errors.Is(failure, scene.ErrBusy) || a.Progress().ModelRevision != beforeA || b.Progress().ModelRevision != beforeB {
			t.Fatalf("shared map bypassed a borrower's pending frame: %v", failure)
		}
	}
	pending.Abort()
	if keys.Timeout() != keymap.DefaultTimeout || keys.Resolver() != nil || first.Bindings().Handle(input.Key{Rune: 'n'}) {
		t.Fatal("rejected map mutation partially changed bindings or scheduling")
	}
	changedA, changedB := a.Changes(), b.Changes()
	keys.Bind(base.SelectNext, input.Chord{Rune: 'n'})
	for _, changed := range []<-chan struct{}{changedA, changedB} {
		select {
		case <-changed:
		default:
			t.Fatal("shared map did not wake each current borrower")
		}
	}
	if !first.Bindings().Handle(input.Key{Rune: 'n'}) || !second.Bindings().Handle(input.Key{Rune: 'n'}) || first.Selected() != 1 || second.Selected() != 1 {
		t.Fatal("live key rebinding did not reach both consumers")
	}
	first.Bindings().SetMap(&replacement)
	beforeA, beforeB = a.Progress().ModelRevision, b.Progress().ModelRevision
	keys.Bind(base.SelectFirst, input.Chord{Rune: 'f'})
	if a.Progress().ModelRevision != beforeA || b.Progress().ModelRevision <= beforeB || first.Bindings().Map() != &replacement || second.Bindings().Map() != &keys {
		t.Fatal("replaced key lease retained ownership of the old map")
	}
	replacement.Bind(base.SelectFirst, input.Chord{Rune: 'r'})
	if !first.Bindings().Handle(input.Key{Rune: 'r'}) || first.Selected() != 0 {
		t.Fatal("replacement map was copied or did not control its borrower")
	}
}

func TestInvalidConfigurationIsRefusedBeforePublication(t *testing.T) {
	editor := base.NewEditor(base.EditorConfig{})
	choice := base.NewSelect(base.SelectConfig[int]{MaxRows: 2})
	multi := base.NewMultiSelect(base.MultiSelectConfig[int]{Limit: 2})
	slider := base.NewSlider(base.SliderConfig{Maximum: 2})
	form := base.NewForm(base.FormConfig{Gap: 2})
	completion := base.NewCompletion(base.CompletionConfig{MaxRows: 2})
	transcript := base.NewTranscript(base.TranscriptConfig{})
	t.Cleanup(transcript.Close)
	sticky := transcript.Sticky()
	sticky.SetGap(2)
	sticky.SetMinHeight(2)
	invalidCursor := grid.CursorStyle{Shape: grid.CursorBar + 1}
	scenes := scenetest.For(t)
	for _, test := range []struct {
		name    string
		element scene.Element
		change  func()
		read    func() any
	}{
		{"editor cursor", editor.Element(), func() { editor.SetCursorStyle(invalidCursor) }, func() any { return editor.CursorStyle() }},
		{"editor rows", editor.Element(), func() { editor.SetMaxRows(-1) }, func() any { return editor.MaxRows() }},
		{"select rows", choice.Element(), func() { choice.SetMaxRows(-1) }, func() any { return choice.MaxRows() }},
		{"multi limit", multi.Element(), func() { multi.SetLimit(-1) }, func() any { return multi.Limit() }},
		{"slider step", slider.Element(), func() { slider.SetStep(0) }, func() any { return slider.Step() }},
		{"slider bounds", slider.Element(), func() { slider.SetBounds(2, 1) }, func() any { minimum, maximum := slider.Bounds(); return [2]int{minimum, maximum} }},
		{"form gap", form.Element(), func() { form.SetGap(-1) }, func() any { return form.Gap() }},
		{"completion rows", completion.Element(), func() { completion.SetMaxRows(-1) }, func() any { return completion.MaxRows() }},
		{"sticky gap", transcript.Element(), func() { sticky.SetGap(-1) }, func() any { return sticky.Gap() }},
		{"sticky minimum", transcript.Element(), func() { sticky.SetMinHeight(-1) }, func() any { return sticky.MinHeight() }},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := scenes.Mount(test.element)
			before, revision := test.read(), root.Progress().ModelRevision
			if failure := configurationFailure(test.change); failure == nil {
				t.Fatal("invalid configuration was accepted")
			}
			if !reflect.DeepEqual(test.read(), before) || root.Progress().ModelRevision != revision {
				t.Fatal("invalid configuration changed its owner")
			}
		})
	}
	for name, construct := range map[string]func(){
		"editor cursor":   func() { base.NewEditor(base.EditorConfig{CursorStyle: invalidCursor}) },
		"editor rows":     func() { base.NewEditor(base.EditorConfig{MaxRows: -1}) },
		"select rows":     func() { base.NewSelect(base.SelectConfig[int]{MaxRows: -1}) },
		"select axis":     func() { base.NewSelect(base.SelectConfig[int]{Axis: layout.Across + 1}) },
		"multi limit":     func() { base.NewMultiSelect(base.MultiSelectConfig[int]{Limit: -1}) },
		"slider step":     func() { base.NewSlider(base.SliderConfig{Step: -1}) },
		"slider bounds":   func() { base.NewSlider(base.SliderConfig{Minimum: 2, Maximum: 1}) },
		"form gap":        func() { base.NewForm(base.FormConfig{Gap: -1}) },
		"completion rows": func() { base.NewCompletion(base.CompletionConfig{MaxRows: -1}) },
		"lookup source":   func() { base.NewLookup(base.LookupConfig[int, int]{Answered: func(int, int) {}}) },
		"lookup answered": func() {
			base.NewLookup(base.LookupConfig[int, int]{Source: func(context.Context, int, func(int)) {}})
		},
		"picker parts": func() { base.NewPicker(base.PickerConfig[int]{List: base.NewList(base.ListConfig[int]{})}) },
		"picker list": func() {
			taken := picker(base.ListConfig[string]{}, nil).List()
			query := base.NewEditor(base.EditorConfig{})
			base.NewPicker(base.PickerConfig[string]{Query: query, List: taken, Content: query.Element()})
		},
		"tabs gap":       func() { base.NewTabs(base.TabsConfig{Gap: -1}) },
		"sticky gap":     func() { base.NewSticky(base.StickyConfig{Gap: -1}) },
		"sticky minimum": func() { base.NewSticky(base.StickyConfig{MinHeight: -1}) },
	} {
		t.Run("construction/"+name, func(t *testing.T) {
			if configurationFailure(construct) == nil {
				t.Fatal("construction accepted invalid configuration")
			}
		})
	}
}

func TestPresentationConfigurationReadsAreDetachedValues(t *testing.T) {
	editor := base.NewEditor(base.EditorConfig{Look: base.Look{Ellipsis: "..."}})
	root := semanticOwner(t, editor.Element())
	revision := root.Progress().ModelRevision
	look := editor.Look()
	look.Ellipsis = "more"
	if editor.Look().Ellipsis != "..." || root.Progress().ModelRevision != revision {
		t.Fatal("editing a presentation snapshot mutated the live owner")
	}
	editor.SetLook(look)
	if editor.Look().Ellipsis != "more" || root.Progress().ModelRevision <= revision {
		t.Fatal("owner did not publish the revised presentation")
	}
}

func TestSettingsBeforeMountingFollowTheControlsIdentity(t *testing.T) {
	var keys keymap.Map
	editor := base.NewEditor(base.EditorConfig{})
	editor.Bindings().SetMap(&keys)
	editor.SetPlaceholder("name")
	root, err := scene.NewRoot(scene.RootConfig{Element: editor.Element()})
	testcheck.NoError(t, err)
	defer root.Close()
	candidate, err := root.Prepare(grid.NewSurface(10, 1).View())
	testcheck.NoError(t, err)
	candidate.Commit(1)
	changes := root.Changes()
	keys.Bind(base.MoveRight, input.Chord{Code: input.Right})
	select {
	case <-changes:
	default:
		t.Fatal("a key map set before mounting did not invalidate the mounted editor")
	}
}

func TestAMaskIsConstructionState(t *testing.T) {
	editor := base.NewEditor(base.EditorConfig{Initial: "secret", Mask: "•"})
	if editor.Mask() != "•" || editor.Text() != "secret" {
		t.Fatalf("masked editor mask %q text %q", editor.Mask(), editor.Text())
	}
	session := base.NewEditSession(base.EditSessionConfig{Initial: "one\ntwo", Mask: "*"})
	if got := session.Text(); got != "one two" {
		t.Fatalf("a masked session holds %q, want one line", got)
	}
	for name, construct := range map[string]func(){
		"invisible mask":    func() { base.NewEditSession(base.EditSessionConfig{Mask: "\u200b"}) },
		"competing session": func() { base.NewEditor(base.EditorConfig{Session: session, Mask: "*"}) },
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("construction accepted the mask")
				}
			}()
			construct()
		})
	}
}
