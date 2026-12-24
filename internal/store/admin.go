package store

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/sanm00/dayKnow/internal/config"
	"gopkg.in/yaml.v3"
)

func (s *Store) Home() string { return s.home }

// UpdateConfig reads the latest version under the library lock before replacing it.
func (s *Store) UpdateConfig(ctx context.Context, key, value string) error {
	return s.mutate(ctx, func() error {
		path := filepath.Join(s.home, "config.yaml")
		info, e := os.Lstat(path)
		if e != nil {
			return e
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("%w: config.yaml must be a regular file", ErrInvalid)
		}
		raw, e := os.ReadFile(path)
		if e != nil {
			return e
		}
		cfg, e := config.Parse(raw)
		if e != nil {
			return ErrInvalid
		}
		if e = cfg.Set(key, value); e != nil {
			return fmt.Errorf("%w: %v", ErrInvalid, e)
		}
		raw, e = yaml.Marshal(cfg)
		if e != nil {
			return e
		}
		if e = write(path, raw, true); e != nil {
			return e
		}
		s.Config = cfg
		return nil
	})
}

// CheckIndex checks the selected source without repairing it.
func (s *Store) CheckIndex(ctx context.Context) error {
	if _, e := s.Search(ctx, SearchOptions{Query: "dayknow", Limit: 1}); e != nil {
		return fmt.Errorf("FTS5: %w", e)
	}
	var status string
	if e := s.db.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&status); e != nil {
		return e
	}
	if status != "ok" {
		return fmt.Errorf("SQLite integrity check failed; back up the library before rebuilding")
	}
	notes, e := s.List(ctx, "", false)
	if e != nil {
		return e
	}
	byID := make(map[string]Note, len(notes))
	for _, n := range notes {
		byID[n.ID] = n
	}
	rows, e := s.db.QueryContext(ctx, "SELECT id,revision,title,body FROM docs WHERE owner=?", s.keys[0])
	if e != nil {
		return e
	}
	defer rows.Close()
	mismatch := fmt.Errorf("FTS5 与 Markdown 不一致，请在相同范围运行 dk index --rebuild")
	for rows.Next() {
		var id, rev, title, body string
		if e = rows.Scan(&id, &rev, &title, &body); e != nil {
			return e
		}
		n, ok := byID[id]
		if !ok || n.Revision != rev {
			return mismatch
		}
		values := indexValues(n)
		if values[3] != title || values[4] != body {
			return mismatch
		}
		delete(byID, id)
	}
	if e = rows.Err(); e != nil {
		return e
	}
	if len(byID) > 0 {
		return mismatch
	}
	return nil
}

type Summary struct {
	Spaces   int `json:"spaces"`
	Notes    int `json:"published"`
	Drafts   int `json:"drafts"`
	Indexed  int `json:"indexed"`
	Chunks   int `json:"total_chunks"`
	Embedded int `json:"ready_chunks"`
	Pending  int `json:"pending_chunks"`
	Failed   int `json:"failed_chunks"`
}

func (s *Store) Summary(ctx context.Context, all bool) (Summary, error) {
	var r Summary
	keys := s.keys
	if all {
		items, e := s.Inventory(ctx, false, false)
		if e != nil {
			return r, e
		}
		catalog, e := s.catalog()
		if e != nil {
			return r, e
		}
		keys = nil
		for _, i := range items {
			k := i.Name
			if i.Kind == "space" {
				k, e = catalog.key(i.Name)
				if e != nil {
					return r, e
				}
			}
			keys = append(keys, k)
		}
	}
	for _, k := range keys {
		if strings.HasPrefix(k, "project-") {
			r.Spaces++
		}
		one := *s
		one.keys = []string{k}
		if all {
			one.targets = nil
		}
		p, e := one.progress(ctx)
		if e != nil {
			return r, e
		}
		var count int
		if e = s.db.QueryRowContext(ctx, "SELECT count(*) FROM docs WHERE owner=?", k).Scan(&count); e != nil {
			return r, e
		}
		r.Indexed += count
		r.Notes += p.Published
		r.Chunks += p.Total
		r.Embedded += p.Ready
		r.Pending += p.Pending
		r.Failed += p.Failed
		drafts, e := one.List(ctx, "", true)
		if e != nil {
			return r, e
		}
		r.Drafts += len(drafts)
	}
	return r, nil
}
