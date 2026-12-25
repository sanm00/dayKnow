package store

import (
	"context"
	"slices"

	"github.com/sanm00/dayKnow/internal/search"
)

// A query can itself be sensitive even when every candidate is public.
// Apply this before query-vector cache lookup and before any remote mode.
func (s *Store) localQueryReason(o SearchOptions) string {
	switch {
	case o.Scope == "personal" || (o.Scope == "" && slices.Contains(s.keys, "personal")):
		return "personal_scope"
	case search.ProtectedTags(o.Filter.Tags):
		return "protected_tag"
	case search.Sensitive(o.Query):
		return "sensitive"
	}
	return ""
}

func (s *Store) localFallback(ctx context.Context, o SearchOptions, reason string) (Results, error) {
	items, _, _, err := s.Guided(ctx, o, s.Config.Search.Typo)
	return Results{Mode: "keyword", Items: items, Warnings: []string{reason}}, err
}
