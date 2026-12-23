package term

import "github.com/Tangerg/oolong/ui/core/termenv"

// DetectLocale returns the locale for character encoding: LC_ALL, else LC_CTYPE, else
// LANG. An empty string means that none is set.
func DetectLocale(env termenv.Lookup) string {
	for _, name := range [...]string{"LC_ALL", "LC_CTYPE", "LANG"} {
		if value := env.Value(name); value != "" {
			return value
		}
	}
	return ""
}
