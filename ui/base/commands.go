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

// Command describes something a user can ask for by name. What it does is the value that
// [Commands] stores with it.
type Command struct {
	// Name identifies the command. Adding another one with this name replaces it.
	Name  string
	Title string
	// Aliases find the command as well but are not shown. Names and aliases share one
	// namespace.
	Aliases []string
}

func (c Command) spellings(yield func(string) bool) {
	if yield(c.Name) {
		slices.Values(c.Aliases)(yield)
	}
}

// Commands finds commands by fuzzy match. Of equal matches, the recently used come
// first. The zero value is empty. A Commands must not be copied after first use.
type Commands[T any] struct {
	_ identity.NoCopy

	// list is in registration order.
	list  []*registeredCommand[T]
	index map[string]*registeredCommand[T]
	used  []*registeredCommand[T]
}

type registeredCommand[T any] struct {
	command Command
	value   T
}

// Add registers cmd with value. A command with the same name is replaced, and its
// aliases become free. An empty name or alias, or one that another command uses, panics
// and changes nothing.
func (c *Commands[T]) Add(cmd Command, value T) {
	for spelling := range cmd.spellings {
		if spelling == "" {
			panic("base: empty command name or alias")
		}
		if owner := c.index[spelling]; owner != nil && owner.command.Name != cmd.Name {
			panic(fmt.Errorf("base: command spelling %q already belongs to %q", spelling, owner.command.Name))
		}
	}
	cmd = cmd.owned()
	entry := c.index[cmd.Name]
	if entry == nil {
		if c.index == nil {
			c.index = make(map[string]*registeredCommand[T])
		}
		entry = new(registeredCommand[T])
		c.list = append(c.list, entry)
	} else {
		c.unindex(entry.command)
	}
	*entry = registeredCommand[T]{command: cmd, value: value}
	for spelling := range cmd.spellings {
		c.index[spelling] = entry
	}
}

func (c *Commands[T]) unindex(cmd Command) {
	for spelling := range cmd.spellings {
		delete(c.index, spelling)
	}
}

// Remove removes the command with this name and reports whether there was one. An alias
// does not count.
func (c *Commands[T]) Remove(name string) bool {
	entry := c.index[name]
	if entry == nil || entry.command.Name != name {
		return false
	}
	if len(c.list) == 1 {
		c.Clear()
		return true
	}
	c.unindex(entry.command)
	i := slices.Index(c.list, entry)
	c.list = retention.Trim(slices.Delete(c.list, i, i+1))
	c.used = slices.DeleteFunc(c.used, func(item *registeredCommand[T]) bool { return item == entry })
	return true
}

// Clear removes all commands and forgets which ones were used.
func (c *Commands[T]) Clear() {
	c.list = nil
	c.index = nil
	c.used = nil
}

func (c *Commands[T]) Len() int { return len(c.list) }

// Lookup finds a command by its exact name or alias.
func (c *Commands[T]) Lookup(name string) (Command, T, bool) {
	entry, ok := c.index[name]
	if !ok {
		var zero T
		return Command{}, zero, false
	}
	return entry.command.snapshot(), entry.value, true
}

func (c *Commands[T]) Used(name string) {
	entry, ok := c.index[name]
	if !ok {
		return
	}
	c.used = slices.DeleteFunc(c.used, func(item *registeredCommand[T]) bool { return item == entry })
	recent := c.used[:min(len(c.used), maxRecentCommands-1)]
	c.used = slices.Insert(recent, 0, entry)
}

const maxRecentCommands = 16

// CommandMatch is a result of [Commands.Find].
type CommandMatch[T any] struct {
	Command Command
	Value   T
	// At holds the byte offsets of the match in the name. It is empty if an alias matched or
	// the query was empty.
	At []int
}

// Find returns the commands that match query, best first. An empty query returns all of
// them, the most recently used first.
func (c *Commands[T]) Find(query string) []CommandMatch[T] {
	matches := c.rank(query, nil)
	out := make([]CommandMatch[T], len(matches))
	for i, found := range matches {
		out[i] = CommandMatch[T]{Command: found.entry.command.snapshot(), Value: found.entry.value, At: found.match.At}
	}
	return out
}

// Candidates returns the matches as rows for a [Completion]. detail may be nil. It
// returns the text at the right edge of a row, which is searched after names and
// aliases, and must be pure.
func (c *Commands[T]) Candidates(query string, detail func(Command) string) []Candidate {
	matches := c.rank(query, detail)
	rows := make([]Candidate, len(matches))
	for i, found := range matches {
		row := Candidate{Text: found.entry.command.Name, Detail: found.detail}
		if found.rank == visibleDetail {
			row.DetailMatches = found.match.At
		} else {
			row.LabelMatches = found.match.At
		}
		rows[i] = row
	}
	return rows
}

func (c *Commands[T]) rank(query string, detail func(Command) string) []rankedCommand[T] {
	var matches []rankedCommand[T]
	if query == "" {
		matches = make([]rankedCommand[T], 0, len(c.list))
	}
	matcher := fuzzy.NewMatcher(query)
	exact := c.index[query]
	for _, entry := range c.list {
		var description string
		if detail != nil {
			description = detail(entry.command.snapshot())
		}
		m, ok := matchCommand(&matcher, entry, description)
		if !ok {
			continue
		}
		if entry == exact {
			m.rank = exactSpelling
		}
		m.recency = c.recency(entry)
		matches = append(matches, m)
	}
	slices.SortStableFunc(matches, rankedCommand[T].compare)
	return matches
}

type commandRank uint8

const (
	exactSpelling commandRank = iota
	visibleName
	hiddenAlias
	visibleDetail
)

func (c *Commands[T]) recency(entry *registeredCommand[T]) uint8 {
	var weight uint8 = maxRecentCommands
	for _, used := range c.used {
		if used == entry {
			return weight
		}
		weight--
	}
	return 0
}

type rankedCommand[T any] struct {
	entry   *registeredCommand[T]
	detail  string
	match   fuzzy.Match
	recency uint8
	rank    commandRank
}

// matchCommand highlights the name, even if a hidden alias matched better.
func matchCommand[T any](q *fuzzy.Matcher, entry *registeredCommand[T], detail string) (rankedCommand[T], bool) {
	cmd := &entry.command
	m := rankedCommand[T]{entry: entry, detail: detail, rank: visibleName}
	if name, ok := q.Score(cmd.Name); ok {
		m.match = name
		return m, true
	}
	if score, ok := q.BestScore(cmd.Aliases); ok {
		m.rank, m.match.Score = hiddenAlias, score
		return m, true
	}
	if detail == "" {
		return rankedCommand[T]{}, false
	}
	hit, ok := q.Score(detail)
	if !ok {
		return rankedCommand[T]{}, false
	}
	m.rank, m.match = visibleDetail, hit
	return m, true
}

func (a rankedCommand[T]) compare(b rankedCommand[T]) int {
	return cmp.Or(cmp.Compare(a.rank, b.rank), cmp.Compare(b.match.Score, a.match.Score), cmp.Compare(b.recency, a.recency))
}

// owned copies the text, which may be a small part of a long string.
func (c Command) owned() Command {
	c = c.snapshot()
	c.Name = strings.Clone(c.Name)
	c.Title = strings.Clone(c.Title)
	for i := range c.Aliases {
		c.Aliases[i] = strings.Clone(c.Aliases[i])
	}
	return c
}

// snapshot copies the aliases, which the caller may change.
func (c Command) snapshot() Command {
	c.Aliases = slices.Clone(c.Aliases)
	return c
}
