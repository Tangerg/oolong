package suggestions_test

import (
	"testing"

	"github.com/Tangerg/oolong/examples/internal/suggestions"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/kit"
)

func TestRemovingPopupStopsLookupsInTheSurvivingEditor(t *testing.T) {
	editor := kit.NewEditor(kit.EditorConfig{})
	control := editor.Controller()
	var queries []string
	list, popup := suggestions.New(suggestions.Config{
		Editor: editor, Theme: kit.Dark(kit.Unicode()),
		CurrentToken: func() (base.Token, bool) {
			return control.TokenAtCursor(base.Trigger{Prefix: "@"})
		},
		Candidates: func(query string) []base.Candidate {
			queries = append(queries, query)
			return []base.Candidate{{Text: "root"}}
		},
	})
	field := scene.Item{Element: editor.Element()}
	group := scene.NewGroup(scene.GroupConfig{Items: []scene.Item{field, {Element: popup}}})
	root, err := scene.NewRoot(scene.RootConfig{Element: group.Element()})
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	control.SetText("@r")
	if !list.Open() {
		t.Fatal("expected a live offer before removal")
	}
	if err := group.Set(field); err != nil {
		t.Fatal(err)
	}
	root.FlushNotifications()
	if list.Open() {
		t.Fatal("removal kept the previous offer")
	}
	control.SetText("@ro")
	if len(queries) != 1 || queries[0] != "r" {
		t.Fatalf("lookups before and after removal = %q, want only r", queries)
	}
}
