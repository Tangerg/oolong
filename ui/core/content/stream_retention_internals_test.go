package content

import (
	"testing"

	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func TestCancelledSourceSubscriptionsDoNotAccumulateWithoutSourceChanges(t *testing.T) {
	document, err := NewStreamDocument(StreamConfig{})
	testcheck.NoError(t, err)
	for range 10_000 {
		cancel := document.Subscribe(func(DocumentChange) { t.Fatal("cancelled observer was called") })
		cancel()
		cancel()
	}
	if len(document.listeners) != 0 {
		t.Fatalf("retained %d cancelled subscriptions on an idle source", len(document.listeners))
	}
	testcheck.NoError(t, document.Append([]byte("later")))
}
