// Package identity describes pointer-owned values and recognizes absent implementations.
package identity

import (
	"reflect"
	"sync"
)

// NoCopy marks a pointer-owned value. A NoCopy must not be copied after first
// use. The zero-length array carries no mutex storage or methods, while go vet
// follows its element type when checking assignments.
type NoCopy [0]sync.Mutex

// IsNil recognizes an absent implementation even when its interface has a dynamic type.
func IsNil(implementation any) bool {
	if implementation == nil {
		return true
	}
	value := reflect.ValueOf(implementation)
	switch value.Kind() {
	case reflect.Chan, reflect.Func, reflect.Map, reflect.Pointer, reflect.Slice:
		return value.IsNil()
	default:
		return false
	}
}
