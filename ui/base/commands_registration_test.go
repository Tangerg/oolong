package base_test

import (
	"reflect"
	"slices"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
)

func TestCommandsRefuseConflictingSpellingsBeforeChangingTheRegistry(t *testing.T) {
	for _, test := range []struct {
		name    string
		command base.Command
	}{
		{"name overlaps alias", base.Command{Name: "shared"}},
		{"alias overlaps name", base.Command{Name: "third", Aliases: []string{"first"}}},
		{"alias overlaps alias", base.Command{Name: "third", Aliases: []string{"shared"}}},
		{"replacement overlaps alias", base.Command{Name: "second", Aliases: []string{"unused", "shared"}}},
		{"empty alias", base.Command{Name: "third", Aliases: []string{""}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			var commands base.Commands[int]
			commands.Add(base.Command{Name: "first", Aliases: []string{"shared"}}, 1)
			commands.Add(base.Command{Name: "second", Aliases: []string{"alternate"}}, 2)
			commands.Used("second")
			before := commands.Find("")
			rejected := false
			func() {
				defer func() { rejected = recover() != nil }()
				commands.Add(test.command, 3)
			}()
			if !rejected {
				t.Error("registration admitted a conflicting or empty spelling")
			}
			if !reflect.DeepEqual(commands.Find(""), before) {
				t.Error("refused registration changed descriptors or recency")
			}
			for _, spelling := range []string{"first", "shared", "second", "alternate"} {
				_, value, ok := commands.Lookup(spelling)
				want := 1
				if spelling == "second" || spelling == "alternate" {
					want = 2
				}
				if !ok || value != want {
					t.Errorf("Lookup(%q) = %d, %t; want %d", spelling, value, ok, want)
				}
			}
			for _, spelling := range []string{"third", "unused", ""} {
				if _, _, ok := commands.Lookup(spelling); ok {
					t.Errorf("refused registration exposed %q", spelling)
				}
			}
		})
	}
}

func TestCommandSpellingsTransferAfterTheirOwnerReleasesThem(t *testing.T) {
	var commands base.Commands[int]
	commands.Add(base.Command{Name: "old", Aliases: []string{"current"}}, 1)
	commands.Add(base.Command{Name: "old"}, 1)
	commands.Add(base.Command{Name: "current"}, 2)
	if command, value, ok := commands.Lookup("current"); !ok || command.Name != "current" || value != 2 {
		t.Fatalf("released spelling did not transfer: %+v, %d, %t", command, value, ok)
	}
	commands.Remove("current")
	if _, _, ok := commands.Lookup("current"); ok {
		t.Fatal("removing the new owner revived an older meaning")
	}
	if _, value, ok := commands.Lookup("old"); !ok || value != 1 {
		t.Fatal("transferring a spelling removed its previous command")
	}
}

func TestExactAliasRanksTheRegistrationAndHighlightsItsVisibleName(t *testing.T) {
	var commands base.Commands[int]
	commands.Add(base.Command{Name: "abc"}, 1)
	commands.Add(base.Command{Name: "a-b", Aliases: []string{"ab"}}, 2)
	if commands.Remove("ab") {
		t.Fatal("removed a command through an alias")
	}
	got := commands.Candidates("ab", nil)
	if len(got) != 2 || got[0].Text != "a-b" || !slices.Equal(got[0].LabelMatches, []int{0, 2}) {
		t.Fatalf("exact alias should rank first with offsets in the visible name, got %+v", got)
	}
	commands.Used("ab")
	commands.Add(base.Command{Name: "a-b", Aliases: []string{"new"}}, 3)
	if _, _, ok := commands.Lookup("ab"); ok {
		t.Fatal("replacement retained its old alias")
	}
	if rows := commands.Find(""); len(rows) != 2 || rows[0].Command.Name != "a-b" {
		t.Fatalf("replacement lost recency: %+v", rows)
	}
	if !commands.Remove("a-b") {
		t.Fatal("failed to remove the replacement")
	}
	if _, _, ok := commands.Lookup("new"); ok {
		t.Fatal("orphaned alias after removing the replacement")
	}
}
