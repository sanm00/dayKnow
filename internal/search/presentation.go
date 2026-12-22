package search

import (
	"crypto/sha256"
	"fmt"
	"strings"
)

// Navigation identifies common link directories and badge rows.
func Navigation(line string) bool {
	line = strings.TrimSpace(line)
	return strings.HasPrefix(line, "[![") || strings.Count(line, "](") >= 2 && strings.HasPrefix(line, "[")
}

// BodyKey folds blank lines and trailing whitespace in prose only.
// Preserve indentation, numbers, punctuation, code and case.
func BodyKey(body string) string {
	var b strings.Builder
	fence := ""
	for line := range strings.SplitSeq(body, "\n") {
		line = strings.TrimSuffix(line, "\r")
		t := strings.TrimSpace(line)
		if fence != "" {
			if strings.HasPrefix(t, fence) {
				fence = ""
			}
		} else if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			fence = t[:3]
		} else if !strings.HasPrefix(line, "    ") && !strings.HasPrefix(line, "\t") {
			if t == "" {
				continue
			}
			line = strings.TrimRight(line, " \t")
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(b.String())))
}
