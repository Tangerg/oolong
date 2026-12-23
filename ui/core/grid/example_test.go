package grid_test

import (
	"fmt"

	"github.com/Tangerg/oolong/ui/core/grid"
)

// Render needs no terminal, so it suits tests and output to a file.
func ExampleRender() {
	rows := grid.Render(20, 3, func(v grid.View) {
		v.Text(0, 0, "oolong", grid.Style{Attr: grid.Bold})
		v.Text(0, 1, "a terminal library", grid.Style{})
	})
	for _, row := range rows {
		fmt.Printf("%q\n", row)
	}
	// Output:
	// "oolong"
	// "a terminal library"
	// ""
}

func ExampleView_Sub() {
	rows := grid.Render(24, 2, func(v grid.View) {
		right := v.Sub(grid.Area(12, 0, 12, 2))
		// (0, 0) is the corner of the view and not of the screen.
		right.Text(0, 0, "right half", grid.Style{})
		// Text outside the view is dropped.
		right.Text(0, 5, "below", grid.Style{})
	})
	for _, row := range rows {
		fmt.Printf("%q\n", row)
	}
	// Output:
	// "            right half"
	// ""
}

// A wide character needs both of its columns, or it is not drawn.
func ExampleView_Text() {
	rows := grid.Render(5, 2, func(v grid.View) {
		v.Text(0, 0, "ab中", grid.Style{})
		v.Text(0, 1, "中中中", grid.Style{})
	})
	for _, row := range rows {
		fmt.Printf("%q\n", row)
	}
	// Output:
	// "ab中"
	// "中中"
}

// EncodeRow uses no absolute position, so its output can be written where the cursor is.
func ExampleEncodeRow() {
	s := grid.NewSurface(12, 1)
	v := s.View()
	n := v.Text(0, 0, "see ", grid.Style{})
	v.Text(n, 0, "docs", grid.Style{Attr: grid.Underline})
	v.Link(n, 0, 4, "https://example.test")

	fmt.Printf("%q\n", grid.EncodeRow(s.Row(0), grid.TrueColor))
	// Output:
	// "\x1b]8;;\x1b\\\x1b[0msee \x1b[0;4m\x1b]8;id=1m24g5mbqf58q;https://example.test\x1b\\docs\x1b]8;;\x1b\\\x1b[0m"
}
