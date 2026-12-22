package search

import (
	"regexp"
	"strings"
)

// Highlighter takes sanitized plain text and adds only fixed SGR sequences.
func Highlighter(query string, enabled bool) func(string) string {
	identity := func(s string) string { return s }
	if !enabled || len(query) > 512 {
		return identity
	}
	words := strings.Fields(strings.ReplaceAll(Terms(query, true), `"`, ""))
	if len(words) == 0 {
		return identity
	}
	for i, w := range words {
		words[i] = regexp.QuoteMeta(w)
	}
	re := regexp.MustCompile("(?i)" + strings.Join(words, "|"))
	return func(s string) string { return re.ReplaceAllString(s, "\x1b[1;33m$0\x1b[0m") }
}
