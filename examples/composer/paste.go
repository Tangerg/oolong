package main

import (
	"fmt"
	"strings"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/text"
)

// attach takes a paste too long to read inside the prompt as one element of it, and
// leaves a shorter one to the editor.
func (p *prompt) attach(body string) bool {
	if pasteText(body).lineCount() < largePasteLines {
		return false
	}
	p.insertPaste(body)
	return true
}

func (p *prompt) insertPaste(body string) {
	paste := pasteText(body)
	p.composer.Controller().InsertElement(base.ElementSpec{SpaceAfter: true, Kind: pasteElement, Text: paste.label(), Value: paste})
	p.status = fmt.Sprintf("%d-line paste attached; backspace removes it atomically", paste.lineCount())
}

type pasteText string

func (p pasteText) lineCount() int {
	return strings.Count(text.NormalizeLineEndings(string(p)), "\n") + 1
}

func (p pasteText) label() string {
	return fmt.Sprintf("[paste %d lines]", p.lineCount())
}

func originalPaste(id base.ElementID) pasteText {
	paste, ok := id.Value().(pasteText)
	if !ok {
		panic("composer: paste element has no source")
	}
	return paste
}
