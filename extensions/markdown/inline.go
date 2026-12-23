package markdown

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/yuin/goldmark/ast"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/util"
)

// inline returns one line for each hard line break and one more. A soft line break becomes
// a space, because the text is wrapped again.
func (r *renderer) inline(n ast.Node, style grid.Style) []text.Line {
	var out inlineWriter
	first := n.FirstChild()
	if first == nil {
		return out.finish()
	}

	// The stack holds the next sibling at each depth, and the target to write after the
	// label of a link.
	stack := []inlineAction{{node: first, style: style}}
	for len(stack) > 0 {
		last := len(stack) - 1
		action := stack[last]
		if action.node == nil {
			stack = stack[:last]
			r.target(&out, action.destination, action.shown, action.style)
			continue
		}
		if next := action.node.NextSibling(); next != nil {
			stack[last].node = next
		} else {
			stack = stack[:last]
		}
		if !r.writeLeaf(&out, action) {
			stack = r.pushInline(stack, action)
		}
	}
	return out.finish()
}

func (r *renderer) writeLeaf(out *inlineWriter, action inlineAction) bool {
	link := ""
	if action.link != nil {
		link = *action.link
	}
	switch node := action.node.(type) {
	case *ast.Text:
		value := string(node.Segment.Value(r.source))
		if !node.IsRaw() {
			value = markdownText(value)
		}
		out.add(value, action.style, link)
		switch {
		case node.HardLineBreak():
			out.breakLine()
		case node.SoftLineBreak():
			out.add(" ", action.style, link)
		}
	case *ast.CodeSpan:
		out.add(r.codeSpan(node), action.style.Merge(r.look.Code), link)
	case *ast.AutoLink:
		// The label is what the author wrote, such as www.example.com. The URL has the
		// scheme added.
		label := string(node.Label(r.source))
		target := string(node.URL(r.source))
		if node.AutoLinkType == ast.AutoLinkEmail {
			// Goldmark returns the address of an email autolink without a scheme.
			target = schemeMailto + ":" + label
		}
		if action.link == nil {
			link = newHyperlink(target, label).labelLink()
		}
		out.add(label, action.style.Merge(r.look.Link), link)
	case *ast.Image:
		alt := r.plain(node)
		var destination hyperlink
		if action.link == nil {
			destination = newHyperlink(markdownText(string(node.Destination)), alt)
			link = destination.labelLink()
		}
		out.add("["+alt+"]", action.style.Merge(r.look.Link), link)
		r.target(out, destination, "", action.style)
	case *east.TaskCheckBox:
		out.add(r.box(node.IsChecked), action.style.Merge(r.look.Marker), link)
	case *ast.RawHTML:
	default:
		return false
	}
	return true
}

func (r *renderer) pushInline(stack []inlineAction, action inlineAction) []inlineAction {
	switch node := action.node.(type) {
	case *ast.Emphasis:
		style := r.look.Emphasis
		if node.Level >= 2 {
			style = r.look.Strong
		}
		action.style = action.style.Merge(style)
	case *east.Strikethrough:
		action.style = action.style.Merge(r.look.Struck)
	case *ast.Link:
		shown := r.plain(node)
		destination := newHyperlink(markdownText(string(node.Destination)), shown)
		stack = append(stack, inlineAction{destination: destination, shown: shown, style: action.style})
		words := destination.labelLink()
		action.link = &words
		action.style = action.style.Merge(r.look.Link)
	}
	action.node = action.node.FirstChild()
	if action.node != nil {
		stack = append(stack, action)
	}
	return stack
}

// inlineWriter joins text with the same style and link, because the parser can split it
// into many nodes.
type inlineWriter struct {
	lines []text.Line
	line  text.Line
	run   strings.Builder
	style grid.Style
	link  string
	open  bool
}

func (w *inlineWriter) add(s string, style grid.Style, link string) {
	if s == "" {
		return
	}
	if !w.open || w.style != style || w.link != link {
		w.flush()
		w.style, w.link, w.open = style, link, true
	}
	w.run.WriteString(inlineText(s))
}

func (w *inlineWriter) breakLine() {
	w.flush()
	w.lines = append(w.lines, w.line)
	w.line = nil
}

func (w *inlineWriter) finish() []text.Line {
	w.breakLine()
	return w.lines
}

