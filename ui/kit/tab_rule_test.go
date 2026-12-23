package kit_test

import (
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/gridtest"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
	"github.com/Tangerg/oolong/ui/kit"
)

func TestTabDecorationAndPanelShareOneHeight(t *testing.T) {
	scenes := scenetest.For(t)

	tabs := kit.NewTabs(kit.TabsConfig{Behavior: base.TabsConfig{Items: []base.Tab{{Title: "tab", Content: scenes.Element(kit.Label{Text: "body"})}}}, NoRule: true, Scope: kit.Theme{Glyphs: kit.ASCII()}.Scope()})
	tabs.SetNoRule(false)
	rows := scenes.Paint(10, 4, tabs)
	if !strings.Contains(rows[1], "-") || !strings.Contains(rows[2], "body") || tabs.HeightForWidth(10) != 3 {
		t.Fatalf("rule did not move the panel: rows=%q height=%d", rows, tabs.HeightForWidth(10))
	}
}

func TestTabRuleRepeatsCompleteMulticolumnPatterns(t *testing.T) {
	theme := kit.NewThemeOwner(kit.Theme{})
	tabs := kit.NewTabs(kit.TabsConfig{Scope: theme.Scope()})
	root, err := scene.NewRoot(scene.RootConfig{Element: tabs.Element()})
	testcheck.NoError(t, err)
	defer root.Close()
	var sequence uint64
	for _, tc := range []struct {
		rule string
		want string
	}{
		{rule: "界-", want: "界-界-"},
		{rule: "=-", want: "=-=-=-"},
	} {
		theme.Set(kit.Theme{Glyphs: kit.Glyphs{Rule: tc.rule}})
		rows := gridtest.Paint(6, 2, func(view grid.View) {
			candidate, prepareErr := root.Prepare(view)
			testcheck.NoError(t, prepareErr)
			sequence++
			candidate.Commit(sequence)
			root.Wrote(sequence)
		})
		if rows[1] != tc.want {
			t.Fatalf("rule %q drawn as %q, want %q", tc.rule, rows[1], tc.want)
		}
	}
}
