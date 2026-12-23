package main

import (
	"strings"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/kit"
)

// The form owns its answer and submission. Dialog owns open state, and scene
// owns modal eligibility and focus restoration.
func (c *chat) buildApproval() {
	c.confirm = base.NewSelect(base.SelectConfig[bool]{Axis: layout.Across, Items: base.YesNo("send", "cancel"), Initial: true})
	question := base.NewField(base.FieldConfig{Label: "Send this prompt?", Control: c.confirm})
	dressed := kit.NewForm(kit.FormConfig{Behavior: base.FormConfig{Fields: []*base.Field{question}, Keys: base.DefaultFormKeys(), Submit: func(base.SubmissionID) (scene.ActionState, error) {
		c.settleApproval()
		return scene.Applied, nil
	}}, Scope: c.theme.Scope(), Hints: []keymap.Action{base.Submit, base.Cancel}})
	c.form = dressed.Controller()
	c.dialog = kit.NewDialog(kit.DialogConfig{Behavior: base.DialogConfig{Title: "Approve prompt", Description: "The source starts only after approval.", Content: dressed.Element(), Dismissed: func() { c.takePending() }}, Scope: c.theme.Scope(), Where: layout.Placement{Width: 48, Height: 7, Margin: 1}})
}

func (c *chat) requestApproval() {
	prompt := strings.TrimSpace(c.composer.Controller().Text())
	if prompt == "" || c.document != nil || c.dialog.Controller().Open() {
		return
	}
	c.pending = prompt
	c.confirm.Owner().Set(true)
	c.dialog.Controller().SetDescription("Send “" + clip(prompt) + "” to the source?")
	c.dialog.Controller().Show()
}

func (c *chat) settleApproval() {
	prompt := c.takePending()
	c.dialog.Controller().Dismiss()
	if c.confirm.Value() && prompt != "" {
		c.startReply(prompt)
	}
}

// takePending releases the prompt awaiting approval. Every path that closes the
// approval takes it first, so the dismissal callback cannot clear a prompt that is
// being sent.
func (c *chat) takePending() string {
	prompt := c.pending
	c.pending = ""
	return prompt
}
