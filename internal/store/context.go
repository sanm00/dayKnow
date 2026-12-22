package store

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"unicode"
)

type ContextOptions struct {
	// Hybrid permits sending Task to the embedding endpoint. Rerank also
	// permits sending Task and independently authorized snippets for ranking.
	Hybrid, Rerank bool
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
	ID       string `json:"id"`
	Revision string `json:"revision"`
	Source   string `json:"source"`
}
type ContextResult struct {
	Mode            string     `json:"mode,omitempty"`
	Warnings        []string   `json:"warnings,omitempty"`
	Sources         []Citation `json:"sources,omitempty"`
	EstimatedTokens int        `json:"estimated_tokens"`
	Markdown        string     `json:"markdown"`
	Truncated       bool       `json:"truncated"`
}

func (s *Store) BuildContext(ctx context.Context, o ContextOptions) (ContextResult, error) {
	var result ContextResult
	if o.UsePolicy {
		if o.Hybrid || o.Rerank {
			return result, ErrInvalid
		}
		o.Hybrid, o.Rerank = s.Config.Agent.Modes()
		if !o.Hybrid {
			result.Mode = "keyword"
		}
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
	all, e := s.List(ctx, "", false)
	if e != nil {
		return ContextResult{}, e
	}
	all = o.Filter.Select(all)
	var notes []Note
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
	for _, n := range all {
		for file := range hints {
			if slices.Contains(n.Files, file) {
				overlap[n.identity()]++
			}
		}
	}
	sort.SliceStable(all, func(i, j int) bool {
		a, b := all[i], all[j]
		if a.Pinned != b.Pinned {
			return a.Pinned
		}
		if x, y := overlap[a.identity()], overlap[b.identity()]; x != y {
			return x > y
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
		for _, n := range all {
			add(n)
		}
	} else {
		var hits []Hit
		if o.Hybrid {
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
			n := h.Note
			n.Content = h.Snippet
			if doc := documents[n.identity()]; !o.Hybrid && doc != nil && doc.Revision == n.Revision && strings.HasPrefix(h.Snippet, "#") {
				n.Content = sectionSummary(doc.Content, h.Snippet)
			}
			add(n)
		}
	}
	var b strings.Builder
	units := 0
	for _, n := range notes {
		if o.Limit > 0 && len(result.Sources) >= o.Limit {
			result.Truncated = true
			break
		}
		// Recheck pinned and file-linked notes after waiting for remote search.
		if o.Hybrid {
			current, err := s.Get(ctx, n.ID, n.Scope)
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
		heading := fmt.Sprintf("## %s [%s]%s\n", n.Title, n.ID, source)
		start := b.Len()
		for _, r := range heading + n.Content + "\n\n" {
			cost := 4
			if r < 128 && (unicode.IsLetter(r) || unicode.IsSpace(r) || unicode.IsDigit(r)) {
				cost = 1
			}
			if o.Budget == 0 || o.Tokens > 0 && (units+cost+3)/4 > o.Tokens {
				result.EstimatedTokens, result.Markdown, result.Truncated = (units+3)/4, b.String(), true
				return result, nil
			}
			b.WriteRune(r)
			if b.Len()-start == len(heading) {
				result.Sources = append(result.Sources, Citation{ID: n.ID, Revision: n.Revision, Source: n.Location()})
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
