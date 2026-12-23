package input_test

import (
	"fmt"

	"github.com/Tangerg/oolong/ui/core/input"
)

func ExampleKey() {
	handle := func(event input.Event) string {
		switch e := event.(type) {
		case input.Key:
			switch {
			case e.IsRune('c', input.Ctrl):
				return "interrupt"
			case e.Code == input.Enter:
				return "submit"
			case e.Code == input.Character:
				return "typed " + string(e.Rune)
			}
		case input.Resize:
			return fmt.Sprintf("resized to %dx%d", e.Width, e.Height)
		}
		return "ignored"
	}

	fmt.Println(handle(input.Key{Rune: 'c', Mods: input.Ctrl}))
	fmt.Println(handle(input.Key{Code: input.Enter}))
	fmt.Println(handle(input.Key{Rune: 'a'}))
	fmt.Println(handle(input.Resize{Width: 80, Height: 24}))
	// Output:
	// interrupt
	// submit
	// typed a
	// resized to 80x24
}

func ExampleParseChord() {
	for _, s := range []string{"ctrl+c", "shift+tab", "f5", "not a key"} {
		chord, ok := input.ParseChord(s)
		if !ok {
			fmt.Printf("%-12q unrecognised\n", s)
			continue
		}
		fmt.Printf("%-12q %s\n", s, chord)
	}
	// Output:
	// "ctrl+c"     ctrl+c
	// "shift+tab"  shift+tab
	// "f5"         f5
	// "not a key"  unrecognised
}

func ExampleParseKeys() {
	keys, ok := input.ParseKeys("ctrl+x ctrl+s")
	fmt.Println(ok, len(keys), keys)
	// Output:
	// true 2 ctrl+x ctrl+s
}
