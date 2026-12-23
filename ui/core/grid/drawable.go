package grid

import (
	"context"

	"github.com/Tangerg/oolong/ui/internal/identity"
)

// Drawable measures its height at a width and draws into exactly that space.
type Drawable interface {
	Draw(view View)
	HeightForWidth(width int) int
}

// IsNilDrawable reports whether body is nil or holds a nil value.
func IsNilDrawable(body Drawable) bool {
	return identity.IsNil(body)
}

// WidthPreparer is a body whose layout is slow enough to do on a worker.
// PrepareWidth does the work and can be canceled. PreparedLayout only looks: it
// returns the immutable layout for width, or false if there is none yet.
type WidthPreparer interface {
	PrepareWidth(ctx context.Context, width int) error
	PreparedLayout(width int) (Drawable, bool)
}

// PrepareWidth prepares body at width if it is a [WidthPreparer]. For any other body
// it only reports cancellation.
func PrepareWidth(ctx context.Context, body Drawable, width int) error {
	if preparer, ok := body.(WidthPreparer); ok && !IsNilDrawable(body) {
		return preparer.PrepareWidth(ctx, width)
	}
	return context.Cause(ctx)
}

// PreparedLayout returns body's layout for width without doing any work. A body that
// is not a [WidthPreparer] is its own layout.
func PreparedLayout(body Drawable, width int) (Drawable, bool) {
	if preparer, ok := body.(WidthPreparer); ok && !IsNilDrawable(body) {
		return preparer.PreparedLayout(width)
	}
	return body, true
}
