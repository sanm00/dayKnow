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
	base, e := s.Get(ctx, id, scope)
	if e != nil {
		return r, e
	}
	notes, e := s.List(ctx, scope, false)
	if e != nil {
		return r, e
	}
	for _, n := range notes {
		if n.ID == id {
			continue
		}
		out := strings.Contains(base.Content, "[["+n.ID+"]]")
		in := strings.Contains(n.Content, "[["+id+"]]")
		n.Content = ""
		if out {
			r.Outgoing = append(r.Outgoing, n)
		}
		if in {
			r.Backlinks = append(r.Backlinks, n)
		}
		if !out && !in && n.Freshness == "current" && ((base.Task != "" && n.Task == base.Task) || slices.ContainsFunc(n.Tags, func(t string) bool { return t != "" && slices.Contains(base.Tags, t) })) {
			r.Related = append(r.Related, n)
		}
	}
	return r, nil
}
