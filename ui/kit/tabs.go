package kit

import (
	"cmp"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/identity"
	"github.com/Tangerg/oolong/ui/internal/setting"
)

// TabsConfig describes [base.Tabs]. PaintTab and StripRows in Behavior must be nil, and a
// zero Gap uses the spacing of this package.
type TabsConfig struct {
	Behavior base.TabsConfig
	Scope    *ThemeScope
	// NoRule leaves out the line below the tabs.
	NoRule bool
}

// Tabs is a [base.Tabs] with a line below the row of tabs. Tabs must not be copied after
// first use.
type Tabs struct {
	_          identity.NoCopy
	appearance *appearance
	noRule     bool
	controller *base.Tabs
}

const defaultTabGap = 2

// NewTabs panics for a PaintTab or StripRows in Behavior and like [base.NewTabs].
func NewTabs(config TabsConfig) *Tabs {
	look := newAppearance(config.Scope)
	requireSkinOwned("tabs Behavior.PaintTab", config.Behavior.PaintTab == nil)
	requireSkinOwned("tabs Behavior.StripRows", config.Behavior.StripRows == nil)
	t := &Tabs{appearance: look, noRule: config.NoRule}
	behavior := config.Behavior
	behavior.Gap = cmp.Or(behavior.Gap, defaultTabGap)
	behavior.StripRows = func() int {
		if t.rule() != "" {
			return 2
		}
		return 1
	}
	behavior.PaintTab = func(frame scene.Frame, tab base.Tab, selected bool) {
		style := t.appearance.theme.Muted
		if selected {
			style = t.appearance.theme.Accent
		}
		text.Of(tab.Title, style).Draw(frame.View, 0, 0)
	}
	t.controller = base.NewTabs(behavior)
	t.controller.Strip().SetPaint(func(frame scene.Frame) {
		text.Of(t.rule(), t.appearance.theme.Border).Tile(frame.View, 1)
	})
	t.appearance.bind(t.Element())
	return t
}

func (t *Tabs) rule() string {
	if t.noRule {
		return ""
	}
	return t.appearance.theme.Glyphs.Rule
}

func (t *Tabs) NoRule() bool { return t.noRule }

func (t *Tabs) SetNoRule(value bool) { setting.Assign(t.Element(), &t.noRule, value) }

func (t *Tabs) Controller() *base.Tabs { return t.controller }

func (t *Tabs) Element() scene.Element {
	return t.controller.Element()
}

func (t *Tabs) HeightForWidth(width int) int {
	return t.controller.HeightForWidth(width)
}
