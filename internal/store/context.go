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
	Task   string
	Files  []string
	Tokens int
	Budget int // Maximum Unicode code points, including citations.
}
type ContextResult struct {
	EstimatedTokens int    `json:"estimated_tokens"`
	Markdown        string `json:"markdown"`
	Truncated       bool   `json:"truncated"`
}

func (s *Store) BuildContext(ctx context.Context, o ContextOptions) (ContextResult, error) {
	if o.Budget < 0 || o.Tokens < 0 {
		return ContextResult{}, ErrInvalid
	}
	if o.Budget == 0 {
		o.Budget = s.Config.Budget
	}
	all, e := s.List(ctx, "", false)
	if e != nil {
		return ContextResult{}, e
	}
	var notes []Note
	seen := map[string]bool{}
	add := func(n Note) {
		if !seen[n.identity()] && n.Freshness == "current" {
			notes = append(notes, n)
			seen[n.identity()] = true
		}
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].Pinned && !all[j].Pinned })
	for _, n := range all {
		if n.Pinned {
			add(n)
		}
		for _, file := range o.Files {
			if slices.Contains(n.Files, file) {
				add(n)
			}
		}
	}
	if o.Task == "" {
		for _, n := range all {
			add(n)
		}
	} else {
		hits, e := s.Search(ctx, SearchOptions{Query: o.Task})
		if e != nil {
			return ContextResult{}, e
		}
		for _, h := range hits {
			n := h.Note
			n.Content = h.Snippet
			add(n)
		}
	}
	var b strings.Builder
	units := 0
	for _, n := range notes {
		source := ""
		if len(s.keys) > 1 {
			source = " [" + n.Location() + "]"
		}
		for _, r := range fmt.Sprintf("## %s [%s]%s\n%s\n\n", n.Title, n.ID, source, n.Content) {
			cost := 4
			if r < 128 && (unicode.IsLetter(r) || unicode.IsSpace(r) || unicode.IsDigit(r)) {
				cost = 1
			}
			if o.Budget == 0 || o.Tokens > 0 && (units+cost+3)/4 > o.Tokens {
				return ContextResult{(units + 3) / 4, b.String(), true}, nil
			}
			b.WriteRune(r)
			o.Budget--
			units += cost
		}
	}
	return ContextResult{EstimatedTokens: (units + 3) / 4, Markdown: b.String()}, nil
}
