package base

import (
	"reflect"

	"github.com/Tangerg/oolong/ui/core/content"
	"github.com/Tangerg/oolong/ui/core/publication"
	"github.com/Tangerg/oolong/ui/internal/known"
)

// DiscardBefore releases every retained item older than id without publishing it and
// reports how many it released, which is how an owner bounds what it keeps when it
// alone knows which content has settled. The reader keeps their place: rows leaving
// the start leave the scroll offset with them, and a selection touching released
// content ends. Released content of a publishing transcript is never published.
func (t *Transcript) DiscardBefore(id BlockID) int {
	t.assertMutable()
	count := 0
	for count < t.entries.Len() && t.entries.At(count).id < id {
		count++
	}
	for range count {
		t.retireHead(t.headRows())
	}
	// Releasing unfinished content can leave completed content at the front.
	t.RetryPublication()
	return count
}

func (t *Transcript) publicationCount() int {
	if t.closed || t.policy.publisher == nil && t.policy.keepCompleted == 0 {
		return 0
	}
	completed := 0
	for item := range t.entries.Values() {
		if !t.publishable(item) {
			break
		}
		completed++
	}
	return max(completed-t.policy.keepCompleted, 0)
}

func (t *Transcript) publishable(item *TranscriptItem) bool {
	state := item.content().State
	return state == content.Final || (t.policy.publisher == nil || t.policy.publishPartial) && state.Settled()
}

// RetryPublication offers the completed prefix again after a content-side
// prerequisite, such as width-specific layout, becomes ready. The publisher
// subscription already retries transport capacity. Call this on the UI owner.
func (t *Transcript) RetryPublication() {
	count := t.publicationCount()
	if count == 0 {
		return
	}
	t.assertMutable()
	for range count {
		if t.policy.publisher == nil {
			t.retireHead(t.headRows())
			continue
		}
		item := t.entries.At(0)
		rows := t.headRows()
		var receipt publication.Receipt
		var err error
		t.element.ReadOnly(func() { receipt, err = t.policy.publisher.TryPublish(item.content().Body) })
		if err != nil {
			if item.setRefusal(err) {
				t.element.Invalidate()
			}
			return
		}
		item.receipt, item.err = known.Of(receipt), nil
		t.retireHead(rows)
	}
}

func (i *TranscriptItem) setRefusal(err error) bool {
	switch err {
	case publication.ErrCapacity, publication.ErrLayoutNotReady: //nolint:errorlint // A wrapped wait reason may also carry a terminal failure.
		err = nil
	}
	// Match the entire refusal. Removing one cause from a joined error is
	// observable, and custom publishers can return noncomparable values.
	if (err == nil || reflect.ValueOf(err).Comparable()) && i.err == err { //nolint:errorlint // Refusal identity, not membership in its cause chain.
		return false
	}
	i.err = err
	return true
}

// headRows reads the committed height of the oldest item. Retirement advances the
// origin within that checked row space. An unmeasured item contributes zero rows.
func (t *Transcript) headRows() int {
	_, rows, _ := t.geometry.Value().Extent(t.entries.At(0).id)
	return rows
}

// retireHead releases the oldest item. Every owner of a position moves with it in
// one step, so scroll, selection and sticky furniture never describe content the
// transcript no longer holds.
func (t *Transcript) retireHead(rows int) {
	item := t.entries.At(0)
	t.startRow += rows
	restoring := t.scroll.revealPending(t.restore.request)
	t.scroll.discard(rows)
	if restoring {
		t.restore.request = t.scroll.reveal
	}
	t.selection.discardBefore(item.id + 1)
	item.retire()
	t.entries.Discard(1)
	t.sticky.discardBefore(t.FirstBlock())
	t.changed()
	if t.policy.retired != nil {
		t.element.ReadOnly(func() { t.policy.retired(item.id) })
	}
}
