package base_test

import (
	"context"
	"errors"
	"image"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func TestAnswersAdvanceOnlyForSemanticChanges(t *testing.T) {
	editor := base.NewEditor(base.EditorConfig{Initial: "hello"})
	before := editor.Revision()
	editor.SetText("hello")
	editor.SetCursor(text.Position{Byte: 1})
	if editor.Revision() != before {
		t.Fatal("no-op and cursor movement advanced document revision")
	}
	editor.SetText("world")
	if editor.Revision() != before+1 {
		t.Fatal("replacement did not advance one revision")
	}
	choices := base.NewMultiSelect(base.MultiSelectConfig[string]{Items: base.Options("a", "b", "c"), Initial: []string{"b", "b", "missing"}})
	if !slices.Equal(choices.Taken(), []string{"b"}) {
		t.Fatalf("canonical choice=%v", choices.Taken())
	}
	revision := choices.Revision()
	choices.SetTaken([]string{"b", "b"})
	choices.SetLimit(1)
	if choices.Revision() != revision {
		t.Fatal("equivalent set advanced revision")
	}
}

func TestSharedEditSessionHasOneTextRevisionAndUndoHistory(t *testing.T) {
	session := base.NewEditSession(base.EditSessionConfig{Initial: "你好 world"})
	left := base.NewEditor(base.EditorConfig{Session: session})
	right := base.NewEditor(base.EditorConfig{Session: session})
	left.SetCursor(text.Position{Byte: len("你好 ")})
	right.SetCursor(text.Position{Byte: len("你好 world")})
	right.Anchor()
	right.MoveLeft()
	revision := session.Revision()
	left.Insert("wide ")
	if session.Revision() != revision+1 || right.Text() != left.Text() || right.Text() != "你好 wide world" {
		t.Fatalf("shared revision/text=%d %q %q", session.Revision(), left.Text(), right.Text())
	}
	col := right.Cursor().Byte
	if col != len("你好 wide worl") {
		t.Fatalf("other view caret=%d", col)
	}
	if right.Selected() != "d" {
		t.Fatalf("logical selection drifted: %q", right.Selected())
	}
	right.Undo()
	if session.Text() != "你好 world" || left.Text() != session.Text() {
		t.Fatal("undo did not belong to shared session")
	}
	left.Redo()
	if right.Text() != "你好 wide world" {
		t.Fatal("redo was split by view")
	}
	right.Scroll().By(1)
	if left.Scroll() == right.Scroll() {
		t.Fatal("two views share mutable scrolling")
	}
}

func TestSharedSessionRejectsMutationWhileAnyFollowerIsPresented(t *testing.T) {
	for _, name := range []string{"another view", "the candidates for another view"} {
		t.Run(name, func(t *testing.T) {
			session := base.NewEditSession(base.EditSessionConfig{Initial: "safe"})
			first := base.NewEditor(base.EditorConfig{Session: session})
			second := base.NewEditor(base.EditorConfig{Session: session})
			completion := afterHash(first, base.CompletionConfig{Source: func(context.Context, base.Token, func([]base.Candidate)) {}})
			element := first.Element()
			if name != "another view" {
				element = completion.Element()
			}
			element.SetPaint(func(scene.Frame) { second.SetText("polluted") })
			root := semanticOwner(t, element)
			before := session.Revision()
			failure, _ := configurationFailure(func() { _, _ = root.Prepare(grid.NewSurface(10, 1).View()) }).(error)
			if !errors.Is(failure, scene.ErrBusy) || session.Text() != "safe" || session.Revision() != before {
				t.Fatalf("an edit in Paint: %v, and the text is %q", failure, session.Text())
			}
		})
	}
}

func TestFormStartedIsPendingUntilItsMatchingSettlement(t *testing.T) {
	field, editor := lineField("", "draft", nil)
	var started []base.SubmissionID
	var canceled base.SubmissionID
	form := base.NewForm(base.FormConfig{Fields: []*base.Field{field}, Submit: func(id base.SubmissionID) (scene.ActionState, error) {
		started = append(started, id)
		return scene.Started, nil
	}, Cancel: func(id base.SubmissionID) error { canceled = id; return nil }})
	first, err := form.Submit()
	if err != nil || first.State != scene.Started || form.Submission().State != base.SubmissionPending {
		t.Fatalf("start=%v err=%v attempt=%v", first, err, form.Submission())
	}
	testcheck.NoError(t, form.Cancel())
	if canceled != first.Value || form.Submission().State != base.SubmissionPending {
		t.Fatal("cancel request pretended to complete worker")
	}
	editor.SetText("new draft")
	if !form.Settle(first.Value, base.SubmissionOutcome{}) {
		t.Fatal("matching outcome was rejected")
	}
	if state := form.Submission(); state.State != base.SubmissionSucceeded || state.Current {
		t.Fatalf("old snapshot success described edited draft: %+v", state)
	}
	second, err := form.Submit()
	testcheck.NoError(t, err)
	if form.Settle(first.Value, base.SubmissionOutcome{Err: errors.New("late")}) {
		t.Fatal("old task settled new attempt")
	}
	if !form.Settle(second.Value, base.SubmissionOutcome{Canceled: true}) || form.Submission().State != base.SubmissionCanceled {
		t.Fatal("worker cancellation not settled")
	}
	if len(started) != 2 {
		t.Fatalf("started %d submissions, want 2", len(started))
	}
}

func TestSliderUsesTheWrittenTrackUntilNewFrameIsWritten(t *testing.T) {
	slider := base.NewSlider(base.SliderConfig{Minimum: 0, Maximum: 100})
	root, err := scene.NewRoot(scene.RootConfig{Element: slider.Element()})
	testcheck.NoError(t, err)
	t.Cleanup(root.Close)
	written, err := root.Prepare(grid.NewSurface(11, 1).View())
	testcheck.NoError(t, err)
	const writtenSequence, admittedSequence = 1, 2
	written.Commit(writtenSequence)
	root.Wrote(writtenSequence)
	pending, err := root.Prepare(grid.NewSurface(21, 1).View())
	testcheck.NoError(t, err)
	pending.Commit(admittedSequence)
	if !root.Handle(input.Mouse{Action: input.MouseDown, Button: input.ButtonLeft, Pos: image.Pt(5, 0)}) {
		t.Fatal("written control declined press")
	}
	if slider.Value() != 50 {
		t.Fatalf("press used admitted track rather than written: %d", slider.Value())
	}
	root.Wrote(admittedSequence)
	root.Handle(input.Mouse{Action: input.MouseUp, Button: input.ButtonLeft, Pos: image.Pt(10, 0)})
}

func TestListRejectsAnOldHitAfterCollectionReplacement(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		scenes := scenetest.For(t)

		list := base.NewList(base.ListConfig[string]{})
		list.SetItems([]string{"old a", "old b"})
		root := scenes.Mount(list)
		root.Draw(grid.NewSurface(10, 2).View())
		old := root.CapturePresentedInput(input.Mouse{Action: input.MouseDown, Button: input.ButtonLeft, Pos: image.Pt(0, 1), At: time.Now()}, root.Progress().WrittenSequence)
		if old.Input() == nil {
			t.Fatal("written collection declined capture")
		}
		list.SetItems([]string{"new a", "new b"})
		root.Draw(grid.NewSurface(10, 2).View())
		if root.HandleInput(old) || list.Selected() != 0 {
			t.Fatal("old dataset hit selected a new record")
		}
	})
}

