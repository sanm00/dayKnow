package store

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"sort"
	"strings"

	"github.com/sanm00/dayKnow/internal/privacy"
	"github.com/sanm00/dayKnow/internal/remote"
)

type Results struct {
	Decision *Decision `json:"decision,omitempty"`
	Mode     string    `json:"mode"`
	Items    []Hit     `json:"items"`
	Warnings []string  `json:"warnings"`
}

func (s *Store) Search(ctx context.Context, o SearchOptions) ([]Hit, error) {
	return s.keyword(ctx, o, true)
}
func (s *Store) space(purpose string) string {
	r := s.Config.Remote
	model := r.Embedding
	if purpose == "rerank" {
		model = r.Rerank
	}
	return hash([]byte(strings.Join([]string{r.BaseURL, purpose, model, "chunks-v1"}, "\x00")))
}

// Rules invalidate vectors and query caches independently of the grant.
func (s *Store) vectorSpace() string {
	return hash([]byte(s.space("embed") + "/privacy/" + privacy.Version))
}
func (s *Store) grant(n Note, purpose string) string {
	return s.path("grants", n.owner, n.ID+"-"+purpose)
}
func (s *Store) allowed(n Note, purpose string) bool {
	if !s.Config.Remote.Enabled || n.Status != "published" || s.checkSpaces(false) != nil {
		return false
	}
	current, e := s.load(n.owner, n.ID, false)
	if e != nil || current.Revision != n.Revision {
		return false
	}
	return s.permitted(current, purpose)
}
func (s *Store) Authorize(ctx context.Context, n Note, purpose string, revoke bool) error {
	if purpose != "embed" && purpose != "rerank" {
		return ErrInvalid
	}
	return s.mutate(ctx, func() error {
		current, e := s.Get(ctx, n.ID, n.Scope)
		if e != nil {
			return e
		}
		if current.Revision != n.Revision {
			return ErrConflict
		}
		path := s.grant(current, purpose)
		if revoke {
			if current.Scope == "project" {
				if e = write(path, []byte("deny"), true); e != nil {
					return e
				}
			} else if e = os.Remove(path); e != nil && !errors.Is(e, os.ErrNotExist) {
				return e
			}
			if purpose == "embed" {
				return s.purgeVectors(ctx, current.owner, n.ID)
			}
			return nil
		}
		return write(path, []byte(n.Revision+s.space(purpose)), true)
	})
}
func (s *Store) vector(ctx context.Context, n Note, chunk string) ([]float64, error) {
	args := []any{s.vectorSpace(), n.owner, n.ID, n.Revision, hash([]byte(chunk))}
	var data []byte
	e := s.db.QueryRowContext(ctx, "SELECT vec FROM vectors WHERE space=? AND owner=? AND id=? AND revision=? AND chunk=?", args...).Scan(&data)
	if e == nil {
		var v []float64
		e = json.Unmarshal(data, &v)
		return v, e
	}
	return nil, e
}
func (s *Store) Embed(ctx context.Context, scope string) (int, error) {
	r, e := s.EmbedWithOptions(ctx, scope, EmbedOptions{Workers: 1, BatchSize: 1, Rate: 10})
	return r.Ready, e
}

type candidate struct {
	hit   Hit
	score float64
}

func ranked(m map[string]candidate) []candidate {
	a := make([]candidate, 0, len(m))
	for _, v := range m {
		a = append(a, v)
	}
	sort.Slice(a, func(i, j int) bool {
		if a[i].score == a[j].score {
			return a[i].hit.ID < a[j].hit.ID
		}
		return a[i].score > a[j].score
	})
	return a
}

func (s *Store) vectorCandidates(ctx context.Context, notes []Note, query string) map[string]candidate {
	vectors := map[string]candidate{}
	var q []float64
outer:
	for _, n := range notes {

		if !s.allowed(n, "embed") {
			continue
		}
		for _, chunk := range remoteChunks(n) {
			v, e := s.vector(ctx, n, chunk)
			if e != nil {
				continue
			}
			if q == nil {
				q, e = s.embedQuery(ctx, query, len(v))
				if e != nil {
					break outer
				}
			}
			sim, ok := remote.Cosine(q, v)
			if !ok {
				continue
			}
			if prev, exists := vectors[n.identity()]; !exists || sim > prev.score {
				h := Hit{Note: n, Snippet: chunk}
				h.Content = ""
				vectors[n.identity()] = candidate{h, sim}
			}
		}
	}
	return vectors
}

// Hybrid permits sending the query. Reranking requires independent note grants.
func (s *Store) Hybrid(ctx context.Context, o SearchOptions, rerank bool) (Results, error) {
	return s.hybrid(ctx, o, rerank, false)
}

