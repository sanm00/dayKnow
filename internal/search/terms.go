package search

import (
	"strings"
	"unicode"
)

// Separate Han runs from identifiers. Quoted bigram phrases preserve order.
func Terms(text string, query bool) string {
	var out []string
	var run []rune
	han := false
	flush := func() {
		if len(run) == 0 {
			return
		}
		tokens := []string{}
		if !han {
			tokens = append(tokens, string(run))
		} else {
			if !query || len(run) == 1 {
				for _, r := range run {
					tokens = append(tokens, string(r))
				}
			}
			for i := 1; i < len(run); i++ {
				tokens = append(tokens, string(run[i-1:i+1]))
			}
		}
		t := strings.Join(tokens, " ")
		if query {
			t = `"` + t + `"`
		}
		out = append(out, t)
		run = run[:0]
	}
	for _, r := range text {
		h := unicode.Is(unicode.Han, r)
		if !unicode.IsLetter(r) && !unicode.IsNumber(r) {
			flush()
			continue
		}
		if han != h {
			flush()
			han = h
		}
		run = append(run, r)
	}
	flush()
	return strings.Join(out, " ")
}
