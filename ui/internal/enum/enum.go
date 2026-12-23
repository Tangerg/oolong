// Package enum names enumerated values for their String methods.
package enum

import "strconv"

// Name returns names[value], or kind(value) for a value without a name.
func Name[T ~uint8 | ~uint16](names []string, value T, kind string) string {
	if int(value) < len(names) && names[value] != "" {
		return names[value]
	}
	return kind + "(" + strconv.Itoa(int(value)) + ")"
}