func (w *inlineWriter) flush() {
	if !w.open {
		return
	}
	w.line = append(w.line, text.Span{Text: w.run.String(), Style: w.style, Link: w.link})
	w.run.Reset()
	w.open = false
}

// inlineAction without a node writes the target after the label of a link.
type inlineAction struct {
	node  ast.Node
	style grid.Style
	link  *string

	destination hyperlink
	shown       string
}

// target writes the address behind a link if the look asks for it or if the label shows
// another one.
func (r *renderer) target(out *inlineWriter, destination hyperlink, shown string, style grid.Style) {
	if destination.target == "" || destination.target == shown {
		return
	}
	if r.look.Target == (grid.Style{}) && !destination.disguised {
		return
	}
	out.add(" ("+destination.target+")", style.Merge(r.look.Target), destination.addressLink())
}

func (r *renderer) box(checked bool) string {
	mark := r.look.Glyphs.Unchecked
	if checked {
		mark = r.look.Glyphs.Checked
	}
	if mark == "" {
		return ""
	}
	return mark + " "
}

func (r *renderer) plain(n ast.Node) string {
	var b strings.Builder
	for current := n.FirstChild(); current != nil; {
		switch node := current.(type) {
		case *ast.Text:
			value := string(node.Segment.Value(r.source))
			if !node.IsRaw() {
				value = markdownText(value)
			}
			b.WriteString(value)
			if node.SoftLineBreak() || node.HardLineBreak() {
				b.WriteByte(' ')
			}
		case *ast.CodeSpan:
			b.WriteString(r.codeSpan(node))
		case *ast.AutoLink:
			b.Write(node.Label(r.source))
		default:
			if child := node.FirstChild(); child != nil {
				current = child
				continue
			}
		}
		for current != n && current.NextSibling() == nil {
			current = current.Parent()
		}
		if current == n {
			break
		}
		current = current.NextSibling()
	}
	return inlineText(b.String())
}

func inlineText(value string) string {
	if !strings.ContainsAny(value, "\r\n\f") {
		return value
	}
	return inlineWhitespace.Replace(value)
}

func markdownText(source string) string {
	if !strings.ContainsAny(source, "\\&") {
		return source
	}
	var out strings.Builder
	for i := 0; i < len(source); {
		if source[i] == '\\' && i+1 < len(source) && util.IsPunct(source[i+1]) {
			out.WriteByte(source[i+1])
			i += 2
			continue
		}
		if source[i] == '&' {
			if end := strings.IndexByte(source[i:min(i+maxEntityLength, len(source))], ';'); end >= 0 {
				entity := source[i : i+end+1]
				resolved, valid := markdownEntity(entity)
				if valid {
					out.WriteString(resolved)
					i += end + 1
					continue
				}
			}
		}
		out.WriteByte(source[i])
		i++
	}
	return out.String()
}

func markdownEntity(entity string) (string, bool) {
	name := entity[1 : len(entity)-1]
	if !strings.HasPrefix(name, "#") {
		value, ok := util.LookUpHTML5EntityByName(name)
		if !ok {
			return "", false
		}
		return string(value.Characters), true
	}
	digits, base, limit := name[1:], 10, maxDecimalEntityDigits
	if strings.HasPrefix(digits, "x") || strings.HasPrefix(digits, "X") {
		digits, base, limit = digits[1:], 16, maxHexEntityDigits
	}
	if len(digits) == 0 || len(digits) > limit {
		return "", false
	}
	codepoint, err := strconv.ParseUint(digits, base, 32)
	if err != nil {
		return "", false
	}
	// html.UnescapeString would remap the C1 codes, which CommonMark does not.
	if codepoint == 0 || codepoint > utf8.MaxRune {
		return string(utf8.RuneError), true
	}
	return string(rune(codepoint)), true
}

func (r *renderer) codeSpan(node *ast.CodeSpan) string {
	var out strings.Builder
	for child := node.FirstChild(); child != nil; child = child.NextSibling() {
		textNode, ok := child.(*ast.Text)
		if !ok {
			continue
		}
		// In a code span a line ending counts as a space.
		out.WriteString(strings.ReplaceAll(string(textNode.Segment.Value(r.source)), "\n", " "))
	}
	return out.String()
}
