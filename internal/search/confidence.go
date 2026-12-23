package search

import (
	"math"
	"strings"
	"unicode/utf8"
)

// Confidence measures lexical support, not the probability of correctness.
// Use normalized terms for scoring only. Remote calls always use the original.
func Confidence(query, title, excerpt string, synonyms [][]string) float64 {
	query = strings.ToLower(strings.TrimSpace(query))
	title = strings.ToLower(title)
	original := excerpt
	excerpt = strings.ToLower(excerpt)
	if query == "" {
		return 0
	}
	if query == title {
		return 1
	}
	fields := strings.Fields(strings.ReplaceAll(Terms(query, true), "\"", ""))
	p := NewPassageQuery(query, fields[:min(32, len(fields))])
	if len(p.words) == 0 {
		if strings.Contains(title, query) || strings.Contains(excerpt, query) {
			return 1
		}
		return 0
	}
	var covered, inTitle, inText float64
	for _, w := range p.words {
		a, b := containsWord(title, w), containsWord(excerpt, w)
		if a || b {
			covered++
		}
		if a {
			inTitle++
		}
		if b {
			inText++
		}
	}
	total := float64(len(p.words))
	score := (.65*covered + .15*inTitle + .20*inText) / total
	if strings.Contains(excerpt, query) || strings.Contains(title, query) {
		score += .1
	}
	// A literal environment name can represent the two words
	// "environment variable". Keep this weak signal below routing confidence.
	if p.env && envName.MatchString(original) {
		score = max(score, min(.4, 2*.85/total))
	}
	// Count distinct concepts in compact notes.
	if score < .85 && utf8.RuneCountInString(excerpt) <= 96 {
		// Custom synonyms can describe one concept in several languages.
		custom := make(map[string]string)
		for _, group := range synonyms {
			for _, alias := range group {
				custom[strings.ToLower(alias)] = strings.ToLower(group[0])
			}
		}
		matched := map[string]bool{}
		for _, w := range append(p.words, Expand(query, synonyms)...) {
			if !containsWord(excerpt, w) && !containsWord(title, w) {
				continue
			}
			key := custom[w]
			if key == "" {
				key = conceptKey(w)
			}
			matched[key] = true
		}
		if len(matched) >= 2 {
			score = max(score, .85)
		}
	}
	return math.Min(1, math.Round(score*100)/100)
}
