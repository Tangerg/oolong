package main

import (
	"fmt"
	"maps"
	"strings"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/text"
)

type draft struct {
	content base.EditContent
}

// Drafts with the same text can still hold different pastes, because a label shows only the
// number of lines.
func (d draft) pastes() map[int]pasteText {
	values := make(map[int]pasteText)
	for at, id := range d.content.ElementIDs() {
		values[at] = originalPaste(id)
	}
	return values
}

func (d draft) equal(other draft) bool {
	return d.content.Text() == other.content.Text() && maps.Equal(d.pastes(), other.pastes())
}

func (p *prompt) capture(start, end int) draft {
	return draft{content: p.composer.Controller().Session().Capture(start, end)}
}

func (p *prompt) restore(d draft) {
	p.composer.Controller().SetContent(d.content)
}

func (p *prompt) recallBack() {
	if value, moved := p.history.Back(p.capture(0, len(p.composer.Controller().Text()))); moved {
		p.restore(value)
	}
}

func (p *prompt) recallForward() {
	if value, moved := p.history.Forward(); moved {
		p.restore(value)
	}
}

func (p *prompt) submit() {
	editor := p.composer.Controller()
	value := editor.Text()
	body := strings.TrimSpace(value)
	if body == "" {
		return
	}
	start := strings.Index(value, body)
	sent := p.capture(start, start+len(body))
	p.history.Add(sent)
	p.output.SetText([]text.Line{
		text.Of("sent: "+body, p.theme.Text),
		text.Of(fmt.Sprintf("%d attached paste(s); the application still owns their original bytes", len(sent.pastes())), p.theme.Muted),
	})
	p.status = "submitted; recall history without losing the current draft"
	editor.Session().Reset("")
}
