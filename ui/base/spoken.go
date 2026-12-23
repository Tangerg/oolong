package base

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// ErrReplyUnavailable marks a reply that repeating or correcting the spoken
// input cannot complete. Its owner may already have applied or started the
// requested effect; an adapter must stop rather than repeat or roll it back.
var ErrReplyUnavailable = errors.New("base: reply unavailable")

// Spoken is a [Control] that can also be answered in words, without a scene.
type Spoken interface {
	// Ask puts a question about label in words, with what may be answered.
	Ask(label string) string
	// Reply takes an answer in words. One the control cannot read or does not offer
	// changes nothing and can be corrected. [ErrReplyUnavailable] reports what no other
	// words would help with.
	Reply(said string) error
}

var (
	_ Spoken = (*Editor)(nil)
	_ Spoken = (*Slider)(nil)
	_ Spoken = (*Select[struct{}])(nil)
	_ Spoken = (*MultiSelect[struct{}])(nil)
)

// Ask adds the placeholder to the question.
func (e *Editor) Ask(label string) string { return askWithin(label, e.placeholder) }

// Reply replaces the text.
func (e *Editor) Reply(said string) error {
	e.SetText(said)
	return nil
}

// Ask adds the bounds to the question.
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

// Ask lists the options, numbered when each has a line of its own.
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

// Reply takes the number or the label of an option, whichever [Select.Ask] offers.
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

// Reply takes numbers or labels, separated by commas. A reply that is exactly one
// label is that choice even when the label itself contains a comma. Nothing at all
// takes nothing, which is how a reader says they want none of them.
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

// askWithin puts what may be answered in brackets after the question.
func askWithin(label, answers string) string {
	if answers == "" {
		return label
	}
	return label + " (" + answers + ")"
}

// named is the option a reply means. A number counts only where the question numbered
// its options.
func (c *choices[T]) named(said string) (int, error) {
	if c.across() {
		return chooseLabel(strings.TrimSpace(said), c.items)
	}
	return choose(said, c.items)
}

// choose reads a reply as a label or a 1-based number. A label said exactly is
// what was meant, so it wins over the number it might also be; a numeral that is
// one choice's number and another choice's label cannot be settled and is refused.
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

// naming is what a spoken label reached: the option whose label it is, the first one
// it is the beginning of, and whether either was reached more than once.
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

// Fold-equivalent runes can have different UTF-8 widths, so the prefix boundary counts runes.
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
