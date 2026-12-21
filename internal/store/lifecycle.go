package store

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/sys/unix"
	"gopkg.in/yaml.v3"
)

// Serialize revision checks and renames across independent CLI and SDK processes.
func (s *Store) mutate(ctx context.Context, fn func() error) error {
	if e := s.singleTarget(); e != nil {
		return e
	}
	f, e := os.OpenFile(filepath.Join(s.home, ".lock"), os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return e
	}
	defer f.Close()
	for {
		if e = ctx.Err(); e != nil {
			return e
		}
		e = unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB)
		if e == nil {
			if e = s.checkSpaces(true); e != nil {
				return e
			}
			return fn()
		}
		if !errors.Is(e, unix.EWOULDBLOCK) {
			return e
		}
		time.Sleep(10 * time.Millisecond)
	}
}
func (s *Store) saveDraft(key string, n Note, replace bool) (Note, error) {
	if strings.TrimSpace(n.Content) == "" || !utf8.ValidString(n.Content) || strings.TrimSpace(n.Title) == "" {
		return Note{}, ErrInvalid
	}
	if n.ReviewAfter != "" {
		if _, e := time.Parse(time.DateOnly, n.ReviewAfter); e != nil {
			return Note{}, fmt.Errorf("%w: review_after must be YYYY-MM-DD", ErrInvalid)
		}
	}
	n.owner, n.Space = key, s.targets[key].name
	n.Updated = time.Now().UTC().Format(time.RFC3339Nano)
	n.Status = "draft"
	if n.Reason != "" {
		n.Status = "rejected"
	}
	meta, e := yaml.Marshal(n)
	if e != nil {
		return Note{}, e
	}
	b := []byte("---\n" + string(meta) + "---\n" + n.Content)
	n.Revision = hash(b)
	e = write(s.path("drafts", key, n.ID), b, replace)
	if errors.Is(e, os.ErrExist) {
		e = fmt.Errorf("%w: existing draft", ErrConflict)
	}
	return n, e
}

func (s *Store) Trash(ctx context.Context, scope string) ([]Note, error) {
	return s.list(ctx, scope, "trash")
}
func (s *Store) Draft(ctx context.Context, id, scope string) (Note, error) {
	return s.find(ctx, id, scope, "drafts")
}
func (s *Store) find(ctx context.Context, id, scope, dir string) (Note, error) {
	keys, e := s.scopes(scope)
	if e != nil {
		return Note{}, e
	}
	for _, key := range keys {
		if e = ctx.Err(); e != nil {
			return Note{}, e
		}
		n, e := s.read(dir, key, id)
		if !errors.Is(e, os.ErrNotExist) {
			return n, e
		}
	}
	return Note{}, ErrNotFound
}

// Revise creates a pending update, or resubmits a draft using its exact revision.
func (s *Store) Revise(ctx context.Context, id, rev string, p Proposal, draft bool) (out Note, err error) {
	err = s.mutate(ctx, func() error {
		dir := "notes"
		if draft {
			dir = "drafts"
		}
		n, e := s.find(ctx, id, p.Scope, dir)
		if e != nil {
			return e
		}
		if rev != n.Revision {
			return ErrConflict
		}
		if !draft {
			n.Base = n.Revision
		}
		n.Reason = ""
		p.Scope = n.Scope
		if p.Title == "" {
			p.Title = n.Title
		}
		if p.Type == "" {
			p.Type = n.Type
		}
		n.Proposal = p
		keys, _ := s.scopes(n.Scope)
		out, e = s.saveDraft(keys[0], n, draft)
		return e
	})
	return
}

func (s *Store) Reject(ctx context.Context, n Note, reason string) error {
	if strings.TrimSpace(reason) == "" {
		return ErrInvalid
	}
	return s.mutate(ctx, func() error {
		current, e := s.Draft(ctx, n.ID, n.Scope)
		if e != nil {
			return e
		}
		if current.Revision != n.Revision {
			return ErrConflict
		}
		current.Reason = reason
		keys, _ := s.scopes(current.Scope)
		_, e = s.saveDraft(keys[0], current, true)
		return e
	})
}

