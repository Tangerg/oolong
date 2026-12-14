package base

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/Tangerg/oolong/ui/core/fuzzy"
	"github.com/Tangerg/oolong/ui/internal/identity"
	"github.com/Tangerg/oolong/ui/internal/retention"
)

// Command is the searchable description of one thing a user can ask for by name.
// What the command means belongs to the caller and is stored as the value of
// [Commands], not prescribed here.
type Command struct {
	// Name is the canonical name a user searches or types. It is the identity: two
	// commands with the same name are one command, and the second registration wins.
	Name  string
	Title string
	// Aliases are other names that find this command. They are matched but never
	// listed. Names and aliases share one registry namespace.
	Aliases []string
}

func (c Command) hasSpelling(spelling string) bool {
	return c.Name == spelling || slices.Contains(c.Aliases, spelling)
}

// Commands ranks named commands by fuzzy match, using recency to break ties.
// An empty query lists recently used commands first. The registry stores and
// returns T by assignment. The caller owns command meaning and execution.
// The zero value is empty. A Commands value must not be copied after first use.
type Commands[T any] struct {
	_ identity.NoCopy

	list []registeredCommand[T]
	used []string
}

type registeredCommand[T any] struct {
	command Command
	value   T
}

// Add associates value with a command, replacing both for an existing name. The
// registry copies the command's text and aliases; value follows ordinary assignment
// semantics for T. Replacing a command releases its former aliases. Add panics for
// an empty name or alias, or a spelling owned by another command, before changing
// registrations or recency.
func (c *Commands[T]) Add(cmd Command, value T) {
	for _, spelling := range slices.Concat([]string{cmd.Name}, cmd.Aliases) {
		if spelling == "" {
			panic("base: empty command name or alias")
		}
		for _, entry := range c.list {
			if entry.command.Name != cmd.Name && entry.command.hasSpelling(spelling) {
				panic(fmt.Errorf("base: command spelling %q already belongs to %q", spelling, entry.command.Name))
			}
		}
	}
	cmd = cmd.owned()
	for i := range c.list {
		if c.list[i].command.Name == cmd.Name {
			c.list[i] = registeredCommand[T]{command: cmd, value: value}
			return
		}
	}
	c.list = append(c.list, registeredCommand[T]{command: cmd, value: value})
}

// Remove forgets the command with canonical name, reporting whether it was there.
// Aliases are lookup spellings rather than identities.
func (c *Commands[T]) Remove(name string) bool {
	for i := range c.list {
		if c.list[i].command.Name != name {
			continue
		}
		c.list = retention.Trim(slices.Delete(c.list, i, i+1))
		c.used = slices.DeleteFunc(c.used, func(s string) bool { return s == name })
		return true
	}
	return false
}

// Clear releases every registration and its usage history.
func (c *Commands[T]) Clear() {
	c.list = nil
	c.used = nil
}

func (c *Commands[T]) Len() int { return len(c.list) }

// Lookup returns a command snapshot and its caller-owned value for exactly this name or alias.
func (c *Commands[T]) Lookup(name string) (Command, T, bool) {
	entry, ok := c.lookup(name)
	if !ok {
		var zero T
		return Command{}, zero, false
	}
	return entry.command.snapshot(), entry.value, true
}

func (c *Commands[T]) lookup(name string) (registeredCommand[T], bool) {
	for _, entry := range c.list {
		if entry.command.hasSpelling(name) {
			return entry, true
		}
	}
	return registeredCommand[T]{}, false
}

func (c *Commands[T]) Used(name string) {
	entry, ok := c.lookup(name)
	if !ok {
		return
	}
	name = entry.command.Name
	c.used = slices.DeleteFunc(c.used, func(s string) bool { return s == name })
	recent := c.used[:min(len(c.used), maxRecentCommands-1)]
	c.used = slices.Insert(recent, 0, name)
}

// maxRecentCommands bounds what is remembered. Past a handful, "recently" stops
// meaning anything and the list is just the registry again.
const maxRecentCommands = 16

