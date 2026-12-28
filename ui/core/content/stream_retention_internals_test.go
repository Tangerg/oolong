package content

import (
	"testing"

	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func TestCanceledSourceSubscriptionsDoNotAccumulateWithoutSourceChanges(t *testing.T) {
	document, err := NewStreamDocument(StreamConfig{})
	testcheck.NoError(t, err)
	for range 10_000 {
		cancel := document.Subscribe(func(DocumentChange) { t.Fatal("canceled observer was called") })
		cancel()
		cancel()
	}
	if len(document.listeners) != 0 {
		t.Fatalf("retained %d canceled subscriptions on an idle source", len(document.listeners))
	}
	testcheck.NoError(t, document.Append([]byte("later")))
}