func (s *Store) Approve(ctx context.Context, n Note) error {
	var queued Note
	err := s.mutate(ctx, func() error {
		d, e := s.Draft(ctx, n.ID, n.Scope)
		if e != nil {
			return e
		}
		if d.Revision != n.Revision || d.Reason != "" {
			return ErrConflict
		}
		keys, _ := s.scopes(d.Scope)
		k := keys[0]
		src := s.path("drafts", k, d.ID)
		b, e := os.ReadFile(src)
		if e != nil {
			return e
		}
		if hash(b) != d.Revision {
			return ErrConflict
		}
		dst := s.path("notes", k, d.ID)
		receipt := s.path("approvals", k, d.ID)
		if _, e = os.Lstat(s.path("trash", k, d.ID)); !errors.Is(e, os.ErrNotExist) {
			return ErrConflict
		}
		// An interrupted publication can resume only with identical reviewed bytes.
		old, e := os.ReadFile(dst)
		existing := e == nil
		if errors.Is(e, os.ErrNotExist) {
			if d.Base != "" {
				return ErrConflict
			}
			if e = writeNew(dst, b); e != nil {
				return e
			}
		} else if e != nil {
			return e
		} else if hash(old) != d.Revision {
			published, e := s.load(k, d.ID, false)
			if e != nil || published.Revision != d.Base {
				return ErrConflict
			}
			if e = write(dst, b, true); e != nil {
				return e
			}
		}
		if e = write(receipt, []byte(d.Revision), true); e != nil {
			return e
		}
		if e = os.Remove(src); e != nil {
			return e
		}
		if s.Queued(d) {
			queued = d
		}
		return s.indexChange(ctx, d, existing, false)
	})
	// Network calls run only after publication and outside the writer lock.
	if err != nil || queued.ID == "" {
		return err
	}
	current, e := s.Get(ctx, queued.ID, queued.Scope)
	if e != nil || current.Revision != queued.Revision || !s.Queued(queued) {
		return nil
	}
	if _, e = s.embedNote(ctx, current); e != nil {
		return fmt.Errorf("%w (%s)，请在同一空间重试 dk index --embed: %w", ErrPublishedEmbedding, queued.ID, e)
	}
	return nil
}

// Move preserves the receipt. A pending update must be resolved before removal.
func (s *Store) Move(ctx context.Context, id, scope, rev string, restore bool) error {
	return s.mutate(ctx, func() error {
		from, to := "notes", "trash"
		if restore {
			from, to = to, from
		}
		n, e := s.find(ctx, id, scope, from)
		if e != nil {
			return e
		}
		if n.Revision != rev {
			return ErrConflict
		}
		keys, _ := s.scopes(n.Scope)
		k := keys[0]
		if _, e = os.Lstat(s.path("drafts", k, id)); !errors.Is(e, os.ErrNotExist) {
			return fmt.Errorf("%w: resolve pending draft first", ErrConflict)
		}
		dst := s.path(to, k, id)
		if _, e = os.Lstat(dst); !errors.Is(e, os.ErrNotExist) {
			return ErrConflict
		}
		if e = os.MkdirAll(filepath.Dir(dst), 0700); e != nil {
			return e
		}
		if !restore {
			for _, purpose := range []string{"embed", "rerank"} {
				if purpose == "embed" && n.Scope == "project" {
					if e = write(s.grant(n, purpose), []byte("deny"), true); e != nil {
						return e
					}
					continue
				}
				if e = os.Remove(s.grant(n, purpose)); e != nil && !errors.Is(e, os.ErrNotExist) {
					return e
				}
			}
			if _, e = s.db.ExecContext(ctx, "DELETE FROM vectors WHERE owner=? AND id=?", k, id); e != nil {
				return e
			}
		}
		if e = os.Rename(s.path(from, k, id), dst); e != nil {
			return e
		}
		return s.indexChange(ctx, n, true, !restore)
	})
}
