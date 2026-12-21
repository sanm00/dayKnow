package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/sanm00/dayKnow/internal/remote"
	"github.com/sanm00/dayKnow/internal/search"
)

type Results struct {
	Mode     string   `json:"mode"`
	Items    []Hit    `json:"items"`
	Warnings []string `json:"warnings"`
}

func (s *Store) Search(ctx context.Context, o SearchOptions) ([]Hit, error) { return s.keyword(ctx, o) }
func (s *Store) space(purpose string) string {
	r := s.Config.Remote
	model := r.Embedding
	if purpose == "rerank" {
		model = r.Rerank
	}
	return hash([]byte(strings.Join([]string{r.BaseURL, purpose, model, "chunks-v1"}, "\x00")))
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
	return s.permitted(n, purpose)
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
			if purpose == "embed" && current.Scope == "project" {
				if e = write(path, []byte("deny"), true); e != nil {
					return e
				}
			} else if e = os.Remove(path); e != nil && !errors.Is(e, os.ErrNotExist) {
				return e
			}
			if purpose == "embed" {
				_, e = s.db.ExecContext(ctx, "DELETE FROM vectors WHERE owner=? AND id=?", current.owner, n.ID)
				return e
			}
			return nil
		}
		return write(path, []byte(n.Revision+s.space(purpose)), true)
	})
}
func (s *Store) vector(ctx context.Context, n Note, chunk string, create bool) ([]float64, error) {
	args := []any{s.space("embed"), n.owner, n.ID, n.Revision, hash([]byte(chunk))}
	var data []byte
	e := s.db.QueryRowContext(ctx, "SELECT vec FROM vectors WHERE space=? AND owner=? AND id=? AND revision=? AND chunk=?", args...).Scan(&data)
	if e == nil {
		var v []float64
		e = json.Unmarshal(data, &v)
		return v, e
	}
	if !create || !errors.Is(e, sql.ErrNoRows) {
		return nil, e
	}
	if !s.allowed(n, "embed") {
		return nil, ErrConflict
	}
	v, e := (remote.Client{Config: s.Config.Remote}).Embed(ctx, chunk)
	if e != nil {
		return nil, e
	}
	data, e = json.Marshal(v)
	if e != nil {
		return nil, e
	}
	e = s.mutate(ctx, func() error {
		current, e := s.Get(ctx, n.ID, n.Scope)
		if e != nil || current.Revision != n.Revision || !s.allowed(n, "embed") {
			return ErrConflict
		}
		_, e = s.db.ExecContext(ctx, "INSERT OR REPLACE INTO vectors VALUES(?,?,?,?,?,?)", append(args, data)...)
		return e
	})
	return v, e
}
func (s *Store) Embed(ctx context.Context, scope string) (int, error) {
	if err := s.singleTarget(); err != nil {
		return 0, err
	}
	notes, e := s.List(ctx, scope, false)
	if e != nil {
		return 0, e
	}
	count := 0
	failed := 0
	for _, n := range notes {
		if !s.allowed(n, "embed") {
			continue
		}
		done, err := s.embedNote(ctx, n)
		count += done
		if err != nil {
			failed++
		}
		if ctx.Err() != nil {
			return count, ctx.Err()
		}
	}
	if failed > 0 {
		return count, fmt.Errorf("embedding failed for %d notes", failed)
	}
	return count, nil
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

// Hybrid explicitly permits sending the query. Each note requires an independent grant.
func (s *Store) Hybrid(ctx context.Context, o SearchOptions, rerank bool) (Results, error) {
	limit := o.Limit
	if limit == 0 {
		limit = s.Config.Limit
	}
	if limit < 1 || limit > 10000 {
		return Results{}, ErrInvalid
	}
	o.Limit = max(20, limit*4)
	hits, e := s.keyword(ctx, o)
	if e != nil {
		return Results{}, e
	}
	result := Results{"keyword", hits, []string{}}
	notes, e := s.List(ctx, o.Scope, false)
	if e != nil {
		return Results{}, e
	}
	byID := map[string]Note{}
	vectors := map[string]candidate{}
	var q []float64
outer:
	for _, n := range notes {
		byID[n.identity()] = n
		if !s.allowed(n, "embed") {
			continue
		}
		for _, chunk := range search.Chunks(n.Content) {
			v, e := s.vector(ctx, n, chunk, false)
			if e != nil {
				continue
			}
			if q == nil {
				q, e = (remote.Client{Config: s.Config.Remote}).Embed(ctx, o.Query)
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
	if len(vectors) > 0 {
		result.Mode = "hybrid"
		merged := map[string]candidate{}
		for i, h := range hits {
			merged[h.identity()] = candidate{h, 1 / float64(61+i)}
		}
		for i, v := range ranked(vectors) {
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
		result.Warnings = append(result.Warnings, "vector_unavailable")
	}
	if rerank && result.Mode == "hybrid" {
		var slots []int
		var docs []string
		var selected []Hit
		for i, h := range result.Items[:min(20, len(result.Items))] {
			n, ok := byID[h.identity()]
			if !ok || n.Revision != h.Revision || !s.allowed(n, "rerank") {
				continue
			}
			slots = append(slots, i)
			docs = append(docs, h.Snippet)
			selected = append(selected, h)
		}
		if len(docs) > 1 {
			order, e := (remote.Client{Config: s.Config.Remote}).Rank(ctx, o.Query, docs)
			if e != nil {
				result.Warnings = append(result.Warnings, "rerank_unavailable")
			} else {
				for i, j := range order {
					result.Items[slots[i]] = selected[j]
				}
				result.Mode = "reranked"
			}
		} else {
			result.Warnings = append(result.Warnings, "insufficient_rerank_grants")
		}
	}
	// A remote call can outlive a concurrent revision or deletion.
	valid := result.Items[:0]
	for _, hit := range result.Items {
		current, e := s.Get(ctx, hit.ID, hit.Scope)
		if e == nil && current.Revision == hit.Revision {
			valid = append(valid, hit)
		}
		if len(valid) == limit {
			break
		}
	}
	result.Items = valid
	return result, ctx.Err()
}
