package card

import "github.com/Tangerg/oolong/ui/core/grid"

type Card[T any] struct{ Label string }

func (c *Card[T]) Draw(view grid.View) { view.Text(0, 0, c.Label, grid.Style{}) }

func (Card[Item]) HeightForWidth(int) int { return 1 }
