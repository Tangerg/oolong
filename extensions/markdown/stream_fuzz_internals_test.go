package markdown

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/core/content"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
)

// Comparing complete cells includes links and styles, not just visible text.
// Full-source parsing is the oracle for every possible transport partition.
func FuzzStreamSaysTheSameThingHoweverItArrives(f *testing.F) {
	for _, source := range []string{
		"plain text", "$$\n\\frac{a}{b}\n$$\n", "```math\nx^2\n```\n", "$$\nnot closed",
		"> - nested\n>\n> content\n", "```a`b\n\nafter\n\nmore\n", "<!--\n```\n-->\n\nafter\n",
		"- ```go\n  x\n  ```\n\nafter\n", "one\n\ntwo\n\nthree\n",
		"[ref]: /target\n\n[first][ref]\n\n[second][ref]\n\nend\n",
		"[first][ref]\n\n[ref]: /late\n", "[ref]: https://example.test/a\n\n[x][ref] [https://example.test](https://other.test/b)\n",
		"| a | b |\n| - | - |\n| 1 | 2 |\n\nafter\n", "9. a\n\n   b\n10. c\n- d\n",
		strings.Repeat("> ", maxBlockNesting) + "leaf",
	} {
		f.Add(source)
	}
	f.Fuzz(func(t *testing.T, source string) {
		if len(source) > 8<<10 {
			t.Skip()
		}
		renderer := Look{}.Renderer()
		whole, parseErr := Render(t.Context(), source, Look{})
		if parseErr != nil && !errors.Is(parseErr, ErrBlockNestingLimit) {
			t.Fatal(parseErr)
		}
		var wantRows [][]grid.Cell
		if parseErr == nil {
			wantRows = cells(t, whole, 40)
		} else if whole != nil {
			t.Fatal("rejected parse retained a body")
		}
		for _, chunk := range []int{1, 3, 17} {
			doc, err := content.NewStreamDocument(content.StreamConfig{})
			if err != nil {
				t.Fatal(err)
			}
			for at := 0; at < len(source); at += chunk {
				if err = doc.Append([]byte(source[at:min(at+chunk, len(source))])); err != nil {
					t.Fatal(err)
				}
				if err = doc.Accept(doc.Snapshot().Prepare(t.Context(), renderer)); err != nil {
					t.Fatal(err)
				}
			}
			if err = doc.End(nil); err != nil {
				t.Fatal(err)
			}
			if err = doc.Accept(doc.Snapshot().Prepare(t.Context(), renderer)); err != nil {
				t.Fatal(err)
			}
			change := doc.Current()
			if parseErr != nil {
				if change.State != content.Failed || change.Body != nil || !errors.Is(change.PrepareError, ErrBlockNestingLimit) {
					t.Fatalf("chunk %d changed rejected parse result: %+v", chunk, change)
				}
				continue
			}
			if change.State != content.Final || change.PrepareError != nil {
				t.Fatalf("chunk %d changed accepted parse result: %+v", chunk, change)
			}
			if !sameCells(cells(t, change.Body, 40), wantRows) {
				t.Fatalf("chunk %d changed final cells for %q", chunk, source)
			}
		}
	})
}

