package fifo

import "testing"

func TestQueuePreservesOrderAcrossPopAndDiscard(t *testing.T) {
	var queue Queue[int]
	for value := range 6 {
		queue.Push(value)
	}
	if got, ok := queue.Pop(); !ok || got != 0 {
		t.Fatalf("Pop = %d, %t; want 0, true", got, ok)
	}
	queue.Discard(3)
	if got, ok := queue.Pop(); !ok || got != 4 {
		t.Fatalf("Pop after Discard = %d, %t; want 4, true", got, ok)
	}
	if got := queue.Len(); got != 1 {
		t.Fatalf("Len = %d, want 1", got)
	}
	queue.Discard(-1)
	if got := queue.At(0); got != 5 {
		t.Fatalf("first value after negative Discard = %d, want 5", got)
	}
	queue.Discard(99)
	if got, ok := queue.Pop(); ok || got != 0 {
		t.Fatalf("empty Pop = %d, %t; want 0, false", got, ok)
	}
}

func TestQueueReleasesARecededBurst(t *testing.T) {
	type payload struct{ value *int }
	var queue Queue[payload]
	for value := range 4096 {
		queue.Push(payload{value: &value})
	}
	old := queue.items
	queue.Discard(4088)
	for i, item := range old[:4088] {
		if item.value != nil {
			t.Fatalf("removed slot %d still retains its payload", i)
		}
	}
	if queue.Len() != 8 || cap(queue.items) > 80 {
		t.Fatalf("receded queue has len %d cap %d, want 8 and at most 80", queue.Len(), cap(queue.items))
	}

	queue.Clear()
	if queue.Len() != 0 || queue.items != nil || queue.head != 0 {
		t.Fatal("Clear retained queue state")
	}
}

func TestBufferedQueueReusesOnlyClearedSlotsWithinItsLimit(t *testing.T) {
	const limit = 8
	q := Buffered[*int](limit)
	value := 42
	q.Push(&value)
	one := q.items
	got, ok := q.Pop()
	if !ok || got != &value || one[0] != nil {
		t.Fatal("removed entry retained its payload or lost its value")
	}
	q.Push(&value)
	if &one[0] != &q.items[0] {
		t.Fatal("an ordinary push acquired new storage")
	}
	for range 4096 {
		q.Push(&value)
	}
	for q.Len() > 0 {
		q.Pop()
	}
	if q.Capacity() > limit {
		t.Fatalf("empty queue kept capacity %d, limit %d", q.Capacity(), limit)
	}
	for _, slot := range q.items[:cap(q.items)] {
		if slot != nil {
			t.Fatal("reusable slot retained its payload")
		}
	}
	q.Clear()
	if q.Capacity() != 0 {
		t.Fatal("cleared owner retained its buffer")
	}
}
