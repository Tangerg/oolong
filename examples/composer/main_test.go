package main

import (
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/uitest"
)

func TestCompletionHelpFollowsAReplacedKeyMap(t *testing.T) {
	host := uitest.New(t, uitest.Config{Width: 80, Height: 16})
	ready := make(chan *prompt, 1)
	app := program.ScreenConfig{Host: host, Build: func(runtime *program.Runtime) (scene.Element, error) {
		p := newPrompt(runtime)
		ready <- p
		return p.Element(), nil
	}}
	session := uitest.Start(t, app.Run)
	p := uitest.Await(session, "prompt construction", ready)
	host.Type("@arch")
	host.Shows(t, "tab accept")
	if err := p.runtime.Dispatcher().Invoke(t.Context(), func() error {
		keys := new(keymap.Map)
		keys.Bind(base.Accept, input.Ctrl.Rune('l'))
		p.completion.Bindings().SetMap(keys)
		p.element.Invalidate()
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	host.Shows(t, "ctrl+l accept")
	host.Send(input.Key{Rune: 'l', Mods: input.Ctrl})
	host.Press(input.Enter)
	host.Shows(t, "sent: @docs/core/architecture.md")
	host.Send(input.Key{Code: input.Character, Rune: 'c', Mods: input.Ctrl})
	session.Wait()
}

func runPrompt(t *testing.T) (*uitest.Host, func()) {
	t.Helper()
	host := uitest.New(t, uitest.Config{Width: 80, Height: 16})
	app := program.ScreenConfig{Host: host, Build: func(runtime *program.Runtime) (scene.Element, error) {
		return newPrompt(runtime).Element(), nil
	}}
	session := uitest.Start(t, app.Run)
	return host, func() {
		host.Send(input.Key{Code: input.Character, Rune: 'c', Mods: input.Ctrl})
		session.Wait()
	}
}

func TestAReferenceCompletionBecomesOrdinaryPromptText(t *testing.T) {
	host, quit := runPrompt(t)
	host.Shows(t, "Type @ to reference")
	host.Type("@arch")
	host.Shows(t, "ownership and layering")
	host.Press(input.Tab)
	host.Type(" explain the ownership rule")
	host.Press(input.Enter)
	host.Shows(t, "sent: @docs/core/architecture.md explain the ownership rule")
	quit()
}

func TestALargePasteIsOneApplicationOwnedElement(t *testing.T) {
	host, quit := runPrompt(t)
	host.Shows(t, "Type @ to reference")
	host.Send(input.Paste{Text: "one\ntwo\nthree\nfour"})
	host.Shows(t, "[paste 4 lines]")
	host.Type(" summarize")
	host.Shows(t, "[paste 4 lines]")
	host.Press(input.Enter)
	host.Shows(t, "1 attached paste(s)")
	quit()
}

func TestUndoRestoresTheOriginalPastePayload(t *testing.T) {
	host, quit := runPrompt(t)
	host.Shows(t, "Type @ to reference")
	host.Send(input.Paste{Text: "one\ntwo\nthree\nfour"})
	host.Shows(t, "[paste 4 lines]")
	host.Press(input.Backspace)
	host.Press(input.Backspace)
	host.Shows(t, "Type @ to reference")
	host.Send(input.Key{Code: input.Character, Rune: '_', Mods: input.Ctrl})
	host.Shows(t, "[paste 4 lines]")
	host.Press(input.Enter)
	host.Shows(t, "1 attached paste(s)")
	quit()
}

func TestHistoryRestoresAnEntryWithoutLosingTheEditingPath(t *testing.T) {
	host, quit := runPrompt(t)
	host.Shows(t, "Type @ to reference")
	host.Type("alpha")
	host.Press(input.Enter)
	host.Type("draft")
	host.Press(input.Up)
	host.Type("-again")
	host.Press(input.Enter)
	host.Shows(t, "sent: alpha-again")
	quit()
}

func TestRemovedPasteRetainsOriginalIdentityAndBytesThroughUndo(t *testing.T) {
	p := newPrompt(new(program.Runtime))
	body := "one\ntwo\nthree\nfour"
	p.insertPaste(body)
	editor := p.composer.Controller()
	id := editor.Elements()[0].ID
	editor.RemoveElement(id)
	if len(editor.Elements()) != 0 {
		t.Fatal("attachment was not removed")
	}
	editor.Undo()
	elements := editor.Elements()
	if len(elements) != 1 || elements[0].ID != id || string(originalPaste(id)) != body {
		t.Fatalf("elements=%v payload=%q", elements, originalPaste(id))
	}
}

func TestHistoryRecallPublishesOneUndoableDraft(t *testing.T) {
	p := newPrompt(new(program.Runtime))
	editor := p.composer.Controller()
	editor.Insert("read ")
	p.insertPaste("one\ntwo\nthree")
	editor.Insert("again")
	original := editor.Elements()[0].ID
	p.submit()
	editor.SetText("unsent")
	var observed []string
	stop := editor.Session().Subscribe(func(base.ChangeMap) {
		observed = append(observed, editor.Text())
		elements := editor.Elements()
		if len(elements) != 1 || elements[0].ID != original || originalPaste(original) != "one\ntwo\nthree" {
			t.Errorf("recalled attachment at publication = %v, %q", elements, originalPaste(original))
		}
	})
	p.recallBack()
	stop()
	if len(observed) != 1 || observed[0] != "read [paste 3 lines] again" {
		t.Errorf("recall published %q", observed)
	}
	editor.Undo()
	if editor.Text() != "unsent" {
		t.Errorf("one undo restored %q", editor.Text())
	}
}

func TestAnUnsentDraftKeepsItsAttachmentsThroughHistory(t *testing.T) {
	p := newPrompt(new(program.Runtime))
	p.composer.Controller().SetText("something earlier")
	p.submit()
	p.insertPaste("one\ntwo\nthree\nfour")
	p.composer.Controller().Insert("summarize")
	before := p.composer.Controller().Text()

	p.recallBack()
	p.recallForward()

	if got := p.composer.Controller().Text(); got != before {
		t.Fatalf("the draft came back as %q, want %q", got, before)
	}
	elements := p.composer.Controller().Elements()
	if len(elements) != 1 {
		t.Fatalf("the draft came back with %d attachments, want the one it had", len(elements))
	}
	if got := originalPaste(elements[0].ID); got != "one\ntwo\nthree\nfour" {
		t.Fatalf("the attachment stands for %q", got)
	}
}

func TestARecalledEntryTakesTheAttachmentsItWasSentWith(t *testing.T) {
	p := newPrompt(new(program.Runtime))
	p.composer.Controller().Insert("[paste 4 lines] ")
	p.insertPaste("one\ntwo\nthree\nfour")
	p.submit()

	p.recallBack()
	elements := p.composer.Controller().Elements()
	if len(elements) != 1 {
		t.Fatalf("the entry came back with %d attachments, want one", len(elements))
	}
	if elements[0].Start == 0 {
		t.Fatal("the attachment was bound to the plain words that read like one")
	}

	// The same words again, with nothing attached, are not last time's attachment.
	p.composer.Controller().Clear()
	p.composer.Controller().Insert("[paste 4 lines] [paste 4 lines]")
	p.submit()
	p.recallBack()
	if got := p.composer.Controller().Elements(); len(got) != 0 {
		t.Fatalf("plain words came back with %d attachments", len(got))
	}
}

func TestRecallingADraftGivesBackTheWordsItHad(t *testing.T) {
	p := newPrompt(new(program.Runtime))
	p.composer.Controller().SetText("something earlier")
	p.submit()
	p.insertPaste("one\ntwo\nthree")
	p.composer.Controller().DeleteBack()
	p.composer.Controller().Insert("suffix")
	before := p.composer.Controller().Text()

	p.recallBack()
	p.recallForward()

	if got := p.composer.Controller().Text(); got != before {
		t.Fatalf("the draft came back as %q, want %q", got, before)
	}
	if got := p.composer.Controller().Elements(); len(got) != 1 {
		t.Fatalf("the draft came back with %d attachments, want the one it had", len(got))
	}
}

func TestHistoryDistinguishesAttachmentsWithTheSameLabel(t *testing.T) {
	p := newPrompt(new(program.Runtime))
	first := "one\ntwo\nthree"
	second := "four\nfive\nsix"
	p.insertPaste(first)
	p.submit()
	p.insertPaste(second)
	p.submit()

	for _, want := range []string{second, first} {
		p.recallBack()
		elements := p.composer.Controller().Elements()
		if len(elements) != 1 {
			t.Fatalf("recalled attachments = %v, want one", elements)
		}
		if got := string(originalPaste(elements[0].ID)); got != want {
			t.Fatalf("recalled payload = %q, want %q", got, want)
		}
	}
}

func TestMovingAwayFromAReferenceLeavesTheDraftUntouched(t *testing.T) {
	host, quit := runPrompt(t)
	host.Shows(t, "Type @ to reference")
	host.Type("keep @arch")
	host.Shows(t, "ownership and layering")
	host.Send(input.Key{Code: input.Character, Rune: 'a', Mods: input.Ctrl})
	host.Press(input.Tab)
	host.Press(input.Enter)
	host.Shows(t, "sent: keep @arch")
	quit()
}

func TestLargePasteKeepsPhysicalLineEndingsThroughHistory(t *testing.T) {
	for _, body := range []string{"one\ntwo\nthree", "one\r\ntwo\r\nthree", "one\rtwo\rthree", "one\r\ntwo\rthree"} {
		t.Run(body, func(t *testing.T) {
			p := newPrompt(new(program.Runtime))
			if !p.Handle(input.Paste{Text: body}) {
				t.Fatal("three physical lines were not attached")
			}
			if got := p.composer.Controller().Text(); got != "[paste 3 lines] " {
				t.Fatalf("paste label = %q", got)
			}
			p.submit()
			p.recallBack()
			elements := p.composer.Controller().Elements()
			if len(elements) != 1 {
				t.Fatalf("recalled attachments = %v", elements)
			}
			if got := string(originalPaste(elements[0].ID)); got != body {
				t.Fatalf("recalled paste = %q, want original %q", got, body)
			}
		})
	}
}

func TestLargePasteCountsCRLFAsOneBoundary(t *testing.T) {
	p := newPrompt(new(program.Runtime))
	if p.Handle(input.Paste{Text: "one\r\ntwo"}) {
		t.Fatal("two physical lines crossed the three-line attachment threshold")
	}
}

func TestReferenceCompletionFollowsCursorInsideTheToken(t *testing.T) {
	host, quit := runPrompt(t)
	host.Shows(t, "Type @ to reference")
	host.Type("see @archz")
	host.Shows(t, "see @archz")
	host.Press(input.Left)
	host.Shows(t, "ownership and layering")
	host.Press(input.Tab)
	host.Shows(t, "see @docs/core/architecture.md")
	host.Hides(t, "ownership and layering")
	host.Press(input.Enter)
	host.Shows(t, "sent: see @docs/core/architecture.md")
	quit()
}
