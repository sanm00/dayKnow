package store

import (
	"context"
	"fmt"
	"strings"
)

type ContextOptions struct {
	Task   string
	Budget int // Maximum Unicode code points, including citations.
}
type ContextResult struct {
	Markdown  string `json:"markdown"`
	Truncated bool   `json:"truncated"`
}

func (s *Store) BuildContext(ctx context.Context, o ContextOptions) (ContextResult, error) {
	if o.Budget < 0 {
		return ContextResult{}, ErrInvalid
	}
	if o.Budget == 0 {
		o.Budget = s.Config.Budget
	}
	var notes []Note
	if o.Task == "" {
		var err error
		notes, err = s.List(ctx, "", false)
		if err != nil {
			return ContextResult{}, err
		}
	} else {
		hits, err := s.Search(ctx, SearchOptions{Query: o.Task})
		if err != nil {
			return ContextResult{}, err
		}
		for _, h := range hits {
			n := h.Note
			n.Content = h.Snippet
			notes = append(notes, n)
		}
	}
	var b strings.Builder
	for _, n := range notes {
		line := []rune(fmt.Sprintf("## %s [%s]\n%s\n\n", n.Title, n.ID, n.Content))
		if len(line) > o.Budget {
			b.WriteString(string(line[:o.Budget]))
			return ContextResult{b.String(), true}, nil
		}
		b.WriteString(string(line))
		o.Budget -= len(line)
	}
	return ContextResult{Markdown: b.String()}, nil
}
