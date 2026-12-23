package term_test

import (
	"os"
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/term"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func TestDetectDepth(t *testing.T) {
	for _, tc := range []struct {
		name string
		env  map[string]string
		want grid.Depth
	}{
		{"nothing said", map[string]string{}, grid.NoColor},
		{"NO_COLOR wins outright", map[string]string{
			"NO_COLOR": "1", "COLORTERM": "truecolor", "TERM": "xterm-256color",
		}, grid.NoColor},
		{"empty NO_COLOR keeps terminal color", map[string]string{"NO_COLOR": "", "TERM": "xterm-256color"}, grid.Depth256},
		{"NO_COLOR with a value is still NO_COLOR", map[string]string{"NO_COLOR": "0"}, grid.NoColor},
		{"COLORTERM says truecolor", map[string]string{"COLORTERM": "truecolor"}, grid.TrueColor},
		{"COLORTERM says 24bit", map[string]string{"COLORTERM": "24bit"}, grid.TrueColor},
		{"COLORTERM in capitals", map[string]string{"COLORTERM": "TrueColor"}, grid.TrueColor},
		{"a dumb terminal", map[string]string{"TERM": "dumb"}, grid.NoColor},
		{"a 256-colour TERM", map[string]string{"TERM": "xterm-256color"}, grid.Depth256},
		{"tmux with 256", map[string]string{"TERM": "tmux-256color"}, grid.Depth256},
		{"an unrecognised TERM", map[string]string{"TERM": "xterm"}, grid.TrueColor},
		{"something invented", map[string]string{"TERM": "myterm"}, grid.TrueColor},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("NO_COLOR", "")
			for _, k := range []string{"NO_COLOR", "COLORTERM", "TERM"} {
				if v, ok := tc.env[k]; ok {
					t.Setenv(k, v)
				} else {
					unset(t, k)
				}
			}
			if got := term.DetectDepth(os.LookupEnv); got != tc.want {
				t.Fatalf("= %v, want %v", got, tc.want)
			}
		})
	}
}

func TestDetectDepthUsesTheGivenEnvironment(t *testing.T) {
	env := map[string]string{"TERM": "xterm-256color"}
	lookup := func(name string) (string, bool) {
		value, ok := env[name]
		return value, ok
	}
	if got := term.DetectDepth(lookup); got != grid.Depth256 {
		t.Fatalf("depth = %v, want %v", got, grid.Depth256)
	}
	env["NO_COLOR"] = "1"
	if got := term.DetectDepth(lookup); got != grid.NoColor {
		t.Fatalf("NO_COLOR depth = %v, want %v", got, grid.NoColor)
	}
}

// unset removes a variable for the test, which t.Setenv cannot do.
func unset(t *testing.T, key string) {
	t.Helper()
	t.Setenv(key, "")
	testcheck.NoError(t, os.Unsetenv(key))
}
