package main

import (
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/fuzzy"
)

type reference struct{ name, detail string }

func (p *prompt) referenceCandidates(query string) []base.Candidate {
	matches := fuzzy.FilterFunc(query, p.references, func(r reference) string { return r.name })
	candidates := make([]base.Candidate, 0, len(matches))
	for _, match := range matches {
		item := p.references[match.Index]
		candidates = append(candidates, base.Candidate{
			Text: item.name, Detail: item.detail, LabelMatches: match.Match.At,
		})
	}
	return candidates
}
