package base_test

import (
	"slices"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
)

// A replacement that names one option twice cannot say which of them an answer means,
// so the field keeps the options and the answer it had.
func TestOptionsThatShareAKeyAreRefusedWhole(t *testing.T) {
	one := base.NewSelect(base.SelectConfig[int]{Options: numbered("a", "b"), Initial: "b"})
	many := base.NewMultiSelect(base.MultiSelectConfig[int]{Options: numbered("a", "b"), Initial: []string{"b"}})
	for name, field := range map[string]interface {
		base.Field
		SetOptions(options []base.Option[int])
		Options() []base.Option[int]
	}{"select": one, "multi-select": many} {
		t.Run(name, func(t *testing.T) {
			before := field.Revision()
			for _, options := range [][]base.Option[int]{
				numbered("b", "c", "b"),
				{{Key: "b", Label: "first"}, {Label: "b"}},
			} {
				if configurationFailure(func() { field.SetOptions(options) }) == nil {
					t.Fatalf("options %+v were accepted", options)
				}
			}
			if chosenValue(one) != 1 || !slices.Equal(many.Taken(), []int{1}) || field.Revision() != before ||
				!slices.Equal(field.Options(), numbered("a", "b")) {
				t.Fatalf("refused options left %+v at revision %d, want %d", field.Options(), field.Revision(), before)
			}
		})
	}
}

// numbered are options whose values are their places.
func numbered(labels ...string) []base.Option[int] {
	options := make([]base.Option[int], len(labels))
	for i, label := range labels {
		options[i] = base.Option[int]{Label: label, Value: i}
	}
	return options
}
