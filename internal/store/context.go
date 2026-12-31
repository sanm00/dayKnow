package store

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"
)

type ContextOptions struct {
	// Hybrid permits sending Task to the embedding endpoint. Rerank also
	// permits sending Task and independently authorized snippets for ranking.
	Hybrid, Rerank bool
	// Smart selects local-first routing with explicit per-call limits.
	Smart *SmartPolicy
	// UsePolicy opts into the configured agent retrieval mode for this task.
	UsePolicy bool
	Filter    NoteFilter
	Limit     int
	Task      string
	Files     []string
	Tokens    int
	Budget    int // Maximum Unicode code points, including citations.
}
type Citation struct {
	Owner    string `json:"owner"`
	ID       string `json:"id"`
	Revision string `json:"revision"`
	Source   string `json:"source"`
}
type ContextResult struct {
	ReferenceCandidates []ReferenceCandidate `json:"reference_candidates,omitempty"`
	ReferenceTokens     int                  `json:"reference_estimated_tokens,omitempty"`
	Excluded            map[string]int       `json:"excluded,omitempty"`
	Redacted            bool                 `json:"redacted,omitempty"`
	Decision            *Decision            `json:"decision,omitempty"`
	Mode                string               `json:"mode,omitempty"`
	Warnings            []string             `json:"warnings,omitempty"`
	Sources             []Citation           `json:"sources,omitempty"`
	EstimatedTokens     int                  `json:"estimated_tokens"`
	Markdown            string               `json:"markdown"`
	Truncated           bool                 `json:"truncated"`
}

