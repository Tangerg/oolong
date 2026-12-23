package kit

import (
	"maps"
	"reflect"
	"slices"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/identity"
	"github.com/Tangerg/oolong/ui/internal/weakset"
)

// ThemeSnapshot is a resolved theme and the revision of its [ThemeOwner].
type ThemeSnapshot struct {
	Theme    Theme
	Revision uint64
}

// ThemeOwner holds the theme of the application. Use it on the UI goroutine. A ThemeOwner
// must not be copied after first use.
type ThemeOwner struct {
	_        identity.NoCopy
	theme    Theme
	revision uint64
	skins    weakset.Set[appearance]
}

func NewThemeOwner(initial Theme) *ThemeOwner {
	return &ThemeOwner{theme: initial, revision: 1}
}

func (o *ThemeOwner) Scope() *ThemeScope { return &ThemeScope{owner: o} }

// Scope returns a scope whose theme never changes.
func (t Theme) Scope() *ThemeScope { return NewThemeOwner(t).Scope() }

// Revision grows by one with each new theme.
func (o *ThemeOwner) Revision() uint64 { return o.revision }

// Set changes the theme and draws all components again. It returns false for the same
// theme. It panics while one of their scenes is being drawn or observed, and then nothing
// has changed.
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
	// Deferred, so that a panic in one wake does not keep the other components from being
	// drawn again.
	for _, skin := range slices.Backward(live) {
		defer skin.element.Invalidate()
	}
	return true
}

// ThemeScope is a theme with overrides for a part of the interface. Get one from
// [ThemeOwner.Scope], or from [Theme.Scope] for a fixed theme, and refine it with
// [ThemeScope.With]. A component without a scope uses the terminal's colors and the [ASCII]
// glyphs. A scope without an owner, such as &ThemeScope{}, makes the constructor panic.
type ThemeScope struct {
	owner  *ThemeOwner
	tokens map[int]reflect.Value
}

// With returns a scope that replaces some roles. A pointer to a zero value restores the
// terminal's default.
func (s *ThemeScope) With(override ThemeOverride) *ThemeScope {
	tokens := make(map[int]reflect.Value, len(s.tokens))
	maps.Copy(tokens, s.tokens)
	fields := reflect.ValueOf(override)
	for i := range fields.NumField() {
		if token := fields.Field(i); !token.IsNil() {
			// Both types have the roles in the same order. Interface copies the value, so
			// that the caller can reuse its variable.
			tokens[i] = reflect.ValueOf(token.Elem().Interface())
		}
	}
	return &ThemeScope{owner: s.owner, tokens: tokens}
}

// Snapshot returns the theme of this scope. The overrides of its parents are applied first.
func (s *ThemeScope) Snapshot() ThemeSnapshot {
	return ThemeSnapshot{Theme: *s.resolve(), Revision: s.owner.revision}
}

// resolve returns the owner's own theme if there are no overrides.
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

// appearance is the resolved theme of one component. The owner replaces it with every
// change.
type appearance struct {
	scope   ThemeScope
	theme   *Theme
	element scene.Element
}

// newAppearance copies the scope, so that the caller can reuse its variable.
func newAppearance(scope *ThemeScope) *appearance {
	if scope == nil {
		scope = Theme{Glyphs: ASCII()}.Scope()
	}
	if scope.owner == nil {
		panic("kit: theme scope has no owner")
	}
	return &appearance{scope: *scope, theme: scope.resolve()}
}

func (a *appearance) Look() base.Look { return a.theme.Look() }

// bind resolves the theme again, because creating the control may have run code that
// changed it.
func (a *appearance) bind(element scene.Element) {
	a.element, a.theme = element, a.scope.resolve()
	a.scope.owner.skins.Add(a)
}
