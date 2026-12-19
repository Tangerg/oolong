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

func (c Command) spellings(yield func(string) bool) {
	if yield(c.Name) {
		slices.Values(c.Aliases)(yield)
	}
}

// Commands ranks named commands by fuzzy match, using recency to break ties.
// An empty query lists recently used commands first. The registry stores and
// returns T by assignment. The caller owns command meaning and execution.
// The zero value is empty. A Commands value must not be copied after first use.
type Commands[T any] struct {
	_ identity.NoCopy

	// The list preserves registration order. Every spelling points to
	// the same registration, including after replacement.
	list  []*registeredCommand[T]
	index map[string]*registeredCommand[T]
	used  []*registeredCommand[T]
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

// Remove forgets the command with canonical name, reporting whether it was there.
// Aliases are lookup spellings rather than identities.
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

// Clear releases every registration and its usage history.
func (c *Commands[T]) Clear() {
	c.list = nil
	c.index = nil
	c.used = nil
}

func (c *Commands[T]) Len() int { return len(c.list) }

// Lookup returns a command snapshot and its caller-owned value for exactly this name or alias.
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
		out[i] = Found{Command: found.command.snapshot(), At: found.match.At}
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
		rows[i] = Candidate{Text: found.command.Name, Detail: found.detail, Matched: found.match.At}
	}
	return rows
}

func (c *Commands[T]) rank(query string, detail func(Command) string) []commandMatch {
	var matches []commandMatch
	if query == "" {
		matches = make([]commandMatch, 0, len(c.list))
	}
	matcher := fuzzy.NewMatcher(query)
	exact := c.index[query]
	for _, entry := range c.list {
		cmd := &entry.command
		var description string
		if detail != nil {
			description = detail(cmd.snapshot())
		}
		m, ok := matchCommand(&matcher, cmd, description)
		if !ok {
			continue
		}
		if entry == exact {
			m.rank = exactSpelling
		}
		if recent := slices.Index(c.used, entry); recent >= 0 {
			m.recency = len(c.used) - recent
		}
		matches = append(matches, m)
	}
	slices.SortStableFunc(matches, commandMatch.compare)
	return matches
}

type commandRank uint8

const (
	exactSpelling commandRank = iota
	visibleName
	hiddenAlias
	visibleDetail
)

type commandMatch struct {
	command *Command
	detail  string
	match   fuzzy.Match
	recency int
	rank    commandRank
}

// The visible name owns the highlights even if an exact alias determines
// rank. Matches on hidden aliases contribute a score but no offsets.
func matchCommand(q *fuzzy.Matcher, cmd *Command, detail string) (commandMatch, bool) {
	m := commandMatch{command: cmd, detail: detail, rank: visibleName}
	if name, ok := q.Score(cmd.Name); ok {
		m.match = name
		return m, true
	}
	if score, ok := q.BestScore(cmd.Aliases); ok {
		m.rank, m.match.Score = hiddenAlias, score
		return m, true
	}
	if detail == "" {
		return commandMatch{}, false
	}
	hit, ok := q.Score(detail)
	if !ok {
		return commandMatch{}, false
	}
	for i := range hit.At {
		hit.At[i] += len(cmd.Name) + 1
	}
	m.rank, m.match = visibleDetail, hit
	return m, true
}

func (a commandMatch) compare(b commandMatch) int {
	return cmp.Or(cmp.Compare(a.rank, b.rank), cmp.Compare(b.match.Score, a.match.Score), cmp.Compare(b.recency, a.recency))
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
