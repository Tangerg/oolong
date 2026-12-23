// Package identity marks values that must stay behind one pointer and recognizes nil
// implementations.
package identity

import (
	"reflect"
	"sync"
)

// NoCopy marks a struct for go vet, which follows the element type. It takes no space and
// adds no methods. A NoCopy must not be copied after first use.
type NoCopy [0]sync.Mutex

// IsNil reports whether implementation is nil or an interface that holds a nil value.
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
