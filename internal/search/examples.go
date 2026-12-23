package search

import (
	"regexp"
	"strings"
)

// Only link explicit inline API names to actual calls in Markdown examples.
// Restrict the prefix to simple assignments and return statements to avoid
// matching declarations, quoted strings, comments and longer identifiers.
const identifier = `[A-Za-z_][A-Za-z0-9_]*`
const qualifiedAPI = `(?:` + identifier + `\.)*` + identifier

var inlineAPI = regexp.MustCompile("`(" + qualifiedAPI + ")`")
var exampleCall = regexp.MustCompile(`^(?:return\s+|[\w., ]+\s*:?=\s*)?(` + qualifiedAPI + `)\(`)

func inlineAPIs(line string) []string {
	var names []string
	for _, m := range inlineAPI.FindAllStringSubmatch(line, 8) {
		if compound.MatchString(m[1]) {
			names = append(names, m[1])
		}
	}
	return names
}

// LinkedExample returns one verbatim call from a different section of the
// same document. Both the prose and the closed fence need a real heading.
func LinkedExample(body, snippet string) (string, string) {
	names := inlineAPIs(snippet)
	if len(names) == 0 {
		return "", ""
	}
	needle := strings.Trim(snippet, "… \t\r\n")
	section, primary := 0, 0
	type example struct {
		section    int
		name, line string
	}
	var pending, first example
	fence := ""
	for raw := range strings.SplitSeq(body, "\n") {
		line := strings.TrimSpace(raw)
		switch {
		case fence != "":
			if strings.HasPrefix(line, fence) && strings.Trim(line, fence[:1]) == "" {
				fence = ""
				if pending.section != 0 && pending.section != primary {
					if primary != 0 {
						return pending.name, pending.line
					}
					if first.section == 0 {
						first = pending
					}
				}
				pending = example{}
			} else if section != 0 && section != primary && pending.section == 0 && len(line) <= 200 {
				if m := exampleCall.FindStringSubmatch(line); m != nil {
					for _, name := range names {
						if m[1] == name || strings.HasSuffix(m[1], "."+name) {
							pending = example{section, name, line}
							break
						}
					}
				}
			}
		case strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~"):
			fence = line[:len(line)-len(strings.TrimLeft(line, line[:1]))]
		case strings.HasPrefix(line, "#"):
			rest := strings.TrimLeft(line, "#")
			if len(line)-len(rest) <= 6 && strings.HasPrefix(rest, " ") {
				section++
			}
		case primary == 0 && section != 0 && strings.Contains(line, needle):
			primary = section
			if first.section != 0 && first.section != section {
				return first.name, first.line
			}
		}
	}
	return "", ""
}
