package keymap_test

import (
	"testing"
	"time"

	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
)

func TestHintsFollowEffectiveBindingsAndPrefixExpiration(t *testing.T) {
	var outer, inner keymap.Map
	a, b := input.Chord{Rune: 'a'}, input.Chord{Rune: 'b'}
	outer.Bind("long", a, b)
	inner.Bind("choose", a)
	inner.Bind("choose", b)
	if keys := inner.KeysAfter("choose", &outer); len(keys) != 1 || keys[0].String() != "b" {
		t.Fatalf("advertised shadowed key: %v", keys)
	}
	var resolve func()
	outer.SetResolver(func(_ time.Duration, fn func()) func() { resolve = fn; return nil })
	var m keymap.Matcher
	valid := true
	press := func() {
		m.Handle(&outer, input.Key{Rune: 'a'}, func() bool { return valid }, func(keymap.Action) bool { t.Fatal("partial prefix ran"); return false })
	}
	press()
	if resolve == nil || m.Keys().String() != "a" {
		t.Fatal("prefix not scheduled")
	}
	resolve()
	if len(m.Keys()) != 0 {
		t.Fatal("expired prefix still offered")
	}
	press()
	valid = false
	if len(m.Keys()) != 0 {
		t.Fatal("revoked prefix still offered")
	}
}

func TestQueuedResolutionChecksItsInputLifetime(t *testing.T) {
	var matcher keymap.Matcher
	var resolve func()
	bindings := &keymap.Map{}
	bindings.SetResolver(func(_ time.Duration, callback func()) func() {
		resolve = callback
		return func() {}
	})
	x := input.Chord{Rune: 'x'}
	bindings.Bind("short", x)
	bindings.Bind("long", x, x)
	current, calls := true, 0
	matcher.Handle(bindings, input.Key{Rune: 'x'}, func() bool { return current }, func(keymap.Action) bool {
		calls++
		return true
	})
	current = false
	resolve()
	if calls != 0 || len(matcher.Keys()) != 0 {
		t.Fatalf("revoked resolver dispatched %d calls and retained %v", calls, matcher.Keys())
	}
}

func TestExactPrefixCannotHandANewKeyToARevokedCaller(t *testing.T) {
	var matcher keymap.Matcher
	var bindings keymap.Map
	x := input.Chord{Rune: 'x'}
	bindings.Bind("short", x)
	bindings.Bind("long", x, x)
	current := true
	permission := func() bool { return current }
	do := func(keymap.Action) bool { current = false; return true }
	matcher.Handle(&bindings, input.Key{Rune: 'x'}, permission, do)
	matched, handled := matcher.Handle(&bindings, input.Key{Rune: 'q'}, permission, do)
	if !matched || !handled {
		t.Fatal("a focus-changing exact prefix returned the interrupted key for text insertion")
	}
}

func TestResolverCancellationCannotReauthorizeDispatch(t *testing.T) {
	var matcher keymap.Matcher
	var resolve func()
	current := true
	bindings := &keymap.Map{}
	bindings.SetResolver(func(_ time.Duration, callback func()) func() {
		resolve = callback
		return func() { current = false }
	})
	x := input.Chord{Rune: 'x'}
	bindings.Bind("short", x)
	bindings.Bind("long", x, x)
	calls := 0
	matcher.Handle(bindings, input.Key{Rune: 'x'}, func() bool { return current }, func(keymap.Action) bool {
		calls++
		return true
	})
	resolve()
	if calls != 0 {
		t.Fatal("dispatch ignored lifetime revocation from resolver cancellation")
	}
}

func TestResetStaleOnlyCancelsAnObsoleteMapSequence(t *testing.T) {
	for _, test := range []struct {
		name  string
		stale bool
	}{
		{name: "current"},
		{name: "obsolete", stale: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			var matcher keymap.Matcher
			var bindings keymap.Map
			x := input.Chord{Rune: 'x'}
			bindings.Bind("short", x)
			bindings.Bind("long", x, x)
			var resolve func()
			published, cancelled := false, false
			bindings.SetResolver(func(_ time.Duration, callback func()) func() {
				resolve = callback
				return func() {
					if !published {
						t.Error("resolver cancellation preceded publication")
					}
					cancelled = true
				}
			})
			calls := 0
			matcher.Handle(&bindings, input.Key{Rune: 'x'}, nil, func(keymap.Action) bool { calls++; return true })
			if test.stale {
				bindings.Bind("another", input.Chord{Rune: 'y'})
			}
			matcher.ResetStale(func() { published = true })
			if !published || cancelled != test.stale {
				t.Fatalf("publication=%v cancellation=%v, stale=%v", published, cancelled, test.stale)
			}
			resolve()
			if test.stale && calls != 0 || !test.stale && calls != 1 {
				t.Fatalf("resolved %d actions, stale=%v", calls, test.stale)
			}
		})
	}
}
