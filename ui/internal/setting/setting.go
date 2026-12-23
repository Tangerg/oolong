// Package setting assigns a value to a control or its look and invalidates it only if the
// value changed.
package setting

import "strings"

// Owner is the element that a setting belongs to.
type Owner interface {
	CheckMutation() error
	Invalidate()
}

// Assign stores value and invalidates owner, unless value is what field already holds. It
// panics when owner refuses mutation.
func Assign[T comparable](owner Owner, field *T, value T) {
	assign(owner, field, value, nil)
}

// AssignText is [Assign] for text. It keeps its own copy, because the caller's may be part of
// a larger string.
func AssignText(owner Owner, field *string, value string) {
	assign(owner, field, value, strings.Clone)
}

func assign[T comparable](owner Owner, field *T, value T, clone func(T) T) {
	if err := owner.CheckMutation(); err != nil {
		panic(err)
	}
	if *field == value {
		return
	}
	if clone != nil {
		value = clone(value)
	}
	*field = value
	owner.Invalidate()
}

// Replace is [Assign] for a value that cannot be compared, such as a callback. It always
// invalidates owner.
func Replace[T any](owner Owner, field *T, value T) {
	if err := owner.CheckMutation(); err != nil {
		panic(err)
	}
	*field = value
	owner.Invalidate()
}