func (s *Store) BuildContext(ctx context.Context, o ContextOptions) (ContextResult, error) {
	var result ContextResult
	if o.UsePolicy {
		if o.Hybrid || o.Rerank || o.Smart != nil {
			return result, ErrInvalid
		}
		if s.Config.Agent.Retrieval == "smart" {
			o.Smart = &SmartPolicy{AllowHybrid: true, AllowRerank: true}
		} else {
			o.Hybrid, o.Rerank = s.Config.Agent.Modes()
		}
		if !o.Hybrid {
			result.Mode = "keyword"
		}
	}
	if o.Smart != nil && (o.Hybrid || o.Rerank || o.Smart.AllowRerank && !o.Smart.AllowHybrid) {
		return result, ErrInvalid
	}
	if o.Limit < 0 || o.Limit > 10000 || o.Budget < 0 || o.Tokens < 0 || o.Rerank && !o.Hybrid || o.Hybrid && strings.TrimSpace(o.Task) == "" {
		return ContextResult{}, ErrInvalid
	}
	if o.Tokens == 0 {
		o.Tokens = s.Config.Agent.Tokens
	}
	if o.Budget == 0 {
		o.Budget = s.Config.Budget
	}
	// Filter before ranking and truncation, including vector candidates.
	allowReferences := !o.Filter.CurrentOnly
	eligibility := o.Filter
	eligibility.CurrentOnly = false
	o.Filter.CurrentOnly = true
	raw, e := s.rawList(ctx, "", "notes")
	if e != nil {
		return ContextResult{}, e
	}
	all := raw[:0]
	var notes, references []Note
	seen := map[string]bool{}
	add := func(n Note) {
		if !seen[n.identity()] && n.Freshness == "current" {
			notes = append(notes, n)
			seen[n.identity()] = true
		}
	}
	// Preserve pinned priority, then prefer evidence covering more of
	// the supplied files. Repeated hints must not increase the score.
	hints := map[string]bool{}
	for _, file := range o.Files {
		hints[file] = true
	}
	overlap := map[string]int{}
	for _, n := range raw {
		safe, ok := s.filtered(n, eligibility)
		if !ok {
			continue
		}
		for file := range hints {
			if slices.Contains(safe.Files, file) && slices.Contains(n.Files, file) {
				overlap[n.identity()]++
			}
		}
		if n.Freshness != "current" {
			if allowReferences && n.referenceEligible() {
				references = append(references, safe)
			}
			if result.Excluded == nil {
				result.Excluded = map[string]int{}
			}
			for _, issue := range n.Issues {
				result.Excluded[issue]++
			}
			continue
		}
		all = append(all, safe)
	}
	sort.SliceStable(all, func(i, j int) bool {
		a, b := all[i], all[j]
		if a.Pinned != b.Pinned {
			return a.Pinned
		}
		if x, y := overlap[a.identity()], overlap[b.identity()]; x != y {
			return x > y
		}
		if (a.Applicability == "exact") != (b.Applicability == "exact") {
			return a.Applicability == "exact"
		}
		if o.Filter.Task != "" {
			return a.Updated > b.Updated
		}
		return false
	})
	for _, n := range all {
		if n.Pinned || overlap[n.identity()] > 0 {
			add(n)
		}
	}
	if o.Task == "" {
		if o.Smart != nil {
			result.Mode = "keyword"
		}
		for _, n := range all {
			add(n)
		}
	} else {
		var hits []Hit
		if o.Smart != nil {
			var ranked Results
			ranked, e = s.Smart(ctx, SearchOptions{Query: o.Task, Filter: o.Filter, Limit: o.Limit}, *o.Smart)
			result.Mode, result.Warnings, result.Decision = ranked.Mode, ranked.Warnings, ranked.Decision
			hits = ranked.Items
		} else if o.Hybrid {
			var ranked Results
			ranked, e = s.Hybrid(ctx, SearchOptions{Query: o.Task, Filter: o.Filter, Limit: o.Limit}, o.Rerank)
			result.Mode, result.Warnings = ranked.Mode, ranked.Warnings
			hits = ranked.Items
		} else {
			hits, _, _, e = s.Guided(ctx, SearchOptions{Query: o.Task, Filter: o.Filter, Limit: o.Limit}, s.Config.Search.Typo)
		}
		if e != nil {
			return ContextResult{}, e
		}
		documents := make(map[string]*Note, len(all))
		for i := range all {
			documents[all[i].identity()] = &all[i]
		}
		for _, h := range hits {
			if h.ExampleFor != "" {
				continue // Keep a single citation for the primary passage.
			}
			n := h.Note
			n.Content = h.Snippet
			if doc := documents[n.identity()]; !o.Hybrid && (o.Smart == nil || result.Mode == "keyword") && doc != nil && doc.Revision == n.Revision {
				n.Content = passageSummary(doc.Content, h.Snippet)
			}
			add(n)
		}
	}
	// Only suppress a version-only lead when this query actually retrieved
	// a usable sibling. Explicit historical queries and overdue reviews remain.
	if len(references) > 0 {
		references = slices.DeleteFunc(references, func(old Note) bool {
			return old.Validity == "current" && old.Applicability == "changed" && slices.ContainsFunc(notes, func(current Note) bool {
				return old.versionSibling(current)
			})
		})
	}
	if err := s.references(ctx, &result, o, references, overlap); err != nil {
		return ContextResult{}, err
	}
	var b strings.Builder
	units := 0
	for _, n := range notes {
		if o.Limit > 0 && len(result.Sources) >= o.Limit {
			result.Truncated = true
			break
		}
		// Recheck pinned and file-linked notes after waiting for remote search.
		if o.Hybrid || o.Smart != nil {
			one, err := s.Owner(n)
			if err != nil {
				continue
			}
			current, err := one.Get(ctx, n.ID, n.Scope)
			if ctx.Err() != nil {
				return ContextResult{}, ctx.Err()
			}
			if err != nil || current.Revision != n.Revision || current.Freshness != "current" {
				continue
			}
		}
		source := ""
		if len(s.keys) > 1 {
			source = " [" + n.Location() + "]"
		}
		result.Redacted = result.Redacted || n.Redacted
		heading := fmt.Sprintf("## %s [%s]%s\n", n.Title, n.ID, source)
		start := b.Len()
		for _, r := range heading + n.Content + "\n\n" {
			cost := tokenUnits(r)
			if o.Budget == 0 || o.Tokens > 0 && (units+cost+3)/4 > o.Tokens {
				result.EstimatedTokens, result.Markdown, result.Truncated = (units+3)/4, b.String(), true
				return result, nil
			}
			b.WriteRune(r)
			if b.Len()-start == len(heading) {
				result.Sources = append(result.Sources, Citation{Owner: n.Owner, ID: n.ID, Revision: n.Revision, Source: n.Location()})
			}
			o.Budget--
			units += cost
		}
	}
	result.EstimatedTokens, result.Markdown = (units+3)/4, b.String()
	return result, nil
}

