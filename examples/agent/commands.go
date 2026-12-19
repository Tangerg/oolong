package main

import (
	"strings"
	"unicode"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/kit"
)

const commandPrefix = "/"

// commandAction is what a registered command means to this application. A
// nonempty argument is both the usage placeholder and the requirement that one
// argument follows the command name.
type commandAction struct {
	argument string
	run      func(argument string)
}

// commandsTitle names the command surface, in its panel and in its help.
const commandsTitle = "commands"

func (a *agent) registerCommands() {
	a.commands.Add(
		base.Command{Name: "help", Title: "show the commands available in this session"},
		commandAction{run: func(string) {
			if err := a.conversation.Append(&kit.Entry{
				Theme: a.theme, Label: commandsTitle,
				Body: kit.NewParagraph(a.commandHelp(), a.theme.Text),
			}); err != nil {
				a.inform(err.Error())
			}
		}},
	)
	a.commands.Add(
		base.Command{Name: "clear", Title: "release the live transcript"},
		commandAction{run: func(string) {
			if a.run != nil {
				a.inform("the active run owns the transcript")
				return
			}
			if err := a.conversation.Reset(); err != nil {
				a.inform(err.Error())
				return
			}
			a.workflow.Reset()
			a.inform("cleared")
		}},
	)
	a.commands.Add(
		base.Command{Name: "plan", Title: "choose fast or careful planning"},
		commandAction{argument: planningArgument, run: func(argument string) {
			mode, ok := parsePlanningMode(argument)
			if !ok {
				a.inform("usage: " + commandPrefix + "plan " + planningArgument)
				return
			}
			a.planningMode = mode
			a.inform("planning mode: " + string(mode))
		}},
	)
	a.commands.Add(
		base.Command{Name: "quit", Title: "leave the agent", Aliases: []string{"exit"}},
		commandAction{run: func(string) { a.runtime.Quit() }},
	)
}

func (a *agent) commandHelp() string {
	var lines []string
	for _, match := range a.commands.Find("") {
		command, action, _ := a.commands.Lookup(match.Command.Name)
		usage := commandPrefix + command.Name
		if action.argument != "" {
			usage += " " + action.argument
		}
		lines = append(lines, usage+" — "+command.Title)
	}
	return strings.Join(lines, "\n")
}

func (a *agent) runCommand(name, argument string) {
	command, action, ok := a.commands.Lookup(name)
	if !ok {
		a.inform("unknown command: " + commandPrefix + name)
		return
	}
	if action.argument != "" && argument == "" {
		a.inform(commandPrefix + command.Name + " needs an argument")
		return
	}
	a.commands.Used(command.Name)
	action.run(argument)
}

func parseCommand(line string) (name, argument string, ok bool) {
	command, ok := strings.CutPrefix(line, commandPrefix)
	if !ok {
		return "", "", false
	}
	if split := strings.IndexFunc(command, unicode.IsSpace); split >= 0 {
		return command[:split], strings.TrimSpace(command[split:]), true
	}
	return command, "", true
}

func (a *agent) commandToken() (base.Token, bool) {
	editor := a.composer.Controller()
	if editor.Cursor().Line != 0 || a.reviewDialog.Controller().Open() {
		return base.Token{}, false
	}
	return editor.TokenAtCursor(base.Trigger{Prefix: commandPrefix, AtStart: true})
}
