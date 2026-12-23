package store

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Preserve only a verified, previously published revision, before replacement.
// The content hash doubles as an idempotent filename for a publication retry.
func (s *Store) archiveRevision(owner, id, revision string, data []byte) error {
	if hash(data) != revision {
		return ErrConflict
	}
	path := s.path("history", filepath.Join(owner, id), revision)
	err := writeNew(path, data)
	if errors.Is(err, os.ErrExist) {
		prev, e := os.ReadFile(path)
		if e != nil || hash(prev) != revision {
			return ErrConflict
		}
		return nil
	}
	return err
}

func validRevision(rev string) bool {
	return len(rev) == 64 && strings.Trim(rev, "0123456789abcdef") == ""
}

func (s *Store) historyNote(current Note, revision string) (Note, error) {
	if !validRevision(revision) {
		return Note{}, ErrInvalid
	}
	path := s.path("history", filepath.Join(current.owner, current.ID), revision)
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return Note{}, ErrNotFound
	}
	if err != nil {
		return Note{}, err
	}
	if !info.Mode().IsRegular() {
		return Note{}, ErrConflict
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Note{}, err
	}
	if hash(data) != revision {
		return Note{}, ErrConflict
	}
	n, err := s.decodeNote("notes", current.owner, current.ID, data, revision)
	if err != nil {
		return Note{}, err
	}
	n.setStatus("historical")
	return n, nil
}

// History is CLI-only. Historical text never participates in search.
func (s *Store) History(ctx context.Context, id, scope string) ([]Note, error) {
	current, err := s.Get(ctx, id, scope)
	if err != nil {
		return nil, err
	}
	out := []Note{}
	files, err := os.ReadDir(filepath.Join(s.home, "history", current.owner, id))
	if errors.Is(err, os.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		rev, ok := strings.CutSuffix(f.Name(), ".md")
		if !ok {
			continue
		}
		n, err := s.historyNote(current, rev)
		if err != nil {
			return nil, err
		}
		n.Content = ""
		out = append(out, n)
	}
	slices.SortFunc(out, func(a, b Note) int { return strings.Compare(b.Updated, a.Updated) })
	return out, nil
}

// Rollback re-submits the historical proposal through the same review rules.
// Revise rechecks the caller's expected current revision under the writer lock.
func (s *Store) Rollback(ctx context.Context, id, scope, expected, revision string) (Note, error) {
	if !validRevision(expected) {
		return Note{}, ErrInvalid
	}
	current, err := s.Get(ctx, id, scope)
	if err != nil {
		return Note{}, err
	}
	if current.Revision != expected {
		return Note{}, ErrConflict
	}
	old, err := s.historyNote(current, revision)
	if err != nil {
		return Note{}, err
	}
	return s.Revise(ctx, id, expected, old.Proposal, false)
}
