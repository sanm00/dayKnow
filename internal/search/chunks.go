package search

import (
	"strings"
	"unicode/utf8"
)

// Chunks keeps headings and fenced blocks together where possible, with a
// hard rune bound even for a single unbroken line.
func Chunks(body string) []string {
	var out []string
	var b strings.Builder
	size := 0
	flush := func() {
		if text := strings.TrimSpace(b.String()); text != "" {
			out = append(out, text)
		}
		b.Reset()
		size = 0
	}
	fence := ""
	for line := range strings.SplitAfterSeq(body, "\n") {
		t := strings.TrimSpace(line)
		if fence == "" {
			if strings.HasPrefix(t, "#") || t == "" && size > 500 {
				flush()
			}
			if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
				flush()
				fence = t[:3]
			}
		} else if strings.HasPrefix(t, fence) {
			fence = ""
		}
		if size+utf8.RuneCountInString(line) > 800 {
			flush()
		}
		for _, r := range line {
			if size == 800 {
				flush()
			}
			b.WriteRune(r)
			size++
		}
	}
	flush()
	return out
}
