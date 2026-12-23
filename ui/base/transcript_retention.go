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
	if count != 0 {
		t.RetryPublication()
	}
	return count
}

// PublicationError reports the current refusal blocking permanent output.
// Waiting for capacity, layout or a completed prefix is not a failure.
// An accepted item's receipt owns the eventual write result.
func (t *Transcript) PublicationError() error {
	if t.entries.Len() == 0 {
		return nil
	}
	return t.entries.At(0).refusal()
}

func (t *Transcript) publishable(item *TranscriptItem) bool {
	state := item.content().State
	return state == content.Final || (t.policy.publisher == nil || t.policy.publishPartial) && state.Settled()
}

// Only the head supplies the capture. A later item can interrupt the
// completed prefix but cannot change a refusal for the same head.
func (t *Transcript) retryAfter(item *TranscriptItem) {
	head := t.entries.At(0)
	if head != item && head.err != nil {
		if t.BlockIndex(item.id) <= t.policy.keepCompleted && !t.publishable(item) {
			t.recordRefusal(head, nil)
		}
		return
	}
	t.RetryPublication()
}

// RetryPublication offers the completed prefix again after a content-side
// prerequisite, such as width-specific layout, becomes ready. The publisher
// subscription already retries capacity and viewport changes. Call this on the UI owner.
func (t *Transcript) RetryPublication() {
	if t.closed || t.Len() <= t.policy.keepCompleted || t.policy.publisher == nil && t.policy.keepCompleted == 0 {
		return
	}

	// Only the next keepCompleted+1 items can decide the head's eligibility.
	// After each transfer, the trailing items are still known to be complete.
	for ready := 0; ready < t.Len() && t.publishable(t.entries.At(ready)); {
		if ready < t.policy.keepCompleted {
			ready++
			continue
		}
		t.assertMutable()
		if t.policy.publisher != nil && !t.publishHead() {
			return
		}
		t.retireHead(t.headRows())
	}

	// A refreshed body can interrupt the formerly publishable prefix.
	if item := t.ItemAt(0); item != nil && item.err != nil {
		t.assertMutable()
		t.recordRefusal(item, nil)
	}
}

func (t *Transcript) publishHead() (accepted bool) {
	item := t.entries.At(0)
	var receipt publication.Receipt
	var err error
	// An interrupted attempt returned no decision. Do not let a previous
	// refusal suppress the next opportunity to try after recovery.
	defer func() {
		if !accepted {
			t.recordRefusal(item, err)
		}
	}()
	t.element.ReadOnly(func() { receipt, err = t.policy.publisher.TryPublish(item.Body()) })
	if err != nil {
		return false
	}
	item.receipt, item.err = known.Of(receipt), nil
	return true
}

func (t *Transcript) recordRefusal(item *TranscriptItem, err error) {
	old := item.refusal()
	item.err = err
	current := item.refusal()
	// Match the entire refusal. Removing one cause from a joined error is
	// observable, and custom publishers can return noncomparable values.
	if current != nil && !reflect.ValueOf(current).Comparable() || current != old { //nolint:errorlint // Compare identity, not the cause chain.
		t.element.Invalidate()
	}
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
	t.changed(t.next)
	if t.policy.retired != nil {
		t.element.ReadOnly(func() { t.policy.retired(item.id) })
	}
}
