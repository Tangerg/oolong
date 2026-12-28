package main

import (
	"context"
	"errors"
	"io"
	"runtime"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/extensions/markdown"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/content"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/kit"
)

func TestAnEmptyOpenProjectionReplacesTheVisibleTail(t *testing.T) {
	document, err := content.NewStreamDocument(content.StreamConfig{})
	if err != nil {
		t.Fatalf("content.NewStreamDocument: %v", err)
	}
	view := kit.NewTranscript(kit.TranscriptConfig{})
	if _, addErr := view.Controller().AddDocument(document); addErr != nil {
		t.Fatalf("AddDocument: %v", addErr)
	}
	root, err := scene.NewRoot(scene.RootConfig{Element: view.Element()})
	if err != nil {
		t.Fatalf("scene.NewRoot: %v", err)
	}
	defer root.Close()
	render := markdown.Look{}.Renderer()
	for i, chunk := range []string{"<", "!-- hidden -->"} {
		if err := document.Append([]byte(chunk)); err != nil {
			t.Fatalf("document.Append: %v", err)
		}
		if err := document.Accept(document.Snapshot().Prepare(t.Context(), render)); err != nil {
			t.Fatalf("document.Accept: %v", err)
		}
		surface := grid.NewSurface(40, 8)
		frame, err := root.Prepare(surface.View())
		if err != nil {
			t.Fatalf("root.Prepare: %v", err)
		}
		frame.Commit(uint64(i + 1))
		root.Wrote(uint64(i + 1))
		var shown strings.Builder
		for y := range 8 {
			for x := range 40 {
				cell, _ := surface.CellAt(x, y)
				shown.WriteString(cell.Content())
			}
		}
		if strings.Contains(shown.String(), "<") != (i == 0) {
			t.Fatalf("wrong provisional projection: %q", shown.String())
		}
	}
}

func TestAnEmptyFinalProjectionStillCompletesTheTranscript(t *testing.T) {
	for _, ending := range []struct {
		name string
		err  error
	}{
		{name: "complete"},
		{name: "failed", err: errors.New("source failed")},
		{name: "canceled", err: context.Canceled},
	} {
		t.Run(ending.name, func(t *testing.T) {
			chunks := make(chan string)
			h, c := startChat(t, func(ctx context.Context, _ string, dst io.Writer) error {
				for {
					select {
					case <-ctx.Done():
						return context.Cause(ctx)
					case chunk, ok := <-chunks:
						if !ok {
							return ending.err
						}
						if _, err := io.WriteString(dst, chunk); err != nil {
							return err
						}
					}
				}
			})

			approve(t, h, c, "show a comment")
			chunks <- "<"
			before := awaitState(t, c, func(s state) bool { return s.open })
			chunks <- "!-- hidden -->"
			close(chunks)
			awaitState(t, c, func(s state) bool { return !s.active })
			if err := c.runtime.Dispatcher().Invoke(t.Context(), func() error {
				if before.tail.State() == base.ContentLive {
					return errors.New("source completion left a live transcript item")
				}
				for range 7 {
					if _, err := c.content.Add(&kit.Label{Text: "later output"}); err != nil {
						return err
					}
				}
				if c.content.Len() != 0 {
					return errors.New("the settled tail blocked later publication")
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestSourceExitSettlesTheDocument(t *testing.T) {
	h, c := startChat(t, func(context.Context, string, io.Writer) error {
		runtime.Goexit()
		return nil
	})

	approve(t, h, c, "start")
	awaitState(t, c, func(s state) bool {
		return !s.active && !s.open && strings.Contains(s.status, program.ErrTaskAborted.Error())
	})
}

func TestTranscriptRefusalPreservesPromptAndSourceFailure(t *testing.T) {
	_, c := startChat(t, func(context.Context, string, io.Writer) error {
		t.Error("started a source after refusing its prompt")
		return nil
	})

	if err := c.runtime.Dispatcher().Invoke(t.Context(), func() error {
		full := base.NewTranscript(base.TranscriptConfig{MaxItems: 1})
		if _, err := full.Add(&kit.Label{Text: "existing"}); err != nil {
			return err
		}
		previous := c.content
		c.content = full
		defer func() { c.content = previous; full.Close() }()
		const prompt = "keep my draft"
		c.composer.Controller().SetText(prompt)
		c.startReply(prompt)
		if c.composer.Controller().Text() != prompt || c.producer != nil || c.document != nil {
			t.Error("transcript refusal advanced the reply or discarded the draft")
		}
		cause := errors.New("source disconnected")
		c.settleReply(cause)
		if !strings.Contains(statusLine(c), cause.Error()) || !strings.Contains(statusLine(c), base.ErrTranscriptCapacity.Error()) {
			t.Errorf("lost a failure: %q", statusLine(c))
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
