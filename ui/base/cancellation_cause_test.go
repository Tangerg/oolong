package base_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/scene"
)

func TestValueRequestsAndSearchPreserveCancellationCause(t *testing.T) {
	cause := errors.New("request owner ended")
	ctx, cancel := context.WithCancelCause(t.Context())
	cancel(cause)
	owner := base.NewValue(base.ValueConfig[bool]{})
	if state, err := owner.Request(ctx, true); !errors.Is(err, cause) || state != scene.Unchanged || owner.Get() {
		t.Errorf("a cancelled request = %v, %v and left %v in force", state, err, owner.Get())
	}
	if _, err := base.Scan(ctx, base.ScanConfig{Query: "query"}); !errors.Is(err, cause) {
		t.Errorf("search cancellation = %v", err)
	}
}