// Include a bounded first line when a heading alone won the local ranking.
func sectionSummary(body, heading string) string {
	matched := false
	for line := range strings.SplitSeq(body, "\n") {
		line = strings.TrimSpace(line)
		if !matched {
			matched = line == heading
			continue
		}
		if strings.HasPrefix(line, "#") {
			break
		}
		if line != "" && !strings.HasPrefix(line, "```") && !strings.HasPrefix(line, "~~~") {
			text := []rune(line)
			return heading + "\n" + string(text[:min(len(text), 400)])
		}
	}
	return heading
}

// Expand the matched line in the verified revision, preserving the actual hit.
// A command signature often precedes its explanation in the next paragraph.
func passageSummary(body, snippet string) string {
	if strings.HasPrefix(snippet, "#") {
		return sectionSummary(body, snippet)
	}
	needle := strings.Trim(snippet, "… \t\n")
	if needle == "" || !strings.Contains(body, "\n") {
		return snippet
	}
	pos := strings.Index(body, needle)
	if pos < 0 {
		return snippet
	}
	start := strings.LastIndexByte(body[:pos], '\n') + 1
	line, rest, _ := strings.Cut(body[start:], "\n")
	if utf8.RuneCountInString(line) > 640 {
		return snippet
	}
	line = strings.TrimSpace(line)
	// Keep the enclosing heading for examples, ignoring comments inside fences.
	if heading := exampleHeading(body[:start]); heading != "" {
		line = heading + "\n" + line
	}
	// Keep a short introductory sentence together with its complete
	// fenced example. Never cross another heading to fill the budget.
	if utf8.RuneCountInString(line) < 160 && (strings.HasSuffix(line, ":") || strings.HasSuffix(line, "：")) {
		block := strings.TrimSpace(rest)
		// Include the first few steps of a procedure together. A single
		// prerequisite or warning can omit the action altogether.
		if strings.HasPrefix(block, "1. ") {
			steps := line
			for i, step := range strings.SplitN(block, "\n", 4) {
				if i == 3 || !strings.HasPrefix(step, fmt.Sprintf("%d. ", i+1)) || len(steps)+len(step) >= 600 {
					break
				}
				steps += "\n" + step
			}
			if steps != line {
				return steps
			}
		}
		if strings.HasPrefix(block, "```") || strings.HasPrefix(block, "~~~") {
			if end := strings.Index(block, "\n"+block[:3]); end >= 0 && end <= 600 {
				return line + "\n" + block[:end+4]
			}
		}
	}
	if utf8.RuneCountInString(line) < 110 || strings.HasPrefix(line, "`") && strings.HasSuffix(line, "`") {
		for next := range strings.SplitSeq(rest, "\n") {
			next = strings.TrimSpace(next)
			if next == "" {
				continue
			}
			if strings.HasPrefix(next, "#") || strings.HasPrefix(next, "```") || strings.HasPrefix(next, "~~~") {
				break
			}
			text := []rune(next)
			line += "\n" + string(text[:min(len(text), 200)])
			break
		}
	}
	return line
}

// exampleHeading returns a short heading only for a hit inside a fenced block.
func exampleHeading(before string) string {
	heading, fence := "", ""
	for raw := range strings.SplitSeq(before, "\n") {
		line := strings.TrimSpace(raw)
		if fence != "" {
			if strings.HasPrefix(line, fence) && strings.Trim(line, fence[:1]) == "" {
				fence = ""
			}
			continue
		}
		if strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~") {
			fence = line[:len(line)-len(strings.TrimLeft(line, line[:1]))]
			continue
		}
		if strings.HasPrefix(line, "#") {
			rest := strings.TrimLeft(line, "#")
			if len(line)-len(rest) <= 6 && strings.HasPrefix(rest, " ") {
				heading = line
			}
		}
	}
	if fence != "" && utf8.RuneCountInString(heading) <= 100 {
		return heading
	}
	return ""
}
