package base_test

import (
	"testing"

	"github.com/Tangerg/oolong/ui/base"
)

func TestAnExactSpokenChoiceWinsOverLongerPrefixes(t *testing.T) {
	field := base.NewSelect(base.SelectConfig[string]{Items: base.Options("good", "goose", "go")})
	if err := field.Reply("go"); err != nil {
		t.Fatalf("Reply: %v", err)
	}
	if field.Value() != "go" {
		t.Fatalf("chosen = %q, want the exact label", field.Value())
	}
}

func TestDuplicateSpokenChoicesAreRefused(t *testing.T) {
	field := base.NewSelect(base.SelectConfig[int]{Items: numbered("same", "same")})
	if err := field.Reply("same"); err == nil {
		t.Fatal("two choices with the same spoken label were guessed between")
	}
}

func TestAnAmbiguousSpokenConfirmationIsRefused(t *testing.T) {
	field := yesOrNo("enable", "enter")
	if err := field.Reply("en"); err == nil {
		t.Fatal("a prefix shared by both answers was guessed")
	}
}

func TestExactConfirmationCanBeAPrefixOfTheOtherAnswer(t *testing.T) {
	field := yesOrNo("on", "once")
	if err := field.Reply("ON"); err != nil || !field.Value() {
		t.Fatalf("exact answer was not accepted: %v", err)
	}
	if err := field.Reply("o"); err == nil {
		t.Fatal("ambiguous abbreviation was accepted")
	}
}

// The options of a question on one line have no numbers beside them.
func TestANumberNamesAnOptionOnlyWhereTheQuestionShowsIt(t *testing.T) {
	field := yesOrNo("yes", "no")
	if err := field.Reply("1"); err == nil {
		t.Fatal("a number nobody was shown chose an answer")
	}
	if err := field.Reply("y"); err != nil || !field.Value() {
		t.Fatalf("the beginning of an answer was refused: %v", err)
	}
}