func TestEditSessionResetPublishesOnlyAfterHistoryIsSettled(t *testing.T) {
	session := base.NewEditSession(base.EditSessionConfig{Initial: "old"})
	view := base.NewEditor(base.EditorConfig{Session: session})
	view.Insert("before")
	edited := false
	unsubscribe := session.Subscribe(func(base.ChangeMap) {
		if edited {
			return
		}
		edited = true
		view.SetCursor(text.Position{Byte: len(view.Text())})
		view.Insert(" newer")
	})
	defer unsubscribe()
	session.Reset("fresh")
	if view.Text() != "fresh newer" {
		t.Fatalf("reentrant edit lost: %q", view.Text())
	}
	view.Undo()
	if view.Text() != "fresh" {
		t.Fatal("Reset cleared the undo entry of a newer subscriber edit")
	}
	view.Undo()
	if view.Text() != "fresh" {
		t.Fatal("reset revived the previous document's history")
	}
}

func TestEditSessionNotificationsKeepCommitOrderUnderReentry(t *testing.T) {
	session := base.NewEditSession(base.EditSessionConfig{Initial: "a"})
	editor := base.NewEditor(base.EditorConfig{Session: session})
	before := session.Revision()
	edited := false
	first := session.Subscribe(func(base.ChangeMap) {
		if !edited {
			edited = true
			editor.Insert("c")
		}
	})
	defer first()
	var revisions []uint64
	second := session.Subscribe(func(change base.ChangeMap) { revisions = append(revisions, change.After) })
	defer second()
	editor.Insert("b")
	if !slices.Equal(revisions, []uint64{before + 1, before + 2}) {
		t.Fatalf("observer received out-of-order revisions: %v", revisions)
	}
}

