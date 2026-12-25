package store

import (
	"context"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/sanm00/dayKnow/internal/search"
)

// SmartPolicy is the per-call permission ceiling. Its zero value is local.
type SmartPolicy struct {
	AllowHybrid, AllowRerank bool
	NoTypo                   bool
}

type decisionKey struct{}

// Decision contains only routing information, never the query or note text.
type Decision struct {
	Intent            string  `json:"intent"`
	LocalScore        float64 `json:"local_score"`
	Reason            string  `json:"reason"`
	Rerank            string  `json:"rerank"`
	EmbeddingRequests int     `json:"embedding_requests"`
	RerankRequests    int     `json:"rerank_requests"`
	CacheHit          bool    `json:"cache_hit"`
	ElapsedMS         float64 `json:"elapsed_ms"`
}

func (s *Store) Smart(ctx context.Context, o SearchOptions, policy SmartPolicy) (Results, error) {
	started := time.Now()
	if err := ctx.Err(); err != nil {
		return Results{}, err
	}
	if policy.AllowRerank && !policy.AllowHybrid || o.Limit < 0 || o.Limit > 10000 {
		return Results{}, ErrInvalid
	}
	limit := o.Limit
	if limit == 0 {
		limit = s.Config.Limit
	}
	pool := o.RerankCandidates
	if pool == 0 {
		pool = s.Config.Search.Candidates
	}
	if pool < 2 || pool > 100 || limit < 1 || limit > 10000 {
		return Results{}, ErrInvalid
	}
	d := &Decision{Intent: search.Intent(o.Query), Rerank: "not_needed"}
	defer func() { d.ElapsedMS = float64(time.Since(started)) / 1e6 }()
	localOnly := s.localQueryReason(o)
	switch {
	case localOnly != "": // Privacy takes precedence over mode and permissions.
	case d.Intent == "sensitive" || d.Intent == "literal":
		localOnly = d.Intent
	case !policy.AllowHybrid:
		localOnly = "local_only"
	case !s.Config.Remote.Enabled:
		localOnly = "remote_disabled"
	}
	o.Limit = max(limit, 3)
	if localOnly == "" {
		o.Limit = max(pool, limit*4)
	}
	hits, _, effective, err := s.guided(ctx, o, s.Config.Search.Typo && !policy.NoTypo, true)
	if err != nil {
		return Results{}, err
	}
	// A single incidental term in a long passage can produce a false
	// positive. Check other leading passages before abstaining.
	if len(hits) > 0 {
		score := func(h Hit) float64 { return search.Confidence(effective, h.Title, h.Snippet, s.Config.Search.Synonyms) }
		d.LocalScore = score(hits[0])
		if hits[0].Freshness != "current" {
			d.LocalScore *= .5
		} else if d.Intent == "question" && d.LocalScore < .15 && len(search.Anchors(effective)) == 0 {
			supported := slices.ContainsFunc(hits[:min(3, len(hits))], func(h Hit) bool {
				return utf8.RuneCountInString(h.Snippet) <= 96 || score(h) >= .15
			})
			if !supported {
				hits = hits[:0]
			}
		}
	}
	result := Results{Mode: "keyword", Items: hits[:min(limit, len(hits))], Warnings: []string{}, Decision: d}
	switch {
	case localOnly != "":
		d.Reason = localOnly
	case len(hits) > 0 && d.LocalScore >= s.Config.Search.Smart.ConfidenceThreshold && d.Intent != "comparison":
		d.Reason = "local_evidence"
	default:
		d.Reason = "weak_local"
		if len(hits) == 0 {
			d.Reason = "local_miss"
		} else if d.Intent == "comparison" {
			d.Reason = "comparison"
		}
		result.Items = hits
		rerank := policy.AllowRerank && s.Config.Search.Smart.AutoRerank
		if !rerank {
			d.Rerank = "disabled"
		}
		ctx = context.WithValue(ctx, decisionKey{}, d)
		return s.fuse(ctx, o, limit, pool, rerank, true, result)
	}
	// A linked example is a second passage, never a second vote for a
	// document. Only use a spare local slot, after ranking and routing.
	if d.Intent == "question" && len(hits) > 0 && len(hits) < limit && hits[0].Freshness == "current" && strings.Contains(hits[0].Snippet, "`") {
		first := hits[0]
		n, err := s.load(first.owner, first.ID, false)
		if err == nil && n.Revision == first.Revision {
			if name, line := search.LinkedExample(s.visible(n).Content, first.Snippet); line != "" {
				result.Items = append(result.Items, Hit{Note: first.Note, Snippet: line, ExampleFor: name})
			}
		}
	}
	return result, ctx.Err()
}
