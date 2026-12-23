package base_test

import (
	"strings"

	"github.com/Tangerg/oolong/ui/base"
)

// itself reads a string item as what it says.
func itself(item string) string { return item }

// shownItems are the items that have a row, top to bottom.
func shownItems[T any](rows interface {
	Shown() int
	At(row int) (T, bool)
},
) []T {
	items := make([]T, rows.Shown())
	for at := range items {
		items[at], _ = rows.At(at)
	}
	return items
}

// outline configures a tree of names, each as deep as the spaces before it.
func outline(items ...string) base.TreeConfig[string] {
	return base.TreeConfig[string]{
		Items: items, Key: strings.TrimSpace, Text: strings.TrimSpace,
		Depth: func(item string) int { return len(item) - len(strings.TrimLeft(item, " ")) },
	}
}
