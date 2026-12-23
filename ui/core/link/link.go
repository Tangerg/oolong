// Package link finds URLs and file references in text. It neither opens them nor reads
// the file system.
package link

import (
	"cmp"
	"regexp"
	"slices"
	"strings"

	"github.com/Tangerg/oolong/ui/internal/enum"
)

type Kind uint8

const (
	URL Kind = iota
	File
)

var kindNames = [...]string{URL: "url", File: "file"}

func (k Kind) String() string { return enum.Name(kindNames[:], k, "Kind") }

type Link struct {
	// Start and End are the byte range of the match.
	Start, End int
	Kind       Kind
	// Target is the destination. It differs from the match for a bare host, which gets a
	// scheme, for a quoted path, which loses its quotes, and for a path with a position.
	Target string
	// Line and Column are the position after a path, as in src/main.go:42, counted from
	// one. Zero means none. A position with a zero or a number too large is ignored.
	Line, Column int
}

// Links holds the links of one text, in order and without overlap.
type Links []Link

func (l Link) Text(s string) string {
	if l.Start < 0 || l.End > len(s) || l.Start > l.End {
		return ""
	}
	return s[l.Start:l.End]
}

// At returns the link that contains the byte at offset.
func (links Links) At(offset int) (Link, bool) {
	for _, link := range links {
		if offset >= link.Start && offset < link.End {
			return link, true
		}
	}
	return Link{}, false
}

const (
	httpsPrefix    = "https://"
	httpPrefix     = "http://"
	wwwPrefix      = "www."
	uriPunctuation = "-.~:/?#[]@!$&'()*+,;=%"
)

var urlPrefixes = [...]string{httpsPrefix, httpPrefix, wwwPrefix}

// Matching only the prefix lets the scanner stop at a closing quotation mark.
var urlPrefixPattern = func() *regexp.Regexp {
	patterns := make([]string, 0, len(urlPrefixes))
	for _, prefix := range urlPrefixes {
		pattern := regexp.QuoteMeta(prefix)
		if prefix == wwwPrefix {
			pattern = `\b` + pattern
		}
		patterns = append(patterns, pattern)
	}
	return regexp.MustCompile("(?i)" + strings.Join(patterns, "|"))
}()

// trailing is punctuation that usually ends the sentence around a link.
const (
	closingDelimiters = ")]}"
	trailing          = ".,;:!?" + closingDelimiters
)

// Detect finds the links in s. URLs are http, https and www addresses. Under any other
// scheme with an authority there is no link, and no part of it is a local path.
//
// exists confirms relative paths, which it gets as written. No other path is asked
// about, and without exists a bare file name is not a link. Detect itself does no I/O,
// because text from another machine says nothing about local files.
//
// Paths of every operating system are recognized. Quotes allow spaces and punctuation in
// a name.
func Detect(s string, exists func(path string) bool) Links {
	found := detectURLs(s)
	found = append(found, detectPaths(s, exists != nil)...)
	return inOrder(found, exists)
}

func detectURLs(s string) []Link {
	var found []Link
	scanner := urlScanner{source: s}
	for {
		from, to, delimited, ok := scanner.next()
		if !ok {
			return found
		}
		text := trimTrailing(s[from:to], delimited)
		scheme, ok := prefixOf(text)
		if !ok || len(text) == len(scheme) {
			continue
		}
		found = append(found, Link{Start: from, End: from + len(text), Kind: URL, Target: urlTarget(text, scheme)})
	}
}

// The quotation state advances with the candidates, because a quoted one can swallow a
// later URL.
type urlScanner struct {
	source string
	offset int
	quote  byte
}

