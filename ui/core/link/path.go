package link

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	pathSeparators          = `/\`
	unquotedPathPunctuation = pathSeparators + "-._~%@+"
	homePathPrefix          = "~/"
	extendedPathPrefix      = `\\?\`
	devicePathPrefix        = `\\.\`
)

// pathScanner takes a whole token before it classifies it, so a rejected path cannot
// leave a suffix that looks like another one. The inside of a quoted span is scanned as
// well, because a quoted sentence can contain a path.
type pathScanner struct {
	source string
	offset int
}

func (s *pathScanner) next() (from, to int, quoted, ok bool) {
	for s.offset < len(s.source) {
		from = s.offset
		r, size := utf8.DecodeRuneInString(s.source[from:])
		s.offset += size
		if (r == '\'' || r == '"') && s.quoteStarts(from) {
			if end := strings.IndexRune(s.source[s.offset:], r); end >= 0 {
				return from, s.offset + end + 1, true, true
			}
		}
		if !unquotedPathRune(r) {
			continue
		}
		s.offset = from + max(size, pathPrefixLength(s.source[from:]))
		continues := unquotedPathRune
		if authority := authorityLength(s.source[from:]); authority > 0 {
			s.offset, continues = from+authority, uriRune
		}
		for s.offset < len(s.source) {
			r, size = utf8.DecodeRuneInString(s.source[s.offset:])
			if !continues(r) {
				break
			}
			s.offset += size
		}
		return from, s.offset, false, true
	}
	return 0, 0, false, false
}

// Volume and namespace prefixes belong to the path, although their punctuation also
// separates prose. The path may be of another operating system.
func pathPrefixLength(target string) int {
	for _, prefix := range [...]string{extendedPathPrefix, devicePathPrefix} {
		if strings.HasPrefix(target, prefix) {
			return len(prefix) + drivePrefixLength(target[len(prefix):])
		}
	}
	return drivePrefixLength(target)
}

func drivePrefixLength(target string) int {
	if len(target) < 2 || target[1] != ':' {
		return 0
	}
	letter := target[0]
	if letter >= 'a' && letter <= 'z' || letter >= 'A' && letter <= 'Z' {
		return 2
	}
	return 0
}

func pathAnchorLength(target string) int {
	if strings.HasPrefix(target, homePathPrefix) {
		return len(homePathPrefix)
	}
	volume := drivePrefixLength(target)
	if len(target) > volume && strings.ContainsRune(pathSeparators, rune(target[volume])) {
		return volume + 1
	}
	return 0
}

func (s *pathScanner) quoteStarts(at int) bool {
	if at == 0 {
		return true
	}
	previous, _ := utf8.DecodeLastRuneInString(s.source[:at])
	return !unquotedPathRune(previous)
}

// authorityLength measures a leading "scheme://", which never begins a local path. A
// colon ends an unquoted path, so the rest would otherwise read as rooted. A single
// letter before the colon is a drive.
func authorityLength(target string) int {
	scheme := 0
	for scheme < len(target) && schemeByte(target[scheme]) {
		scheme++
	}
	if scheme < 2 || !unicode.IsLetter(rune(target[0])) || !strings.HasPrefix(target[scheme:], "://") {
		return 0
	}
	return scheme + len("://")
}

func schemeByte(b byte) bool {
	return b != '_' && wordByte(b) || strings.IndexByte("+-.", b) >= 0
}

// uriRune continues a reference through its query and port, so that no part of it is
// classified alone. Other scripts occur in internationalized hosts and paths.
func uriRune(r rune) bool {
	if 0 <= r && r < utf8.RuneSelf {
		return uriByte(byte(r))
	}
	return unquotedPathRune(r)
}

func unquotedPathRune(r rune) bool {
	if 0 <= r && r < utf8.RuneSelf {
		return wordByte(byte(r)) || strings.ContainsRune(unquotedPathPunctuation, r)
	}
	return !unicode.IsSpace(r) && !unicode.IsControl(r) &&
		!unicode.In(r, unicode.Ps, unicode.Pe, unicode.Pi, unicode.Pf, unicode.Terminal_Punctuation)
}

func detectPaths(source string, allowBare bool) []Link {
	var found []Link
	scanner := pathScanner{source: source}
	for {
		from, to, quoted, ok := scanner.next()
		if !ok {
			return found
		}
		if candidate, ok := pathAt(source, from, to, quoted, allowBare); ok {
			found = append(found, candidate)
			if !quoted {
				scanner.offset = max(scanner.offset, candidate.End)
			}
		}
	}
}

func pathAt(source string, from, to int, quoted, allowBare bool) (Link, bool) {
	target := source[from:to]
	if quoted {
		target = target[1 : len(target)-1]
	} else {
		target = trimTrailing(target, false)
		to = from + len(target)
	}
	if _, url := prefixOf(target); url || authorityLength(target) > 0 || !pathEvidence(target, quoted, allowBare) ||
		quoted && containsAnchoredWord(target) {
		return Link{}, false
	}
	result := Link{Start: from, End: to, Kind: File, Target: target}
	line, column, size := positionSuffix(source[to:])
	result.Line, result.Column, result.End = line, column, to+size
	return result, true
}

// A quoted phrase with a rooted, home or drive path after its first word is prose around
// that path.
func containsAnchoredWord(phrase string) bool {
	words := strings.Fields(phrase)
	for _, word := range words[min(1, len(words)):] {
		if pathAnchorLength(word) > 0 {
			return true
		}
	}
	return false
}

// Whole numbers are taken before their range is checked, because a part of one would be
// another position.
func positionSuffix(source string) (line, column, size int) {
	if !strings.HasPrefix(source, ":") {
		return 0, 0, 0
	}
	line, digits := positionNumber(source[1:])
	if line == 0 {
		return 0, 0, 0
	}
	size = 1 + digits
	rest := source[size:]
	if len(rest) > 1 && rest[0] == ':' && rest[1] >= '0' && rest[1] <= '9' {
		column, digits = positionNumber(rest[1:])
		if column == 0 {
			return 0, 0, 0
		}
		size += 1 + digits
	}
	return line, column, size
}

func positionNumber(source string) (value, size int) {
	for size < len(source) && source[size] >= '0' && source[size] <= '9' {
		size++
	}
	if size == 0 {
		return 0, 0
	}
	value, err := strconv.Atoi(source[:size])
	if err != nil {
		return 0, size
	}
	return value, size
}

// A rooted path is evidence enough. A relative one needs an extension to differ from
// prose with slashes, and an unquoted bare name also needs the caller to confirm it.
func pathEvidence(target string, quoted, allowBare bool) bool {
	if anchor := pathAnchorLength(target); anchor > 0 {
		return strings.Trim(target[anchor:], pathSeparators) != ""
	}
	slash, dot := strings.LastIndexAny(target, pathSeparators), strings.LastIndexByte(target, '.')
	return dot > slash && dot+1 < len(target) && (quoted || slash >= 0 || allowBare)
}