func TestEditSessionPublishesRevisionBeforeInvalidatingScenePredicates(t *testing.T) {
	scenes := scenetest.For(t)

	session := base.NewEditSession(base.EditSessionConfig{Initial: "old"})
	editor := base.NewEditor(base.EditorConfig{Session: session})
	before := session.Revision()
	observedPartial := false
	editor.Element().SetFocusable(func() bool {
		if session.Text() == "new" && session.Revision() == before {
			observedPartial = true
		}
		return true
	})
	root := scenes.Mount(editor)
	root.Draw(grid.NewSurface(8, 1).View())
	editor.SetText("new")
	if observedPartial {
		t.Fatal("scene predicate observed new document bytes with the previous revision")
	}
}

func TestControllerInputRejectsPurePhaseBeforeAdvancingMatchers(t *testing.T) {
	scenes := scenetest.For(t)

	type inputOwner interface {
		Element() scene.Element
		Bindings() *base.Bindings
	}
	owners := map[string]inputOwner{
		"editor":     base.NewEditor(base.EditorConfig{}),
		"select":     base.NewSelect(base.SelectConfig[string]{Items: base.Options("a", "b")}),
		"multi":      base.NewMultiSelect(base.MultiSelectConfig[string]{Items: base.Options("a", "b")}),
		"list":       base.NewList(base.ListConfig[string]{}),
		"tree":       base.NewTree(outline("root")),
		"completion": base.NewCompletion(base.CompletionConfig{}),
		"slider":     base.NewSlider(base.SliderConfig{Maximum: 5}),
	}
	for name, owner := range owners {
		t.Run(name, func(t *testing.T) {
			owner.Element().SetPaint(func(scene.Frame) { owner.Bindings().Handle(input.Key{Rune: 'g'}) })
			root := scenes.Mount(owner)
			func() {
				defer func() {
					if recover() == nil {
						t.Error("input advanced during pure presentation")
					}
				}()
				root.Draw(grid.NewSurface(8, 2).View())
			}()
		})
	}
}

func TestFormCancellationRejectsPurePhaseBeforeCallingWorker(t *testing.T) {
	scenes := scenetest.For(t)

	requests := 0
	form := base.NewForm(base.FormConfig{Submit: func(base.SubmissionID) (scene.ActionState, error) {
		return scene.Started, nil
	}, Cancel: func(base.SubmissionID) error { requests++; return nil }})
	if _, err := form.Submit(); err != nil {
		t.Fatal(err)
	}
	form.Element().SetPaint(func(scene.Frame) { _ = form.Cancel() })
	root := scenes.Mount(form)
	func() {
		defer func() {
			if recover() == nil {
				t.Error("paint requested worker cancellation")
			}
		}()
		root.Draw(grid.NewSurface(8, 2).View())
	}()
	if requests != 0 {
		t.Fatal("phase rejection ran after cancellation callback")
	}
}