type Found struct {
	Command Command
	// At is the byte offsets in the name that the query matched, for underlining
	// them. It is empty for a match on an alias or for an empty query, because
	// neither has anything to point at in the name being shown.
	At []int
}

// Find is the commands a query matches, best first.
//
// An empty query is every command, most recently used first, which is what a palette
// shows when it opens.
func (c *Commands[T]) Find(query string) []Found {
	matches := c.rank(query, nil)
	out := make([]Found, len(matches))
	for i, found := range matches {
		out[i].Command = found.command.snapshot()
		if !found.alias {
			out[i].At = found.match.At
		}
	}
	return out
}

// Candidates projects the registry into completion rows. Name and alias matches
// precede matches in the optional detail. The pure projection supplies the exact
// string shown, so all highlight offsets belong to the displayed fields.
func (c *Commands[T]) Candidates(query string, detail func(Command) string) []Candidate {
	matches := c.rank(query, detail)
	rows := make([]Candidate, len(matches))
	for i, found := range matches {
		row := Candidate{Text: found.command.Name, Detail: found.detail}
		if !found.alias {
			row.Matched = found.match.At
		}
		if found.secondary {
			for j := range row.Matched {
				row.Matched[j] += len(row.Text) + 1
			}
		}
		rows[i] = row
	}
	return rows
}

func (c *Commands[T]) rank(query string, detail func(Command) string) []commandMatch {
	var matches []commandMatch
	for i := range c.list {
		cmd := &c.list[i].command
		match, ok := matchCommand(cmd, query)
		if detail != nil {
			match.detail = detail(cmd.snapshot())
			if !ok {
				match.match, ok = fuzzy.Score(query, match.detail)
				match.secondary, match.alias = true, false
			}
		}
		if !ok {
			continue
		}
		match.exact = cmd.hasSpelling(query)
		if recent := slices.Index(c.used, cmd.Name); recent >= 0 {
			match.recency = len(c.used) - recent
		}
		matches = append(matches, match)
	}
	slices.SortStableFunc(matches, commandMatch.compare)
	return matches
}

type commandMatch struct {
	detail    string
	secondary bool
	command   *Command
	match     fuzzy.Match
	recency   int
	exact     bool
	alias     bool
}

// matchCommand scores the name first; an alias matches only when the name does not,
// and then the best alias stands for the command.
func matchCommand(c *Command, query string) (commandMatch, bool) {
	if match, ok := fuzzy.Score(query, c.Name); ok {
		return commandMatch{command: c, match: match}, true
	}
	best, found := fuzzy.Match{}, false
	for _, alias := range c.Aliases {
		if match, ok := fuzzy.Score(query, alias); ok && (!found || match.Score > best.Score) {
			best, found = match, true
		}
	}
	return commandMatch{command: c, match: best, alias: true}, found
}

// Exact spelling agrees with Lookup. Other matches prefer a visible name, then score and recency.
func (a commandMatch) compare(b commandMatch) int {
	if a.exact != b.exact {
		if a.exact {
			return -1
		}
		return 1
	}
	if a.secondary != b.secondary {
		if a.secondary {
			return 1
		}
		return -1
	}
	if a.alias != b.alias {
		if a.alias {
			return 1
		}
		return -1
	}
	if score := cmp.Compare(b.match.Score, a.match.Score); score != 0 {
		return score
	}
	return cmp.Compare(b.recency, a.recency)
}

// Registration owns compact strings so a caller's substring cannot pin its source.
func (c Command) owned() Command {
	c = c.snapshot()
	c.Name = strings.Clone(c.Name)
	c.Title = strings.Clone(c.Title)
	for i := range c.Aliases {
		c.Aliases[i] = strings.Clone(c.Aliases[i])
	}
	return c
}

// Snapshots share the registry's immutable strings. Callers own the alias slots.
func (c Command) snapshot() Command {
	c.Aliases = slices.Clone(c.Aliases)
	return c
}
