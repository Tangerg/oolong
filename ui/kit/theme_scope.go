package kit

import (
	"maps"
	"reflect"
	"slices"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/identity"
	"github.com/Tangerg/oolong/ui/internal/weakset"
)

// ThemeSnapshot is one immutable palette and the application theme version that
// produced it. Scope overrides are resolved before returning it.
type ThemeSnapshot struct {
	Palette  Theme
	Revision uint64
}

// ThemeOwner is the only mutable application palette. Updates run on the UI owner
// turn, wake every attached consumer, and are rejected during scene presentation.
// A ThemeOwner must not be copied after first use.
type ThemeOwner struct {
	_         identity.NoCopy
	palette   Theme
	revision  uint64
	consumers weakset.Set[themeConsumer]
}

// NewThemeOwner installs the application's initial palette. A zero palette keeps
// terminal default colours; it is a complete palette, not an absent configuration.
func NewThemeOwner(initial Theme) *ThemeOwner {
	return &ThemeOwner{palette: initial, revision: 1}
}

// Scope is the application's immutable root theme scope.
func (o *ThemeOwner) Scope() *ThemeScope { return &ThemeScope{owner: o} }

// Scope is a palette source that never changes: the root scope of a private owner
// no one else can set. Pass it to a live skin that keeps one fixed palette.
func (t Theme) Scope() *ThemeScope { return NewThemeOwner(t).Scope() }

// Revision advances exactly once per changed application palette.
func (o *ThemeOwner) Revision() uint64 { return o.revision }

// Set changes the application palette and invalidates all live consumers. It
// returns false for an identical palette. It panics before changing any state if
// one of its consumers is being painted, observed, or has a pending scene frame.
func (o *ThemeOwner) Set(palette Theme) bool {
	if o.palette == palette {
		return false
	}
	live := o.consumers.Live()
	for _, consumer := range live {
		if err := consumer.element.CheckMutation(); err != nil {
			panic(err)
		}
	}
	o.palette = palette
	o.revision++
	// Register every wake before a scene predicate can interrupt publication.
	for _, consumer := range slices.Backward(live) {
		defer consumer.element.Invalidate()
	}
	return true
}

// ThemeScope is an immutable branch of the application's token cascade. Pass the
// same scope to a composed subtree; With creates a more specific branch without
// copying mutable theme state. Behaviour and interaction eligibility are never
// theme tokens.
//
// Use [ThemeOwner.Scope] for a live palette and [Theme.Scope] for a fixed one.
// A nil scope in a skin configuration selects terminal defaults. A non-nil
// scope without an owner, such as &ThemeScope{}, causes the constructor to panic.
type ThemeScope struct {
	owner  *ThemeOwner
	tokens map[int]reflect.Value
}

// With creates a child scope. Explicit zero styles are retained, so an override
// can deliberately restore terminal defaults. The caller's pointers are copied.
func (s *ThemeScope) With(override ThemeOverride) *ThemeScope {
	tokens := make(map[int]reflect.Value, len(s.tokens))
	maps.Copy(tokens, s.tokens)
	fields := reflect.ValueOf(override)
	for i := range fields.NumField() {
		if token := fields.Field(i); !token.IsNil() {
			// Both types instantiate ThemeRoles in the same field order. Boxing
			// the value detaches it from the caller's settings before storage.
			tokens[i] = reflect.ValueOf(token.Elem().Interface())
		}
	}
	return &ThemeScope{owner: s.owner, tokens: tokens}
}

// Snapshot resolves the current application palette through this branch in
// application, parent scope, then child scope order. It has no side effects.
func (s *ThemeScope) Snapshot() ThemeSnapshot {
	snapshot := ThemeSnapshot{Palette: s.owner.palette, Revision: s.owner.revision}
	if len(s.tokens) > 0 {
		palette := reflect.ValueOf(&snapshot.Palette).Elem()
		for role, value := range s.tokens {
			palette.Field(role).Set(value)
		}
	}
	return snapshot
}

type themeConsumer struct{ element scene.Element }

type appearance struct {
	scope    ThemeScope
	consumer *themeConsumer
}

// Copy the scope so reassigning the caller's handle cannot change the owner of
// an existing skin.
func newAppearance(scope *ThemeScope) appearance {
	if scope == nil {
		scope = Theme{}.Scope()
	}
	if scope.owner == nil {
		panic("kit: theme scope has no owner")
	}
	return appearance{scope: *scope}
}

func (a *appearance) bind(element scene.Element) {
	a.consumer = &themeConsumer{element: element}
	a.scope.owner.retain(a.consumer)
}

// paintRow fills a selected list row with its band and returns the style the
// row's text is drawn with. Every list skin shares this one selection policy, so
// a row reads as selected the same way wherever it is shown.
func (a *appearance) paintRow(view grid.View, selected bool) grid.Style {
	palette := a.palette()
	if !selected {
		return palette.Text
	}
	view.Fill(view.Bounds(), palette.Selection)
	return palette.Text.Merge(palette.Selection)
}

func (a *appearance) palette() Theme {
	return a.scope.Snapshot().Palette
}

func (o *ThemeOwner) retain(consumer *themeConsumer) { o.consumers.Add(consumer) }