// Auto permits remote query embedding and conditional reranking of granted
// candidates. Agreement between lexical and vector leaders skips the latter.
func (s *Store) Auto(ctx context.Context, o SearchOptions) (Results, error) {
	return s.hybrid(ctx, o, true, true)
}
func (s *Store) hybrid(ctx context.Context, o SearchOptions, rerank, auto bool) (Results, error) {
	limit := o.Limit
	if limit == 0 {
		limit = s.Config.Limit
	}
	if limit < 1 || limit > 10000 {
		return Results{}, ErrInvalid
	}
	pool := o.RerankCandidates
	if pool == 0 {
		pool = 20
	}
	if pool < 2 || pool > 100 {
		return Results{}, ErrInvalid
	}
	if reason := s.localQueryReason(o); reason != "" {
		return s.localFallback(ctx, o, reason)
	}
	o.Limit = max(pool, limit*4)
	hits, e := s.keyword(ctx, o, false)
	if e != nil {
		return Results{}, e
	}
	return s.fuse(ctx, o, limit, pool, rerank, auto, Results{Mode: "keyword", Items: hits, Warnings: []string{}})
}

// The caller has already selected lexical candidates. Smart supplies its
// local passages here so a remote failure preserves the original ranking.
func (s *Store) fuse(ctx context.Context, o SearchOptions, limit, pool int, rerank, auto bool, result Results) (Results, error) {
	hits := result.Items
	d := result.Decision
	notes, e := s.rawList(ctx, o.Scope, "notes")
	if e != nil {
		return Results{}, e
	}
	visible := notes[:0]
	byID := map[string]Note{}
	for _, n := range notes {
		if safe, ok := s.filtered(n, o.Filter); ok {
			visible = append(visible, safe)
			byID[n.identity()] = safe
		}
	}
	vectors := s.vectorCandidates(ctx, visible, o.Query)
	if d != nil && len(vectors) > 0 {
		for key, v := range vectors {
			if v.score < s.Config.Search.Smart.MinimumSimilarity {
				delete(vectors, key)
			}
		}
		if len(vectors) == 0 {
			d.Reason = "weak_vectors"
		}
	}
	if len(vectors) > 0 {
		result.Mode = "hybrid"
		merged := map[string]candidate{}
		for i, h := range hits {
			merged[h.identity()] = candidate{h, 1 / float64(61+i)}
		}
		ordered := ranked(vectors)
		if auto && len(hits) > 0 && hits[0].identity() == ordered[0].hit.identity() {
			rerank = false
			if d != nil {
				d.Rerank = "leaders_agree"
			}
		}
		for i, v := range ordered {
			if i >= o.Limit {
				break
			}
			v.score = merged[v.hit.identity()].score + 1/float64(61+i)
			merged[v.hit.identity()] = v
		}
		result.Items = nil
		for _, v := range ranked(merged) {
			result.Items = append(result.Items, v.hit)
		}
	} else {
		// A partial lexical match must not receive the same RRF vote as
		// an exact match. Relax only when both strict and vector pools are empty.
		if d == nil && len(hits) == 0 {
			result.Items, e = s.Search(ctx, o)
			if e != nil {
				return Results{}, e
			}
		}
		if d == nil || d.Reason != "weak_vectors" {
			result.Warnings = append(result.Warnings, "vector_unavailable")
		}
	}
	if rerank && result.Mode == "hybrid" {
		var slots []int
		var docs []string
		var selected []Hit
		for i, h := range result.Items[:min(pool, len(result.Items))] {
			n, ok := byID[h.identity()]
			if !ok || n.Revision != h.Revision || !s.allowed(n, "rerank") {
				continue
			}
			slots = append(slots, i)
			docs = append(docs, rankText(n, h, o.Query))
			selected = append(selected, h)
		}
		if len(docs) > 1 {
			order, e := (remote.Client{Config: s.Config.Remote}).Rank(s.TrackUsage(ctx), o.Query, docs)
			if e != nil {
				if d != nil {
					d.Rerank = "unavailable"
				}
				result.Warnings = append(result.Warnings, "rerank_unavailable")
			} else {
				for i, j := range order {
					result.Items[slots[i]] = selected[j]
				}
				result.Mode = "reranked"
				if d != nil {
					d.Rerank = "applied"
				}
			}
		} else if d != nil {
			d.Rerank = "insufficient_grants"
		} else if !auto {
			result.Warnings = append(result.Warnings, "insufficient_rerank_grants")
		}
	}
	// A remote call can outlive a concurrent revision or deletion.
	valid := result.Items[:0]
	for _, hit := range result.Items {
		one, err := s.Owner(hit.Note)
		if err != nil {
			continue
		}
		current, e := one.Get(ctx, hit.ID, hit.Scope)
		if e == nil && current.Revision == hit.Revision && o.Filter.Match(current) {
			valid = append(valid, hit)
		}
		if len(valid) == limit {
			break
		}
	}
	result.Items = valid
	return result, ctx.Err()
}
