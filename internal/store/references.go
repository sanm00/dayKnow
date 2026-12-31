package store

import (
	"context"
	"slices"
	"sort"
	"strings"
	"unicode"
)

// ReferenceCandidate is a lead for a new investigation. It must never be
// appended to Markdown or Sources, or passed through remote ranking.
type ReferenceCandidate struct {
	Validity      string `json:"validity"`
	Applicability string `json:"applicability"`
	Commit        string `json:"commit,omitempty"`
	ReviewID      string `json:"review_id,omitempty"`
	ReviewAction  string `json:"review_action,omitempty"`
	Citation
	Space                string   `json:"space,omitempty"`
	Freshness            string   `json:"freshness"`
	EvidenceState        string   `json:"evidence_state"`
	Title                string   `json:"title"`
	Snippet              string   `json:"snippet,omitempty"`
	Issues               []string `json:"issues"`
	EvidenceReason       string   `json:"evidence_reason,omitempty"`
	ReviewAfter          string   `json:"review_after,omitempty"`
	VerificationSource   string   `yaml:"-" json:"verification_source,omitempty"`
	VerifiedAt           string   `json:"verified_at,omitempty"`
	Redacted             bool     `json:"redacted,omitempty"`
	RequiresVerification bool     `json:"requires_verification"`
}

func (r ReferenceCandidate) ReviewTarget() ReviewTarget {
	return ReviewTarget{Citation: r.Citation, ReviewID: r.ReviewID}
}

func (n Note) reviewAction() string {
	if n.Redacted || n.Owner != OwnerAgent {
		return "manual_only"
	}
	if slices.Contains(n.Issues, "source_changed") {
		return "sync_source"
	}
	return "verify_evidence"
}

func (n Note) referenceEligible() bool {
	if n.Status != "published" || len(n.Issues) == 0 {
		return false
	}
	// Check every issue, including those hidden behind a primary "due".
	for _, issue := range n.Issues {
		switch issue {
		case "due", "changed", "source_changed":
		case "unknown":
			switch n.EvidenceReason {
			case "repository_unavailable", "commit_unavailable", "head_unavailable", "baseline_file_unavailable":
			default:
				return false
			}
		default:
			return false
		}
	}
	return true
}

func tokenUnits(r rune) int {
	if r < 128 && (unicode.IsLetter(r) || unicode.IsSpace(r) || unicode.IsDigit(r)) {
		return 1
	}
	return 4
}

// Bound the auxiliary text independently so it cannot displace current
// citations. Identifiers and issue codes are structured metadata.
func (s *Store) references(ctx context.Context, result *ContextResult, o ContextOptions, eligible []Note, overlap map[string]int) error {
	if len(eligible) == 0 {
		return nil
	}
	matches := map[string]Hit{}
	order := map[string]int{}
	if o.Task != "" {
		filter := o.Filter
		filter.CurrentOnly, filter.referenceOnly = false, true
		hits, _, _, err := s.Guided(ctx, SearchOptions{Filter: filter, Query: o.Task, Limit: 40}, false)
		if err != nil {
			return err
		}
		for i, h := range hits {
			order[h.identity()] = i + 1
			matches[h.identity()] = h
		}
	}
	// Query ranking breaks ties between equally strong file matches.
	var ranked []Note
	for _, n := range eligible {
		h, ok := matches[n.identity()]
		if ok && h.Revision == n.Revision {
			n.Content = passageSummary(n.Content, h.Snippet)
		} else if overlap[n.identity()] == 0 && o.Filter.Task == "" && o.Filter.Commit == "" && len(o.Filter.Files) == 0 {
			continue
		}
		ranked = append(ranked, n)
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		a, b := ranked[i], ranked[j]
		if x, y := overlap[a.identity()], overlap[b.identity()]; x != y {
			return x > y
		}
		if x, y := order[a.identity()], order[b.identity()]; x != y {
			return y == 0 || x != 0 && x < y
		}
		return a.Updated > b.Updated
	})
	limit := 2
	if o.Limit > 0 {
		limit = min(limit, o.Limit)
	}
	units, chars := min(o.Tokens, 160)*4, min(o.Budget, 640)
	start := units
	for _, n := range ranked {
		if len(result.ReferenceCandidates) == limit || units <= 0 || chars <= 0 {
			break
		}
		// The main search may have waited for a remote result. Never use
		// a previously visible note after replacement, archival or revision.
		one, err := s.Owner(n)
		if err != nil {
			continue
		}
		now, err := one.Get(ctx, n.ID, n.Scope)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil || now.Revision != n.Revision || !now.referenceEligible() {
			continue
		}
		left := min(limit, len(ranked)) - len(result.ReferenceCandidates)
		available, room := units/left, chars/left
		take := func(text string, maxRunes int) string {
			var b strings.Builder
			for _, r := range text {
				cost := tokenUnits(r)
				if available < cost || room == 0 || maxRunes == 0 {
					break
				}
				units, available = units-cost, available-cost
				chars, room, maxRunes = chars-1, room-1, maxRunes-1
				b.WriteRune(r)
			}
			return b.String()
		}
		review := now.NextReview
		if review == "" {
			review = now.ReviewAfter
		}
		title := take(n.Title, 60)
		if title == "" {
			continue
		}
		space := ""
		if n.Scope == "global" {
			space = "default"
		} else if n.Space != "" {
			space = hubSelector(n.Space)
		}
		result.ReferenceCandidates = append(result.ReferenceCandidates, ReferenceCandidate{
			ReviewAction: now.reviewAction(),
			Citation:     Citation{Owner: n.Owner, ID: n.ID, Revision: n.Revision, Source: n.Location()},
			Validity:     now.Validity, Applicability: now.Applicability, Commit: now.Commit,
			Space: space, Freshness: now.Freshness, EvidenceState: now.EvidenceState,
			Title: title, Snippet: take(strings.TrimSpace(n.Content), 320), Issues: now.Issues,
			EvidenceReason: now.EvidenceReason, ReviewAfter: review, VerifiedAt: now.VerifiedAt, VerificationSource: now.VerificationSource,
			Redacted: n.Redacted, RequiresVerification: true,
		})
		result.Redacted = result.Redacted || n.Redacted
	}
	result.ReferenceTokens = (start - units + 3) / 4
	return nil
}
