package store

import (
	"context"
	"slices"
	"strings"
)

// Relations are resolved only among published notes visible to this client.
type Relations struct {
	Outgoing  []Note `json:"outgoing"`
	Backlinks []Note `json:"backlinks"`
	Related   []Note `json:"related"`
}

func (s *Store) Links(ctx context.Context, id, scope string) (Relations, error) {
	r := Relations{Outgoing: []Note{}, Backlinks: []Note{}, Related: []Note{}}
	base, e := s.rawGet(ctx, id, scope)
	if e != nil {
		return r, e
	}
	notes, e := s.rawList(ctx, scope, "notes")
	if e != nil {
		return r, e
	}
	baseContent := s.visible(base).Content
	for _, n := range notes {
		if n.ID == id {
			continue
		}
		// Compare identities before two distinct values can collapse to [EMAIL].
		sameTask := base.Task != "" && n.Task == base.Task
		related := n.Freshness == "current" && (sameTask || slices.ContainsFunc(n.Tags, func(t string) bool {
			return t != "" && slices.Contains(base.Tags, t)
		}))
		n = s.visible(n)
		out := strings.Contains(baseContent, "[["+n.ID+"]]")
		in := strings.Contains(n.Content, "[["+id+"]]")
		n.Content = ""
		if out {
			r.Outgoing = append(r.Outgoing, n)
		}
		if in {
			r.Backlinks = append(r.Backlinks, n)
		}
		if !out && !in && related {
			r.Related = append(r.Related, n)
		}
	}
	return r, nil
}
