package kit

// memo keeps the last value and its key. Assign the zero value to drop it, which leaves
// copies alone.
type memo[K comparable, V any] struct {
	key   K
	value V
	valid bool
}

func (m *memo[K, V]) get(key K, derive func() V) V {
	if !m.valid || m.key != key {
		m.key, m.value, m.valid = key, derive(), true
	}
	return m.value
}
