// Package known holds a value together with whether it is known.
package known

// Value is unknown when it is zero.
type Value[T any] struct {
	value T
	ok    bool
}

func Of[T any](value T) Value[T] { return Value[T]{value: value, ok: true} }

func (v Value[T]) Get() (T, bool) { return v.value, v.ok }

func Is[T comparable](v Value[T], want T) bool {
	got, ok := v.Get()
	return ok && got == want
}