// next reports delimited for a candidate between quotes, which keeps its final
// punctuation. For a URL inside a quoted sentence that belongs to the sentence.
func (s *urlScanner) next() (from, to int, delimited, ok bool) {
	match := urlPrefixPattern.FindStringIndex(s.source[s.offset:])
	if match == nil {
		return 0, 0, false, false
	}
	from, to = s.offset+match[0], s.offset+match[1]
	s.quotationBefore(from)
	opened := s.quote != 0 && from > 0 && s.source[from-1] == s.quote
	for to < len(s.source) && uriByte(s.source[to]) {
		if s.quote == '\'' && s.source[to] == '\'' && !wordApostrophe(s.source, to) {
			s.offset, s.quote = to+1, 0
			return from, to, opened, true
		}
		to++
	}
	s.offset = to
	if s.quote == '"' && to < len(s.source) && s.source[to] == '"' {
		s.offset, s.quote = to+1, 0
		return from, to, opened, true
	}
	return from, to, false, true
}

func (s *urlScanner) quotationBefore(until int) {
	for s.offset < until {
		at := s.offset
		s.offset++
		quote := s.source[at]
		if quote != '\'' && quote != '"' || quote == '\'' && wordApostrophe(s.source, at) {
			continue
		}
		if s.quote != 0 {
			if s.quote == quote {
				s.quote = 0
			}
			continue
		}
		// A possessive apostrophe or inch mark cannot open a quotation after a word.
		if at == 0 || !wordByte(s.source[at-1]) {
			s.quote = quote
		}
	}
}

// An apostrophe inside a word does not end a quotation. In a single-quoted URI any other
// one does, and in a URI without quotes none does.
func wordApostrophe(source string, at int) bool {
	return at > 0 && at+1 < len(source) && wordByte(source[at-1]) && wordByte(source[at+1])
}

func wordByte(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b == '_'
}

// ASCII only: prose in another script right after a URL is not part of it.
func uriByte(b byte) bool {
	return wordByte(b) || strings.IndexByte(uriPunctuation, b) >= 0
}

// urlTarget gives a www address its scheme.
func urlTarget(text, scheme string) string {
	if scheme == wwwPrefix {
		return httpsPrefix + text
	}
	return text
}

// inOrder drops overlaps. URLs and paths are looked for separately and can both match.
func inOrder(found []Link, exists func(string) bool) Links {
	slices.SortStableFunc(found, func(a, b Link) int { return cmp.Compare(a.Start, b.Start) })
	out := found[:0]
	end := 0
	for _, l := range found {
		if l.Start < end {
			continue
		}
		// exists can do I/O, so ask only about a file that would win its range.
		if l.Kind == File && exists != nil && pathAnchorLength(l.Target) == 0 && !exists(l.Target) {
			continue
		}
		// A clone keeps a retained link from keeping the whole text.
		l.Target = strings.Clone(l.Target)
		out = append(out, l)
		end = l.End
	}
	clear(found[len(out):])
	return Links(out)
}

// trimTrailing keeps a closing delimiter that belongs to the URL, such as the bracket of
// an IPv6 host. Counting surplus closers once keeps a run of punctuation from rescanning
// the candidate.
func trimTrailing(text string, delimited bool) string {
	punctuation := trailing
	if delimited {
		punctuation = closingDelimiters
	}
	if text == "" || !strings.ContainsRune(punctuation, rune(text[len(text)-1])) {
		return text
	}
	round := strings.Count(text, ")") - strings.Count(text, "(")
	square := strings.Count(text, "]") - strings.Count(text, "[")
	for len(text) > 0 {
		last := text[len(text)-1]
		if !strings.ContainsRune(punctuation, rune(last)) {
			break
		}
		switch last {
		case ')':
			if round <= 0 {
				return text
			}
			round--
		case ']':
			if square <= 0 {
				return text
			}
			square--
		}
		text = text[:len(text)-1]
	}
	return text
}

func prefixOf(text string) (string, bool) {
	for _, p := range urlPrefixes {
		if len(text) >= len(p) && strings.EqualFold(text[:len(p)], p) {
			return p, true
		}
	}
	return "", false
}
