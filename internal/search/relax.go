package search

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Relaxed builds bounded FTS expressions exclusively from the quoted tokens
// produced by Terms. Keep short phrases and code-like identifiers exact.
func Relaxed(text string) []string {
	if strings.ContainsAny(text, "`\"_") {
		return nil
	}
	exact := Terms(text, true)
	fields := strings.Fields(strings.ReplaceAll(exact, "\"", ""))
	if len(fields) < 2 {
		return nil
	}
	if !strings.Contains(exact, "\" \"") && len(fields) < 4 {
		return nil
	}
	var words []string
	seen := make(map[string]bool)
	for _, word := range fields {
		word = strings.ToLower(word)
		if seen[word] || utf8.RuneCountInString(word) < 2 || stop(word) {
			continue
		}
		seen[word] = true
		words = append(words, "\""+word+"\"")
		if len(words) == 32 {
			break
		}
	}
	if len(words) == 0 {
		return nil
	}
	var out []string
	all := strings.Join(words, " ")
	if all != strings.ToLower(exact) {
		out = append(out, all)
	}
	if len(words) > 1 {
		out = append(out, strings.Join(words, " OR "))
	}
	return out
}

func stop(s string) bool {
	switch s {
	case "what", "which", "where", "why", "when", "who", "how", "is", "are", "was", "were", "can", "could", "should", "would", "must", "the", "an", "to", "in", "for", "of", "on", "with", "and", "or", "from", "by", "at", "it", "do", "does", "did", "my", "we", "you", "be", "been", "this", "that", "before", "after", "during", "its", "use", "using",
		"如何", "怎么", "么办", "什么", "是否", "哪些", "哪个", "可以", "需要", "应该", "进行", "时候", "一个", "怎样", "为何", "能否":
		return true
	}
	return len(s) < 3 && strings.IndexFunc(s, unicode.IsLetter) < 0
}

// Snippet favors a literal match, then the line covering the most query terms.
// The FTS expression is always built locally by Terms or Relaxed.
func Snippet(body, query, expr string) string {
	terms := strings.Fields(strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(expr, " OR ", " "), "\"", "")))
	needle := strings.ToLower(query)
	best, offset, score := strings.TrimSpace(body), 0, 0
	for line := range strings.SplitSeq(body, "\n") {
		if Navigation(line) {
			continue
		}
		text := strings.ToLower(line)
		if pos := strings.Index(text, needle); pos >= 0 {
			best, offset = line, utf8.RuneCountInString(text[:pos])
			break
		}
		matches, first := 0, len(text)
		for _, term := range terms[:min(32, len(terms))] {
			if pos := strings.Index(text, term); pos >= 0 {
				matches++
				first = min(first, pos)
			}
		}
		if matches > score {
			score, best, offset = matches, line, utf8.RuneCountInString(text[:first])
		}
	}
	return window(best, offset)
}

func window(best string, offset int) string {
	runes := []rune(best)
	start := min(max(0, offset-60), max(0, len(runes)-200))
	end := min(len(runes), start+200)
	result := string(runes[start:end])
	if start > 0 {
		result = "…" + result
	}
	if end < len(runes) {
		result += "…"
	}
	return result
}
