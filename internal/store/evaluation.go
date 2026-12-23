package store

import (
	"context"
	"github.com/sanm00/dayKnow/internal/search"
	"slices"
	"strings"
)

// VectorSearch isolates the vector component of Hybrid for evaluation.
// The query can leave the device. Only previously authorized vectors participate.
func (s *Store) VectorSearch(ctx context.Context, o SearchOptions) (Results, error) {
	if o.Limit < 1 || o.Limit > 10000 || o.Query == "" {
		return Results{}, ErrInvalid
	}
	if reason := s.localQueryReason(o); reason != "" {
		return s.localFallback(ctx, o, reason)
	}
	notes, err := s.List(ctx, o.Scope, false)
	if err != nil {
		return Results{}, err
	}
	r := Results{Mode: "vector"}
	for _, c := range ranked(s.vectorCandidates(ctx, o.Filter.Select(notes), o.Query)) {
		n, e := s.Get(ctx, c.hit.ID, c.hit.Scope)
		if e == nil && n.Revision == c.hit.Revision && s.allowed(n, "embed") {
			r.Items = append(r.Items, c.hit)
		}
		if len(r.Items) == o.Limit {
			break
		}
	}
	if len(r.Items) == 0 {
		r.Warnings = []string{"vector_unavailable"}
	}
	return r, ctx.Err()
}

// EvaluationDraft fixes tie-breaking IDs across disposable benchmark libraries.
func (s *Store) EvaluationDraft(id, body string) (Note, error) {
	return s.EvaluationDocument(id, body, body)
}
func (s *Store) EvaluationDocument(id, title, body string) (Note, error) {
	if len(s.keys) != 1 || len(s.targets) != 1 || !validID.MatchString(id) {
		return Note{}, ErrInvalid
	}
	return s.saveDraft(s.keys[0], Note{ID: id, Proposal: Proposal{Title: title, Content: body, Scope: "project"}}, false)
}

// EvaluationCoverage fingerprints usable chunks and rerank grants, not vector values.
func (s *Store) EvaluationCoverage(ctx context.Context, notes []Note, dimension int, rank bool) (string, int) {
	var entries []string
	count := 0
	for _, n := range notes {
		if rank && s.allowed(n, "rerank") {
			entries = append(entries, "rank:"+n.ID)
		}
		if !s.allowed(n, "embed") {
			continue
		}
		for _, chunk := range search.Chunks(n.Content) {
			if v, e := s.vector(ctx, n, chunk); e == nil && len(v) == dimension {
				entries = append(entries, n.ID+":"+hash([]byte(chunk)))
				count++
			}
		}
	}
	slices.Sort(entries)
	return hash([]byte(strings.Join(entries, "\n"))), count
}
