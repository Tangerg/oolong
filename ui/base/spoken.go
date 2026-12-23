package base

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// ErrReplyUnavailable reports a reply that no other words can complete. Its effect may have
// started already, so it must be neither repeated nor undone.
var ErrReplyUnavailable = errors.New("base: reply unavailable")

// Spoken is a [Control] that can be answered in words, without a scene.
type Spoken interface {
	// Ask returns a question about label that says what may be answered.
	Ask(label string) string
	// Reply takes the answer. One that cannot be read or is not offered changes nothing and
	// may be corrected, except after [ErrReplyUnavailable].
	Reply(said string) error
}

var (
	_ Spoken = (*Editor)(nil)
	_ Spoken = (*Slider)(nil)
	_ Spoken = (*Select[struct{}])(nil)
	_ Spoken = (*MultiSelect[struct{}])(nil)
)

func (e *Editor) Ask(label string) string { return askWithin(label, e.placeholder) }

// Reply replaces the text.
func (e *Editor) Reply(said string) error {
	e.SetText(said)
	return nil
}

func (s *Slider) Ask(label string) string {
	return askWithin(label, fmt.Sprintf("%d to %d", s.minimum, s.maximum))
}

// Reply takes a whole number within the bounds.
func (s *Slider) Reply(said string) error {
	value, err := strconv.Atoi(strings.TrimSpace(said))
	if err != nil {
		return fmt.Errorf("%q is not a whole number", said)
	}
	if !s.admits(value) {
		return fmt.Errorf("%d is not between %d and %d", value, s.minimum, s.maximum)
	}
	return s.owner.reply(value)
}

func (c *choices[T]) Ask(label string) string {
	if len(c.items) == 0 {
		return label
	}
	names := make([]string, len(c.items))
	for i, option := range c.items {
		names[i] = option.Label
		if !c.across() {
			names[i] = fmt.Sprintf("%d) %s", i+1, option.Label)
		}
	}
	if c.across() {
		return askWithin(label, strings.Join(names, "/"))
	}
	return label + ": " + strings.Join(names, " ")
}

// Reply takes the label of an option, or its number if [Select.Ask] shows one.
func (s *Select[T]) Reply(said string) error {
	at, err := s.named(said)
	if err != nil {
		return err
	}
	return s.owner.reply(s.items[at].Value)
}

func (m *MultiSelect[T]) Ask(label string) string {
	return m.choices.Ask(label) + " — several, separated by commas"
}

// Reply takes labels or numbers separated by commas. An empty reply takes no option. A
// label that contains a comma counts as one if it is the whole reply.
func (m *MultiSelect[T]) Reply(said string) error {
	requireMutable(m.element)
	parts := strings.Split(said, ",")
	if named := namedBy(strings.TrimSpace(said), m.items); named.exact >= 0 && !named.ambiguousExact {
		parts = []string{said}
	}
	var taken []int
	for _, part := range parts {
		if strings.TrimSpace(part) == "" {
			continue
		}
		at, err := m.named(part)
		if err != nil {
			return err
		}
		taken = append(taken, at)
	}
	slices.Sort(taken)
	taken = slices.Compact(taken)
	if !m.admits(len(taken)) {
		return fmt.Errorf("at most %d may be chosen", m.limit)
	}
	m.store(taken)
	return nil
}

func askWithin(label, answers string) string {
	if answers == "" {
		return label
	}
	return label + " (" + answers + ")"
}

// named accepts a number only if the question has numbered the options.
func (c *choices[T]) named(said string) (int, error) {
	if c.across() {
		return chooseLabel(strings.TrimSpace(said), c.items)
	}
	return choose(said, c.items)
}

// choose prefers an exact label to a number. It refuses a number that is also the label of
// another option.
func choose[T comparable](said string, options []Option[T]) (int, error) {
	said = strings.TrimSpace(said)
	n, err := strconv.Atoi(said)
	if err != nil {
		return chooseLabel(said, options)
	}
	named := namedBy(said, options)
	numbered := n >= 1 && n <= len(options)
	switch {
	case named.ambiguousExact:
		return 0, fmt.Errorf("%q names more than one choice", said)
	case named.exact >= 0 && numbered && named.exact != n-1:
		return 0, fmt.Errorf("%q is the number of one choice and the label of another", said)
	case named.exact >= 0:
		return named.exact, nil
	case !numbered:
		return 0, fmt.Errorf("there is no choice %d", n)
	default:
		return n - 1, nil
	}
}

func chooseLabel[T comparable](said string, options []Option[T]) (int, error) {
	if said == "" {
		return 0, errors.New("nothing was said")
	}
	switch named := namedBy(said, options); {
	case named.ambiguousExact:
		return 0, fmt.Errorf("%q names more than one choice", said)
	case named.exact >= 0:
		return named.exact, nil
	case named.ambiguousPrefix:
		return 0, fmt.Errorf("%q could be more than one of them", said)
	case named.prefix < 0:
		return 0, fmt.Errorf("%q is not one of the choices", said)
	default:
		return named.prefix, nil
	}
}

// naming holds the first option whose label equals what was said, and the first whose label
// begins with it.
type naming struct {
	exact, prefix                   int
	ambiguousExact, ambiguousPrefix bool
}

func namedBy[T comparable](said string, options []Option[T]) naming {
	found := naming{exact: -1, prefix: -1}
	for i, option := range options {
		switch {
		case strings.EqualFold(option.Label, said):
			if found.exact >= 0 {
				found.ambiguousExact = true
				continue
			}
			found.exact = i
		case hasFoldPrefix(option.Label, said):
			if found.prefix >= 0 {
				found.ambiguousPrefix = true
				continue
			}
			found.prefix = i
		}
	}
	return found
}

// hasFoldPrefix counts runes, because letters that differ only in case can differ in bytes.
func hasFoldPrefix(value, prefix string) bool {
	end := 0
	for range prefix {
		if end == len(value) {
			return false
		}
		_, size := utf8.DecodeRuneInString(value[end:])
		end += size
	}
	return strings.EqualFold(value[:end], prefix)
}