// A render that keeps an earlier snapshot's settled blocks must equal rendering
// the same source from scratch: cells, text rows and diagnostics, both at the
// width the earlier layout was carried from and at another.
func FuzzKeptBlocksRenderLikeAWholeRender(f *testing.F) {
	for _, source := range []string{
		"para\n#\n\nnext\n", "para\n#foo\nmore\n", "a\n---\nb\n", "intro\n| a | b |\n| - | - |\n| 1 | 2 |\n\nafter\n",
		"intro\n2. item\n-|-\na|b\n", "intro\n    code\n-|-\na|b\n", "> intro\n> 2. item\n> -|-\n> a|b\n",
		"- a\n\n- b\n\nc\n", "> a\nb\n\nc\n", "    code\n\n    more\n\nend\n", "<!--\n\nx\n-->\n\nafter\n",
		"```go\ncode\n```\ntext\n\n```bad\nx\n```\n", "[x]\n\nmid\n\n[x]: https://example.test/u\n\nend\n", "$$\na!\n$$\n\n$$\nb\n$$\n", "1. a\n2) b\n",
		"* a\n* * *\n", "a  \nb\n", "text\r\nmore\r\n\r\nnext\r\n", "\xff\xfe\n\nx\n", "<div\nx\n\ny\n", "<divx>\n\ny\n",
		"[ref]: /one\n\"open\ntitle\"\n\n[ref]\n", "[ref]: /one\n\n[early][next]\n\ntext\n\n[next]: /two\n\n[ref]\n",
		"[A B]: /one\n\n```bad\nx\n```\n\n[a  b]: /two\n\n[label][A b]\n",
		"[a]: /one\n\n- [a]\n- [b]: /two\n- [b]\n\nnext\n", "> [ref]: /one\n>\n> [ref]\n\n[ref]\n",
		"[a]: /a\n\nx\n- [a]: /z\n  text\n- y\n",
		"\x00a\xff\xfe\r\n\r\n```go\r\nx🍵\r\ny\r\n```\r\nafter\r\n",
		"one\r\r> \x00猫\r>\r> \xff\n\n- a\r\n- b\r\n", "[a]: /a\r\n\r\n[a]\r\n\r\n[b]\r\n\r\n[b]: /b\n",
		"# h\n\n> - q\n>   - r\n>\n> s\n\n---\n\nend", "a\n\n\n\nb\n\n\n", "- a\n  b\n\n  c\n- d\n",
		// Enough blocks and rows to fill several shared arrays.
		strings.Repeat("- item\n\npara with some words\n\n", 30),
		// Fences that grow while open and settle once their closing line ends.
		"```\nfirst\n    ```\n\n*second*\n```\n\nafter\n", "intro\n  ~~~~ go\n   x\n\t\ty\n ~~~\n~~~~~  \nz\n",
		"```\n```\n```math\nx^2\n```\n", "> ```\n> a\n\n- ```\n  b\n", "```\n" + strings.Repeat("ab\n", 66) + "a long code line that wraps at narrow widths\n```\nend",
		"    ```\n``` x`y\n````\n```\n````\n\n````\nopen to the end",
		// Lists whose items settle while later ones change the list's shape.
		"- a\n- b\n- c\n\n- d\n", "- a\n- b\n\n---\nafter\n", "- a\n\n  b\n- c\n- d\n", "8. a\n9. b\n10. c\n11. d\n",
		"3) a\n3) b\n3) c\n", "-\n-\n\n- a\n  b\n", "-\n\n  foo\n- b\n", "- a\nlazy\n- b\nlazy\n", " - a\n  - b\n - c\n",
		"1. a\n   ```\n   x\n\n   ```\n2. b\n\n   - c\n   - d\n3. e\n", "- ```\n  x\n\n- b\n", "- a\n- b\n* * *\n- c\n",
		"- a\n- b\n---\n", "para\n1. a\n2. b\n", "-\ta\n-\tb\n\t- c\n", "- a\n  - b\n\n  - c\n- d\n",
		"- ```bad\n  x\n  ```\n- ```bad\n  y\n  ```\n- z\n", strings.Repeat("- item\n", 70) + "- last",
		"1. 1. a\n2. 1. b\n3. 1. c\n", "- a\n\n  b\n- c\n  ```\n  x\n  ```\n- d\n",
		// Quotations whose blocks settle while later ones arrive.
		"> intro\n>\n> 8. first\n> 9. next\n> 10. last\n\nend\n",
		"> a\n>\n> ```go\n> code\n> ```\n> after\n\nend\n",
		"> a\n>\n> [a]: /target\n>\n> [a]\n\n[a]\n",
		"> a\n>\n> b\n>\n> c\n", "> a\nlazy\n> b\nlazy\n", "> # h\n> para\n> ```\n> x\n> ```\n> end\n", "> a\n\n> b\n\n> c\n",
		"> a\n> b | c\n> - | -\n> 1 | 2\n> after\n", "> - a\n> - b\n>\n> c\n", "> > a\n> > b\n> c\n> > d\n", ">\n>\n> a\n> b\n",
		" > a\n   > b\n>\tc\n", "> ```bad\n> x\n> ```\n> $$\n> y!\n> $$\n> z\n", ">\ta\n>\t#\n> b\n>\t-\n> c\n", "> a\n>\n> b\n>\n>\tc\n>\n> d\n",
	} {
		f.Add(source)
	}
	plain := &Look{Glyphs: Unicode(), Block: grid.Style{Attr: grid.Italic}}
	badFence, badFormula := errors.New("bad fence"), errors.New("bad formula")
	extended := &Look{
		Glyphs: Unicode(), Link: grid.Style{Attr: grid.Underline}, Strong: grid.Style{Attr: grid.Bold},
		RenderCode: func(_ context.Context, language, source string) (grid.Drawable, error) {
			if language == "bad" {
				return nil, badFence
			}
			return text.NewBlock(text.BlockConfig{Lines: []text.Line{text.Of(language+":"+source, grid.Style{})}}), nil
		},
		RenderMath: func(_ context.Context, source string, _ grid.Drawable) (grid.Drawable, error) {
			if strings.Contains(source, "!") {
				return nil, badFormula
			}
			return text.NewBlock(text.BlockConfig{Lines: []text.Line{text.Of("math:"+source, grid.Style{})}}), nil
		},
	}
	f.Fuzz(func(t *testing.T, source string) {
		if len(source) > 2<<10 {
			t.Skip()
		}
		for _, look := range []*Look{plain, extended} {
			for _, chunk := range []int{1, 5, 23} {
				keepsLikeAWholeRender(t, source, look, chunk)
			}
		}
	})
}

