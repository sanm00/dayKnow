package store

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/sanm00/dayKnow/internal/search"
)

// A new grant gets a new generation so revoking and granting again cannot
// restart old requests. The endpoint, model and chunker are part of space().
func (s *Store) spaceGrant(owner string) string {
	return s.purposeGrant(owner, "embed")
}
func (s *Store) purposeGrant(owner, purpose string) string {
	if !projectID.MatchString(owner) || purpose != "embed" && purpose != "rerank" {
		return ""
	}
	b, e := os.ReadFile(s.path("grants", owner, "space-"+purpose))
	key, generation, _ := strings.Cut(string(b), ":")
	if e != nil || key != s.space(purpose) || !validID.MatchString(generation) {
		return ""
	}
	return string(b)
}

func (s *Store) AuthorizeSpace(ctx context.Context, revoke bool) error {
	return s.SetSpaceGrant(ctx, "embed", revoke)
}
func (s *Store) SetSpaceGrant(ctx context.Context, purpose string, revoke bool) error {
	if len(s.keys) != 1 || len(s.targets) != 1 || purpose != "embed" && purpose != "rerank" {
		return ErrInvalid
	}
	if !revoke && !s.Config.Remote.Enabled {
		return fmt.Errorf("%w: remote.enabled is false", ErrInvalid)
	}
	k := s.keys[0]
	return s.mutate(ctx, func() error {
		path := s.path("grants", k, "space-"+purpose)
		if revoke {
			if e := os.Remove(path); e != nil && !errors.Is(e, os.ErrNotExist) {
				return e
			}
			if purpose == "rerank" {
				return nil
			}
			return s.purgeVectors(ctx, k, "")
		}
		if s.purposeGrant(k, purpose) != "" {
			return nil
		}
		var nonce [16]byte
		rand.Read(nonce[:])
		return write(path, []byte(fmt.Sprintf("%s:%x", s.space(purpose), nonce)), true)
	})
}

// Only scan the full record if a grant would otherwise allow sending it.
func (s *Store) permitted(n Note, purpose string) bool {
	return s.hasGrant(n, purpose) && !protectedNote(n)
}

// A note-level opt-out overrides any space grant, even after a new revision.
// Unreadable permission files fail closed.
func (s *Store) hasGrant(n Note, purpose string) bool {
	b, e := os.ReadFile(s.grant(n, purpose))
	if e == nil {
		if string(b) == "deny" {
			return false
		}
		if string(b) == n.Revision+s.space(purpose) {
			return true
		}
		if len(b) != 128 || strings.Trim(string(b), "0123456789abcdef") != "" {
			return false
		}
	} else if !errors.Is(e, os.ErrNotExist) {
		return false
	}
	return s.purposeGrant(n.owner, purpose) != ""
}

func (s *Store) Queued(n Note) bool {
	if n.Status != "draft" || n.SourceKey == "" || !s.Config.Remote.Enabled {
		return false
	}
	grant := s.spaceGrant(n.owner)
	if grant == "" || !s.permitted(n, "embed") {
		return false
	}
	b, e := os.ReadFile(s.grant(n, "pending"))
	return e == nil && string(b) == n.Revision+grant
}

var ErrPublishedEmbedding = errors.New("笔记已发布，但向量化失败")

func (s *Store) embedNote(ctx context.Context, n Note) (int, error) {
	r, e := s.runEmbeddings(ctx, []Note{n}, EmbedOptions{Workers: 1, BatchSize: 1, Rate: 10})
	return r.Ready, e
}

type EmbeddingStats struct {
	Name             string `json:"name"`
	Model            string `json:"model"`
	Enabled          bool   `json:"enabled"`
	RerankAuthorized bool   `json:"rerank_authorized"`
	Authorized       bool   `json:"space_authorized"`
	Published        int    `json:"published"`
	Excluded         int    `json:"excluded"`
	Queued           int    `json:"queued_drafts"`
	Total            int    `json:"total_chunks"`
	Ready            int    `json:"ready_chunks"`
	Pending          int    `json:"pending_chunks"`
	Failed           int    `json:"failed_chunks"`
}

