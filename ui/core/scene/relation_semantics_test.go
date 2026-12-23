package scene_test

import (
	"errors"
	"testing"

	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func TestARelationDescribesItsChildWhereverTheQueryStarts(t *testing.T) {
	name := "Speed"
	labelled := func(semantic scene.Semantic) scene.Semantic {
		semantic.Name = name
		return semantic
	}
	slider := scene.NewElement(scene.ElementConfig{Semantics: func() scene.Semantic {
		return scene.Semantic{Role: scene.RoleSlider, Value: "3"}
	}})
	silent := scene.NewElement(scene.ElementConfig{})
	group := scene.NewGroup(scene.GroupConfig{Items: []scene.Item{
		{Key: "slider", Element: slider, Describe: labelled},
		{Key: "silent", Element: silent, Describe: labelled},
	}})
	r := root(t, group.Element())
	for _, from := range []scene.Target{{}, slider.Target()} {
		seen, err := r.Observe(scene.Query{Root: from})
		testcheck.NoError(t, err)
		if node := seen.Nodes[0]; node.Name != name || node.Role != scene.RoleSlider || node.Value != "3" {
			t.Fatalf("observed %+v from %v", node.Semantic, from)
		}
	}
	seen, err := r.Observe(scene.Query{Root: silent.Target()})
	testcheck.NoError(t, err)
	if len(seen.Nodes) != 1 || seen.Nodes[0].Name != name {
		t.Fatalf("a described child was not observed: %+v", seen.Nodes)
	}
}

func TestARelationCannotReportWhatOnlyTheSceneKnows(t *testing.T) {
	group := scene.NewGroup(scene.GroupConfig{Items: []scene.Item{{
		Element: scene.NewElement(scene.ElementConfig{}),
		Describe: func(semantic scene.Semantic) scene.Semantic {
			semantic.State |= scene.StateFocused
			return semantic
		},
	}}})
	if _, err := root(t, group.Element()).Observe(scene.Query{}); !errors.Is(err, scene.ErrInvalid) {
		t.Fatalf("observation error = %v, want the claimed focus refused", err)
	}
}
