package grid

import (
	"context"

	"github.com/Tangerg/oolong/ui/internal/identity"
)

// Drawable is passive content that can measure its height at a width and draw into
// exactly that space. Retained content and permanent inline publication share this
// contract. Layout adapters supply the explicit axis measurement separately.
type Drawable interface {
	Draw(view View)
	HeightForWidth(width int) int
}

// IsNilDrawable recognizes absent content across an interface boundary, including
// typed nils. Each consumer decides whether absence is a no-op or a refusal.
func IsNilDrawable(body Drawable) bool {
	return identity.IsNil(body)
}

// WidthPreparer is a rendered body whose layout at one width is expensive enough
// to complete on a worker before the UI owner measures or draws it there.
// PrepareWidth does that work and may be cancelled. PreparedLayout never starts
// work: it returns the immutable projection for width, or false when that width
// is not prepared, so a capture can pin a projection that a later width replaces.
type WidthPreparer interface {
	PrepareWidth(ctx context.Context, width int) error
	PreparedLayout(width int) (Drawable, bool)
}

// PrepareWidth completes body's layout at width when body is a [WidthPreparer].
// Any other body has nothing to prepare, so only cancellation is reported.
func PrepareWidth(ctx context.Context, body Drawable, width int) error {
	if preparer, ok := body.(WidthPreparer); ok && !IsNilDrawable(body) {
		return preparer.PrepareWidth(ctx, width)
	}
	return context.Cause(ctx)
}

// PreparedLayout reads body's projection at width without starting work. A body
// that is not a [WidthPreparer] is its own projection at every width.
func PreparedLayout(body Drawable, width int) (Drawable, bool) {
	if preparer, ok := body.(WidthPreparer); ok && !IsNilDrawable(body) {
		return preparer.PreparedLayout(width)
	}
	return body, true
}
