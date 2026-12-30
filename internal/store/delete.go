package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Keep the legacy on-disk directory so older installations and backups
// cannot accidentally reimport an archived source. There is one archive.
const archiveDir = "trash"

var ErrArchiveRequired = errors.New("archive_required: archive the document before deleting it")

type DeletePreview struct {
	ID         string `json:"id"`
	Revision   string `json:"revision"`
	Space      string `json:"space"`
	Title      string `json:"title"`
	History    int    `json:"history"`
	References int    `json:"references"`
	Imported   bool   `json:"imported"`
	Resuming   bool   `json:"resuming"`
}

func (s *Store) PreviewDelete(ctx context.Context, id string) (DeletePreview, error) {
	var p DeletePreview
	if len(s.keys) != 1 || !validID.MatchString(id) {
		return p, ErrInvalid
	}
	if err := s.checkSpaces(false); err != nil {
		return p, err
	}
	key := s.keys[0]
	// Never follow redirected library subdirectories during destructive cleanup.
	for _, dir := range []string{"rechecks", "history", "notes", "drafts", archiveDir, "imports", "approvals", "grants", "deleting", "sync", "decisions"} {
		path := filepath.Join(s.home, dir)
		if dir != "sync" && dir != "decisions" {
			path = filepath.Join(path, key)
		}
		for path != filepath.Clean(s.home) {
			info, err := os.Lstat(path)
			if err == nil && !info.IsDir() {
				return p, ErrConflict
			}
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				return p, err
			}
			path = filepath.Dir(path)
		}
	}
	for _, dir := range []string{"notes", "drafts"} {
		if _, err := os.Lstat(s.path(dir, key, id)); err == nil {
			return p, ErrArchiveRequired
		} else if !errors.Is(err, os.ErrNotExist) {
			return p, err
		}
	}
	n, err := s.read(archiveDir, key, id)
	if err != nil {
		return p, err
	}
	p = DeletePreview{ID: id, Revision: n.Revision, Space: n.Location(), Title: n.Title, Imported: n.SourceKey != ""}
	_, err = os.Lstat(s.path("deleting", key, id))
	p.Resuming = err == nil
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return p, err
	}
	history, err := s.historyPaths(key, id)
	if err != nil {
		return p, err
	}
	p.History = len(history)
	for _, dir := range []string{"notes", "drafts", archiveDir} {
		if err = s.visitNotes(ctx, key, dir, func(other Note) bool {
			if other.ID != id && strings.Contains(other.Content, "[["+id+"]]") {
				p.References++
			}
			return true
		}); err != nil {
			return p, err
		}
	}
	d, err := s.decisions(key)
	if err != nil {
		return p, err
	}
	for _, v := range d {
		if v.ReplacedBy == id {
			p.References++
		}
	}
	return p, nil
}

func (s *Store) historyPaths(key, id string) ([]string, error) {
	dir := filepath.Join(s.home, "history", key, id)
	info, err := os.Lstat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, ErrConflict
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, e := range entries {
		rev, ok := strings.CutSuffix(e.Name(), ".md")
		if !ok || !validRevision(rev) || !e.Type().IsRegular() {
			return nil, ErrConflict
		}
		paths = append(paths, filepath.Join(dir, e.Name()))
	}
	return paths, nil
}

func removeFile(path string) error {
	err := os.Remove(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// DeleteArchived is available only inside the CLI after terminal confirmation.
// Move the approval receipt first. A partial cleanup cannot be unarchived,
// and the original verified body remains available for a confirmed retry.
func (s *Store) DeleteArchived(ctx context.Context, preview DeletePreview) error {
	return s.mutate(ctx, func() error {
		current, err := s.PreviewDelete(ctx, preview.ID)
		if err != nil {
			return err
		}
		if current != preview {
			return ErrConflict
		}
		key, id := s.keys[0], current.ID
		paths, err := s.historyPaths(key, id)
		if err != nil {
			return err
		}
		pending := s.path("deleting", key, id)
		if !current.Resuming {
			if err = os.MkdirAll(filepath.Dir(pending), 0700); err != nil {
				return err
			}
			if err = os.Rename(s.path("approvals", key, id), pending); err != nil {
				return err
			}
		}
		if err = s.forget(ctx, key, id); err != nil {
			return err
		}
		for _, path := range paths {
			if err = removeFile(path); err != nil {
				return err
			}
		}
		if err = removeFile(filepath.Join(s.home, "history", key, id)); err != nil {
			return err
		}
		for _, purpose := range []string{"embed", "rerank", "pending"} {
			if err = removeFile(s.grant(Note{owner: key, ID: id}, purpose)); err != nil {
				return err
			}
		}
		if err = removeFile(s.reviewPath(key, id)); err != nil {
			return err
		}
		if err = removeFile(s.path("imports", key, id)); err != nil {
			return err
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		if err = os.Remove(s.path(archiveDir, key, id)); err != nil {
			return err
		}
		return removeFile(pending)
	})
}

func (s *Store) forget(ctx context.Context, key, id string) error {
	d, err := s.decisions(key)
	if err != nil {
		return err
	}
	delete(d, id)
	for old, v := range d {
		if v.ReplacedBy == id {
			// Deleting a successor must never reactivate its predecessor.
			v.ReplacedBy = ""
			d[old] = v
		}
	}
	if err = saveJSON(s.decisionPath(key), d); err != nil {
		return err
	}
	path := filepath.Join(s.home, "sync", key+".json")
	b, err := os.ReadFile(path)
	if err == nil {
		var plan syncPlan
		if json.Unmarshal(b, &plan) != nil {
			return fmt.Errorf("%w: unreadable sync plan", ErrConflict)
		}
		for file, tracked := range plan.Files {
			if tracked == id {
				delete(plan.Files, file)
			}
		}
		delete(plan.Observed, id)
		if err = saveJSON(path, plan); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, table := range []string{"docs", "agent_docs", "vectors", "failed_chunks", "sensitivity"} {
		if _, err = tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE owner=? AND id=?", key, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}
