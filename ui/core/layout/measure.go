package layout

// Measurer reports how much of axis its content needs when it gets across on the other
// one: a height for a width with [Down], a width for a height with [Across].
type Measurer interface {
	Measure(axis Axis, across int) int
}

type MeasureFunc func(axis Axis, across int) int

// MeasureRows measures content that fills any width and needs height(width) rows for it.
// It asks for no width of its own.
func MeasureRows(height func(width int) int) MeasureFunc {
	return func(axis Axis, width int) int {
		if axis == Down {
			return height(width)
		}
		return 0
	}
}

// Measure panics for an invalid axis without calling f.
func (f MeasureFunc) Measure(axis Axis, across int) int {
	if err := axis.Validate(); err != nil {
		panic(err)
	}
	return f(axis, across)
}
