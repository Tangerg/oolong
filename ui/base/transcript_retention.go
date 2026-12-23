package base

import (
	"reflect"

	"github.com/Tangerg/oolong/ui/core/content"
	"github.com/Tangerg/oolong/ui/core/publication"
	"github.com/Tangerg/oolong/ui/internal/known"
)

// DiscardBefore drops the items before id without publishing them and returns how many
// there were. The user's place in the rest does not move. A selection that touches a
// dropped item ends.
func (t *Transcript) DiscardBefore(id BlockID) int {
	t.assertMutable()
	count := 0
	for count < t.entries.Len() && t.entries.At(count).id < id {
		count++
	}
	for range count {
		t.retireHead(t.headRows())
	}
	// An unfinished item may have held back the completed ones behind it.
	if count != 0 {
		t.RetryPublication()
	}
	return count
}

// PublicationError returns why the first item cannot be published. Waiting for capacity,
// for a layout or for the item to complete is not an error. A failed write is reported by
// the item's receipt.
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

// retryAfter does not offer a refused first item again, since a change behind it cannot
// change the answer. But the change can hold the first item back, and then the refusal no
// longer applies.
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

// RetryPublication offers the completed items again. Call it on the UI goroutine when
// something about the content has become ready, such as a layout for the current width.
// Changes on the publisher's side are noticed without it.
func (t *Transcript) RetryPublication() {
	if t.closed || t.Len() <= t.policy.keepCompleted || t.policy.publisher == nil && t.policy.keepCompleted == 0 {
		return
	}

	// An item may leave when the keepCompleted items behind it are complete too. After
	// that, the first ready items are still known to be complete.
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

	// The first item is no longer offered, so its old refusal does not apply.
	if item := t.ItemAt(0); item != nil && item.err != nil {
		t.assertMutable()
		t.recordRefusal(item, nil)
	}
}

func (t *Transcript) publishHead() (accepted bool) {
	item := t.entries.At(0)
	var receipt publication.Receipt
	var err error
	// A panic in the publisher is no answer, so it also clears the previous refusal.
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
	// Compare the whole error, since a joined one can lose a cause. An error that is not
	// comparable counts as new.
	if current != nil && !reflect.ValueOf(current).Comparable() || current != old { //nolint:errorlint // Compare identity, not the cause chain.
		t.element.Invalidate()
	}
}

// headRows returns the committed height of the first item, or zero if it was never laid
// out.
func (t *Transcript) headRows() int {
	_, rows, _ := t.geometry.Value().Extent(t.entries.At(0).id)
	return rows
}

// retireHead drops the first item and moves the scroll position, the selection and the
// pinned headers along with it.
func (t *Transcript) retireHead(rows int) {
	item := t.entries.At(0)
	t.startRow += rows
	t.scroll.discard(rows)
	t.selection.discardBefore(item.id + 1)
	item.retire()
	t.entries.Discard(1)
	t.sticky.discardBefore(t.FirstBlock())
	t.changed(t.next)
	if t.policy.retired != nil {
		t.element.ReadOnly(func() { t.policy.retired(item.id) })
	}
}