// Count unique cache keys of current permitted revisions, not old model rows.
func (s *Store) EmbeddingProgress(ctx context.Context) (EmbeddingStats, error) {
	var r EmbeddingStats
	if len(s.keys) != 1 || len(s.targets) != 1 {
		return r, ErrInvalid
	}
	return s.progress(ctx)
}
func (s *Store) progress(ctx context.Context) (EmbeddingStats, error) {
	var r EmbeddingStats
	k := s.keys[0]
	r.Name = s.targets[k].name
	r.Enabled = s.Config.Remote.Enabled
	r.Model = s.Config.Remote.Embedding
	r.Authorized = s.spaceGrant(k) != ""
	r.RerankAuthorized = s.purposeGrant(k, "rerank") != ""
	drafts, e := s.List(ctx, "", true)
	if e != nil {
		return r, e
	}
	for _, n := range drafts {
		if s.WillEmbed(n) {
			r.Queued++
		}
	}
	notes, e := s.List(ctx, "", false)
	if e != nil {
		return r, e
	}
	r.Published = len(notes)
	for _, n := range notes {
		if !s.permitted(n, "embed") {
			r.Excluded++
			continue
		}
		hashes := map[string]bool{}
		for _, chunk := range search.Chunks(n.Content) {
			hashes[hash([]byte(chunk))] = true
		}
		r.Total += len(hashes)
		rows, err := s.db.QueryContext(ctx, `SELECT chunk,0 FROM vectors WHERE owner=?1 AND space=?2 AND id=?3 AND revision=?4
 UNION ALL SELECT chunk,1 FROM failed_chunks WHERE owner=?1 AND space=?2 AND id=?3 AND revision=?4`, k, s.space("embed"), n.ID, n.Revision)
		if err != nil {
			return r, err
		}
		for rows.Next() {
			var key string
			var failed bool
			if err = rows.Scan(&key, &failed); err != nil {
				rows.Close()
				return r, err
			}
			if hashes[key] {
				delete(hashes, key)
				if failed {
					r.Failed++
				} else {
					r.Ready++
				}
			}
		}
		if err = rows.Err(); err != nil {
			return r, err
		}
	}
	r.Pending = r.Total - r.Ready
	return r, nil
}

type ImportEmbedding struct {
	Queued   int `json:"queued_drafts"`
	Ready    int `json:"ready_chunks"`
	Excluded int `json:"excluded"`
	Failed   int `json:"failed_notes"`
}

// Schedule only files matched by this import. Do not process other notes,
// unrelated duplicates, trashed sources, rejected drafts or older revisions.
func (b *batch) planEmbeddings() error {
	s := b.store
	grant := s.spaceGrant(b.key)
	if grant == "" {
		return ErrConflict
	}
	seen := map[string]bool{}
	for _, item := range b.report.Items {
		switch item.Action {
		case "create", "revise", "unchanged":
		default:
			continue
		}
		if item.ID == "" || seen[item.ID] {
			continue
		}
		seen[item.ID] = true
		n, e := s.load(b.key, item.ID, true)
		if errors.Is(e, os.ErrNotExist) {
			n, e = s.load(b.key, item.ID, false)
		}
		if errors.Is(e, os.ErrNotExist) {
			b.report.Embedding.Excluded++
			continue
		}
		if e != nil {
			return e
		}
		if n.Status == "rejected" || !s.permitted(n, "embed") {
			b.report.Embedding.Excluded++
			continue
		}
		if n.Status == "draft" {
			if e = write(s.grant(n, "pending"), []byte(n.Revision+grant), true); e != nil {
				return e
			}
			b.report.Embedding.Queued++
		} else {
			n.Content = ""
			b.published = append(b.published, n)
		}
	}
	return nil
}

func (s *Store) purgeVectors(ctx context.Context, owner, id string) error {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	for _, table := range []string{"vectors", "failed_chunks"} {
		if _, e = tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE owner=? AND (?='' OR id=?)", owner, id, id); e != nil {
			return e
		}
	}
	return tx.Commit()
}
