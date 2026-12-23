package text

import "strings"

// PrefersUnicode reports whether a POSIX locale allows Unicode text. An empty one does. C,
// POSIX, a language without an encoding and any encoding but UTF-8 do not.
func PrefersUnicode(value string) bool {
	if value == "" {
		return true
	}
	base, _, _ := strings.Cut(value, "@")
	_, charset, found := strings.Cut(base, ".")
	if !found {
		return false
	}
	return strings.EqualFold(charset, "utf8") || strings.EqualFold(charset, "utf-8")
}
