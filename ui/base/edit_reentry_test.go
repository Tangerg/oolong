package base_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

type callbackClipboard struct{ copy func(string) error }

func (c callbackClipboard) Copy(value string) error { return c.copy(value) }
func (callbackClipboard) Read(context.Context, func(string, error)) error {
	return errors.ErrUnsupported
}

func TestCutCannotDeleteASelectionChangedDuringCopy(t *testing.T) {
	for _, change := range []string{"content", "selection", "reset"} {
		t.Run(change, func(t *testing.T) {
			e := base.NewEditor(base.EditorConfig{})
			e.SetText("first second")
			e.SelectAll()
			copied := ""
			e.SetClipboard(callbackClipboard{copy: func(value string) error {
				copied = value
				switch change {
				case "content":
					e.SetText("replacement")
					e.SelectAll()
				case "selection":
					e.SetCursor(text.Position{Byte: len("first")})
				case "reset":
					e.Session().Reset(value)
					e.SelectAll()
				}
				return nil
			}})
			testcheck.NoError(t, e.Cut())
			want := "first second"
			if change == "content" {
				want = "replacement"
			}
			if e.Text() != want || copied != "first second" {
				t.Fatalf("text=%q copied=%q", e.Text(), copied)
			}
		})
	}
}
