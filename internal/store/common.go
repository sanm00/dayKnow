package store

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// RetireCommon only removes an empty legacy common registration. Never
// reinterpret an existing named space as a selector for the global store.
func (s *Store) RetireCommon(ctx context.Context, preview bool) error {
	return s.mutate(ctx, func() error {
		c, err := s.catalog()
		if err != nil {
			return err
		}
		key, err := c.key("common")
		if err != nil {
			return err
		}
		if c[key].Name == "" {
			return ErrNotFound
		}
		bindings, err := s.bindings()
		if err != nil {
			return err
		}
		for _, k := range bindings {
			if k == key {
				return fmt.Errorf("%w: common is bound to a project", ErrConflict)
			}
		}
		blocked := fmt.Errorf("%w: common contains data or grants, review manually", ErrConflict)
		for _, dir := range []string{"decisions", "notes", "drafts", archiveDir, "rechecks", "history", "approvals", "grants", "deleting", "imports", "sync"} {
			info, e := os.Lstat(filepath.Join(s.home, dir))
			if !errors.Is(e, os.ErrNotExist) && (e != nil || !info.IsDir()) {
				return blocked
			}
		}
		var empty []string
		for _, dir := range []string{"notes", "drafts", archiveDir, "rechecks", "history", "approvals", "grants", "deleting", "imports"} {
			path := filepath.Join(s.home, dir, key)
			info, e := os.Lstat(path)
			if errors.Is(e, os.ErrNotExist) {
				continue
			}
			if e != nil {
				return e
			}
			if !info.IsDir() {
				return blocked
			}
			entries, e := os.ReadDir(path)
			if e != nil {
				return e
			}
			if len(entries) != 0 {
				return blocked
			}
			empty = append(empty, path)
		}
		if _, e := os.Lstat(filepath.Join(s.home, "sync", key+".json")); !errors.Is(e, os.ErrNotExist) {
			return blocked
		}
		if info, e := os.Lstat(s.decisionPath(key)); !errors.Is(e, os.ErrNotExist) {
			if e != nil || !info.Mode().IsRegular() {
				return blocked
			}
			d, e := s.decisions(key)
			if e != nil || len(d) > 0 {
				return blocked
			}
			empty = append(empty, s.decisionPath(key))
		}
		for _, table := range []string{"docs", "agent_docs", "vectors", "failed_chunks", "sensitivity"} {
			var exists bool
			if err = s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM "+table+" WHERE owner=?)", key).Scan(&exists); err != nil {
				return err
			}
			if exists {
				return blocked
			}
		}
		if preview {
			return nil
		}
		for _, path := range empty {
			if err = os.Remove(path); err != nil {
				return err
			}
		}
		if _, err = s.db.ExecContext(ctx, "DELETE FROM agent_index WHERE owner=?", key); err != nil {
			return err
		}
		delete(c, key)
		return s.saveCatalog(c)
	})
}
