package main

import (
	"fmt"
	"maps"
	"strings"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/text"
)

// History owns immutable snapshots. Offsets associate original paste bytes with
// their occurrence in that snapshot, even when two labels look identical.
type draft struct {
	content base.EditContent
	pastes  map[int]pasteText
}

func (d draft) equal(other draft) bool {
	return d.content.Text() == other.content.Text() && maps.Equal(d.pastes, other.pastes)
}

func (p *prompt) capture(start, end int) draft {
	d := draft{content: p.composer.Controller().Session().Capture(start, end), pastes: make(map[int]pasteText)}
	for at, id := range d.content.ElementIDs() {
		if paste, ok := p.pastes[id]; ok {
			d.pastes[at] = paste
		}
	}
	return d
}

func (p *prompt) restore(d draft) {
	// Session observers see the restored IDs synchronously.
	for at, id := range d.content.ElementIDs() {
		if paste, ok := d.pastes[at]; ok {
			p.pastes[id] = paste
		}
	}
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
		text.Of(fmt.Sprintf("%d attached paste(s); the application still owns their original bytes", len(sent.pastes)), p.theme.Muted),
	})
	p.status = "submitted; recall history without losing the current draft"
	editor.Session().Reset("")
	p.completion.Dismiss()
}