func keepsLikeAWholeRender(t *testing.T, source string, look *Look, chunk int) {
	t.Helper()
	var earlier *Snapshot
	prepared := 61
	for at := min(chunk, len(source)); ; at = min(at+chunk, len(source)) {
		prefix := source[:at]
		got, gotErr := render(t.Context(), prefix, look, earlier)
		want, wantErr := render(t.Context(), prefix, look, nil)
		if !sameDiagnostics(gotErr, wantErr) || (got == nil) != (want == nil) {
			t.Fatalf("chunk %d at %d: error %v, want %v", chunk, at, gotErr, wantErr)
		}
		if got == nil {
			break
		}
		// The carried layout is at the width the earlier snapshot was
		// prepared at, so that width is read first, before another replaces it.
		width := 24 + 16*(at/chunk/2%2)
		for _, w := range []int{prepared, width, 61} {
			if !sameCells(cells(t, got, w), cells(t, want, w)) || !reflect.DeepEqual(got.Rows(w), want.Rows(w)) {
				t.Fatalf("chunk %d at %d width %d: kept blocks rendered differently from %q", chunk, at, w, prefix)
			}
		}
		if err := got.PrepareWidth(t.Context(), width); err != nil {
			t.Fatal(err)
		}
		prepared = width
		if at == len(source) {
			break
		}
		earlier = got
	}
}

func cells(t *testing.T, body grid.Drawable, width int) [][]grid.Cell {
	t.Helper()
	captured, err := grid.Capture(grid.CaptureConfig{Content: body, Width: width})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := captured.Rows(width)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

// Render returns a parse error or an ordered list of extension diagnostics.
// Compare the whole list, including repeated failures and their block numbers.
func sameDiagnostics(got, want error) bool {
	if got == nil || want == nil || errors.Is(want, ErrBlockNestingLimit) {
		return errors.Is(got, want)
	}
	type diagnostics interface {
		error
		Unwrap() []error
	}
	a, ok := errors.AsType[diagnostics](got)
	b, wantOK := errors.AsType[diagnostics](want)
	return ok && wantOK && slices.EqualFunc(a.Unwrap(), b.Unwrap(), func(x, y error) bool {
		left, found := errors.AsType[*ExtensionError](x)
		right, expected := errors.AsType[*ExtensionError](y)
		return found && expected && *left == *right
	})
}

func sameCells(a, b [][]grid.Cell) bool {
	return (a == nil) == (b == nil) && slices.EqualFunc(a, b, func(x, y []grid.Cell) bool {
		return (x == nil) == (y == nil) && slices.Equal(x, y)
	})
}
