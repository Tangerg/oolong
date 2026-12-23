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

// ThemeSnapshot is one immutable theme and the revision of the application theme
// that produced it. Scope overrides are resolved before returning it.
type ThemeSnapshot struct {
	Theme    Theme
	Revision uint64
}

// ThemeOwner is the only mutable application theme. Updates run on the UI owner
// turn, wake every attached skin, and are rejected during scene presentation.
// A ThemeOwner must not be copied after first use.
type ThemeOwner struct {
	_        identity.NoCopy
	theme    Theme
	revision uint64
	skins    weakset.Set[appearance]
}

// NewThemeOwner installs the application's initial theme. A zero theme keeps
// terminal default colours; it is a complete theme, not an absent configuration.
func NewThemeOwner(initial Theme) *ThemeOwner {
	return &ThemeOwner{theme: initial, revision: 1}
}

// Scope is the application's immutable root theme scope.
func (o *ThemeOwner) Scope() *ThemeScope { return &ThemeScope{owner: o} }

// Scope is a theme source that never changes: the root scope of a private owner
// no one else can set. Pass it to a live skin that keeps one fixed theme.
func (t Theme) Scope() *ThemeScope { return NewThemeOwner(t).Scope() }

// Revision advances exactly once per changed application theme.
func (o *ThemeOwner) Revision() uint64 { return o.revision }

// Set changes the application theme and invalidates all live skins. It returns
// false for an identical theme. It panics before changing any state if one of its
// skins is being painted, observed, or has a pending scene frame.
func (o *ThemeOwner) Set(theme Theme) bool {
	if o.theme == theme {
		return false
	}
	live := o.skins.Live()
	for _, skin := range live {
		if err := skin.element.CheckMutation(); err != nil {
			panic(err)
		}
	}
	o.theme = theme
	o.revision++
	for _, skin := range live {
		skin.theme = skin.scope.resolve()
	}
	// Register every wake before a scene predicate can interrupt publication.
	for _, skin := range slices.Backward(live) {
		defer skin.element.Invalidate()
	}
	return true
}

// ThemeScope is an immutable branch of the application's token cascade. Pass the
// same scope to a composed subtree; With creates a more specific branch without
// copying mutable theme state. Behaviour and interaction eligibility are never
// theme tokens.
//
// Use [ThemeOwner.Scope] for a live theme and [Theme.Scope] for a fixed one.
// A nil scope in a skin configuration selects terminal default colours and the
// [ASCII] glyphs every terminal can draw. A non-nil scope without an owner, such as
// &ThemeScope{}, causes the constructor to panic.
type ThemeScope struct {
	owner  *ThemeOwner
	tokens map[int]reflect.Value
}

// With creates a child scope. Explicit zero values are retained, so an override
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

// Snapshot resolves the current application theme through this branch in
// application, parent scope, then child scope order. It has no side effects.
func (s *ThemeScope) Snapshot() ThemeSnapshot {
	return ThemeSnapshot{Theme: *s.resolve(), Revision: s.owner.revision}
}

// resolve borrows the owner's own theme unless this branch overrides a role.
func (s *ThemeScope) resolve() *Theme {
	if len(s.tokens) == 0 {
		return &s.owner.theme
	}
	theme := s.owner.theme
	roles := reflect.ValueOf(&theme).Elem()
	for role, value := range s.tokens {
		roles.Field(role).Set(value)
	}
	return &theme
}

// appearance is one skin's branch of the cascade and the theme it resolves to. The
// owner replaces theme with every change, so a paint reads the answer instead of
// walking the cascade again.
type appearance struct {
	scope   ThemeScope
	theme   *Theme
	element scene.Element
}

// Copy the scope so reassigning the caller's handle cannot change the owner of
// an existing skin.
func newAppearance(scope *ThemeScope) *appearance {
	if scope == nil {
		scope = Theme{Glyphs: ASCII()}.Scope()
	}
	if scope.owner == nil {
		panic("kit: theme scope has no owner")
	}
	return &appearance{scope: *scope, theme: scope.resolve()}
}

// bind registers a finished skin. It resolves the theme again, because the behaviour
// it wraps may have run application code that changed the theme.
func (a *appearance) bind(element scene.Element) {
	a.element, a.theme = element, a.scope.resolve()
	a.scope.owner.skins.Add(a)
}

// paintRow fills a selected list row with its band and returns the style the
// row's text is drawn with. Every list skin shares this one selection policy, so
// a row reads as selected the same way wherever it is shown.
func (a *appearance) paintRow(view grid.View, selected bool) grid.Style {
	if !selected {
		return a.theme.Text
	}
	view.Fill(view.Bounds(), a.theme.Selection)
	return a.theme.Text.Merge(a.theme.Selection)
}
