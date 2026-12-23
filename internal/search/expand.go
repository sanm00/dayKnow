package search

import (
	_ "embed"
	"regexp"
	"strings"
	"unicode"
)

//go:embed technical.txt
var technical string

var concepts = func() map[string][]string {
	m := map[string][]string{}
	for line := range strings.SplitSeq(technical, "\n") {
		group := strings.Fields(line)
		for _, w := range group {
			m[w] = group
		}
	}
	return m
}()

// IdentifierAlternative bridges the two representations already in FTS5.
// Requiring all parts keeps a miss on a symbol from becoming a broad OR.
func IdentifierAlternative(text string) string {
	if len(text) > 128 || len(text) < 3 {
		return ""
	}
	var parts []string
	start := 0
	upper := func(b byte) bool { return b >= 'A' && b <= 'Z' }
	lower := func(b byte) bool { return b >= 'a' && b <= 'z' }
	for i := 0; i < len(text); i++ {
		c := text[i]
		if c == '_' {
			if i == start || i+1 == len(text) {
				return ""
			}
			parts = append(parts, text[start:i])
			start = i + 1
		} else if upper(c) {
			if i > start && (lower(text[i-1]) || i+1 < len(text) && lower(text[i+1])) {
				parts = append(parts, text[start:i])
				start = i
			}
		} else if !lower(c) && (c < '0' || c > '9') {
			return ""
		}
	}
	if len(parts) == 0 || len(parts) > 7 {
		return ""
	}
	parts = append(parts, text[start:])
	if strings.Contains(text, "_") {
		return strings.Join(parts, "")
	}
	return strings.Join(parts, " ")
}

var termRuns = regexp.MustCompile(`[\p{Han}]+|[a-z][a-z0-9]*`)

// Build alternatives at query time so the existing index and strict search
// stay unchanged. Only Terms emits FTS syntax, even for custom aliases.
func Expand(text string, custom [][]string) []string {
	if len(text) > 512 || strings.ContainsAny(text, "\"\x60_") {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	add := func(word string) {
		if len(out) >= 32 {
			return
		}
		word = strings.ToLower(word)
		if word != "" && !seen[word] {
			seen[word] = true
			out = append(out, word)
		}
	}
	text = strings.ToLower(text)
	runs := termRuns.FindAllString(text, 64)
	for _, group := range custom {
		for _, w := range group {
			w = strings.ToLower(w)
			match := false
			for _, run := range runs {
				if run == w || w != "" && w[0] >= 128 && strings.Contains(run, w) {
					match = true
					break
				}
			}
			if match {
				for _, alias := range group {
					add(alias)
				}
				break
			}
		}
	}
	for _, run := range runs {
		if len(out) >= 32 {
			break
		}
		if run[0] < 128 {
			if stop(run) || len(run) < 3 {
				continue
			}
			for _, form := range forms(run) {
				if form != run {
					add(form)
				}
				for _, alias := range concepts[form] {
					add(alias)
				}
			}
			continue
		}
		chars := []rune(run)
		for i := 0; i < len(chars); i++ {
			for j := min(i+6, len(chars)); j >= i+2; j-- {
				group := concepts[string(chars[i:j])]
				if len(group) == 0 {
					continue
				}
				for _, alias := range group {
					add(alias)
				}
				i = j - 1
				break
			}
		}
	}
	return out
}

// Conservative English inflections. Do not stem short words or version IDs.
func forms(w string) []string {
	out := []string{w}
	if len(w) < 4 || strings.IndexFunc(w, unicode.IsDigit) >= 0 {
		return out
	}
	switch {
	case strings.HasSuffix(w, "ies") && len(w) > 4:
		out = append(out, w[:len(w)-3]+"y")
	case strings.HasSuffix(w, "ing") && len(w) > 5:
		stem := strings.TrimSuffix(w, "ing")
		out = append(out, stem, stem+"e")
	case strings.HasSuffix(w, "ed") && len(w) > 4:
		stem := strings.TrimSuffix(w, "ed")
		out = append(out, stem, stem+"e")
	case strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss") && !strings.HasSuffix(w, "us") && !strings.HasSuffix(w, "is"):
		out = append(out, strings.TrimSuffix(w, "s"))
		if strings.HasSuffix(w, "ches") || strings.HasSuffix(w, "xes") || strings.HasSuffix(w, "sses") {
			out = append(out, strings.TrimSuffix(w, "es"))
		}
	default:
		plural := w + "s"
		if strings.HasSuffix(w, "y") && !strings.ContainsRune("aeiou", rune(w[len(w)-2])) {
			plural = w[:len(w)-1] + "ies"
		}
		out = append(out, plural)
	}
	return out
}

// Keep translated aliases and English inflections from contributing
// multiple independent matches to the same question.
func conceptKey(w string) string {
	if group := concepts[w]; len(group) > 0 {
		return group[0]
	}
	if f := forms(w); len(f) > 1 && len(f[1]) < len(w) {
		if group := concepts[f[1]]; len(group) > 0 {
			return group[0]
		}
		return f[1]
	}
	return w
}
