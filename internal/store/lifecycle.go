package store

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/sanm00/dayKnow/internal/credentials"
	"github.com/sanm00/dayKnow/internal/project"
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
func (s *Store) saveDraft(ctx context.Context, key string, n Note, replace bool) (Note, error) {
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
	n.setStatus("draft")
	s.fresh(ctx, &n)
	meta, e := yaml.Marshal(n)
	if e != nil {
		return Note{}, e
	}
	b := []byte("---\n" + string(meta) + "---\n" + n.Content)
	n.Revision = hash(b)
	s.scan(&n)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Note{}, err
	}
	defer tx.Rollback()
	if err := recordScan(ctx, tx, n, *n.Sensitivity); err != nil {
		return Note{}, err
	}
	e = write(s.path("drafts", key, n.ID), b, replace)
	if errors.Is(e, os.ErrExist) {
		e = fmt.Errorf("%w: existing draft", ErrConflict)
	}
	if e != nil {
		return Note{}, e
	}
	return n, tx.Commit()
}

func (s *Store) ArchivedNotes(ctx context.Context, scope string) ([]Note, error) {
	return s.list(ctx, scope, archiveDir)
}
func (s *Store) Draft(ctx context.Context, id, scope string) (Note, error) {
	n, err := s.find(ctx, id, scope, "drafts")
	if err == nil {
		s.fresh(ctx, &n)
		s.scan(&n)
	}
	return n, err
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

// Revise applies the publication policy to an edit based on an exact revision.
func (s *Store) Revise(ctx context.Context, id, rev string, p Proposal, draft bool) (Note, error) {
	return s.revise(ctx, id, rev, p, draft, "cli", nil)
}

func (s *Store) ReviseAgent(ctx context.Context, id, rev string, p Proposal) (Note, error) {
	return s.revise(ctx, id, rev, p, false, "agent", nil)
}

// Recheck is evidence supplied by an agent for a new revision. Omitted
// commit and files preserve the existing baseline. It grants no approval.
type Recheck struct {
	Reason, ReviewAfter, Commit string
	Files                       []string
}

func (s *Store) RecheckAgent(ctx context.Context, id, rev, content string, r Recheck) (Note, error) {
	return s.revise(ctx, id, rev, Proposal{Content: content}, false, "agent", &r)
}

func applyRecheck(n Note, content string, r Recheck) (Proposal, error) {
	p := n.Proposal
	date, err := time.Parse(time.DateOnly, r.ReviewAfter)
	if n.Owner != OwnerAgent || n.Scope == "personal" || strings.TrimSpace(r.Reason) == "" || err != nil || !date.After(time.Now().UTC()) {
		return Proposal{}, fmt.Errorf("%w: recheck requires agent ownership, evidence and a future review date", ErrInvalid)
	}
	if r.Commit != "" {
		if n.Scope != "project" || !project.ValidCommit(r.Commit) {
			return Proposal{}, ErrInvalid
		}
		p.Commit = r.Commit
	}
	if r.Files != nil {
		if len(r.Files) == 0 {
			return Proposal{}, ErrInvalid
		}
		for _, file := range r.Files {
			if !project.ValidFile(file) {
				return Proposal{}, ErrInvalid
			}
		}
		p.Files = r.Files
	}
	p.Content, p.ReviewAfter = content, r.ReviewAfter
	return p, nil
}

func (s *Store) revise(ctx context.Context, id, rev string, p Proposal, draft bool, origin string, recheck *Recheck) (out Note, err error) {
	if credentials.IsCredential(p.Content) {
		return Note{}, ErrInvalid
	}
	err = s.publishing(ctx, func(s *Store) error {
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
		if origin == "agent" && AgentNote(n).Redacted {
			return ErrRedacted
		}
		previous := n
		n.RecheckReason, n.RecheckResult = "", ""
		if recheck != nil {
			s.fresh(ctx, &previous)
			if previous.reviewAction() == "sync_source" || (previous.Freshness != "current" && !previous.referenceEligible()) {
				return ErrConflict
			}
			p, e = applyRecheck(previous, p.Content, *recheck)
			if e != nil {
				return e
			}
			n.RecheckReason = recheck.Reason
			n.RecheckResult = "confirmed"
			if bodyKey(previous.Content) != bodyKey(p.Content) {
				n.RecheckResult = "corrected"
			}
		}
		if !draft {
			n.Base = n.Revision
		}
		n.Reason = ""
		if p.Owner != "" && p.Owner != n.Owner {
			return fmt.Errorf("%w: owner is immutable", ErrInvalid)
		}
		p.Owner = n.Owner
		p.Scope = n.Scope
		if p.Title == "" {
			p.Title = n.Title
		}
		if p.Type == "" {
			p.Type = n.Type
		}
		p.ValueAssessment = nil
		n.Proposal = p
		n.Origin = origin
		if bodyKey(previous.Content) != bodyKey(n.Content) || !slices.Equal(previous.Files, n.Files) || previous.Title != n.Title {
			n.ConfirmedCommits = nil
		} else if !sameCommit(previous.version(), n.version()) {
			if n.RecheckResult == "confirmed" && previous.version() != "" && previous.Validity == "current" && previous.EvidenceState != "unavailable" {
				n.ConfirmedCommits = append([]string{previous.Commit}, previous.ConfirmedCommits...)
				n.ConfirmedCommits = slices.DeleteFunc(n.ConfirmedCommits, func(c string) bool { return sameCommit(strings.ToLower(c), n.version()) })
			} else {
				n.ConfirmedCommits = nil
			}
		}
		policy, e := s.reviewPolicy()
		if e != nil {
			return e
		}
		// A correction made against a different Git baseline is a new
		// publication. Leave the source revision and its approvals intact.
		if recheck != nil && previous.version() != "" && n.RecheckResult == "corrected" {
			if !sameCommit(previous.version(), n.version()) {
				n.ID, n.Base, n.Revision = newNoteID(), "", ""
				n.VersionOf, n.VersionOfRevision = previous.ID, previous.Revision
				matches, err := s.reviewMatches(ctx, n.owner, n, false, true)
				if err != nil {
					return err
				}
				if d := matches.duplicate; d != nil {
					if d.VersionOf != previous.ID || d.VersionOfRevision != previous.Revision || d.RecheckResult != "corrected" || AgentNote(*d).Redacted {
						return ErrConflict
					}
					out = *d
					out.Action = "duplicate"
					return nil
				}
				out, e = s.submitLocked(ctx, n.owner, n, false, policy, &previous, matches.conflict)
				return e
			}
			if previous.Applicability == "changed" {
				return fmt.Errorf("%w: supply the verified commit for a cross-version correction", ErrConflict)
			}
		}
		conflict := false
		if policy.Mode == "smart" && !draft && recheck == nil && equivalent(previous.Proposal, p) {
			out = previous
			out.Action = "duplicate"
			return nil
		}
		if policy.Mode == "smart" && policy.DetectConflict {
			matches, err := s.reviewMatches(ctx, n.owner, n, false, true)
			conflict, e = matches.conflict, err
			if e != nil {
				return e
			}
		}
		out, e = s.submitLocked(ctx, n.owner, n, draft, policy, &previous, conflict)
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
		_, e = s.saveDraft(ctx, keys[0], current, true)
		return e
	})
}

func (s *Store) Approve(ctx context.Context, n Note) error {
	var queued Note
	err := s.publishing(ctx, func(s *Store) error {
		policy, e := s.reviewPolicy()
		if e != nil {
			return e
		}
		if e = s.publishLocked(ctx, n, policy.KeepHistory); e != nil {
			return e
		}
		if s.Queued(n) {
			s.publication = nil
			queued = n
		}
		return nil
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
		from, to := "notes", archiveDir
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
		if _, e = os.Lstat(s.path("deleting", k, id)); !errors.Is(e, os.ErrNotExist) {
			return ErrConflict
		}
		if !restore {
			for _, purpose := range []string{"embed", "rerank"} {
				if n.Scope == "project" {
					if e = write(s.grant(n, purpose), []byte("deny"), true); e != nil {
						return e
					}
					continue
				}
				if e = os.Remove(s.grant(n, purpose)); e != nil && !errors.Is(e, os.ErrNotExist) {
					return e
				}
			}
			if e = s.purgeVectors(ctx, k, id); e != nil {
				return e
			}
		}
		if e = os.Rename(s.path(from, k, id), dst); e != nil {
			return e
		}
		return s.indexChange(ctx, n, true, !restore)
	})
}

// publishLocked verifies the exact revision before replacing a published file.
// Both human review and policy decisions hold the writer lock through indexing.
func (s *Store) publishLocked(ctx context.Context, n Note, keepHistory bool) error {
	d, e := s.Draft(ctx, n.ID, n.Scope)
	if e != nil {
		return e
	}
	if d.Revision != n.Revision || d.Reason != "" {
		return ErrConflict
	}
	k := d.owner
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
	if _, e = os.Lstat(s.path(archiveDir, k, d.ID)); !errors.Is(e, os.ErrNotExist) {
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
		if keepHistory {
			if e = s.archiveRevision(k, d.ID, published.Revision, old); e != nil {
				return e
			}
		}
		if e = write(dst, b, true); e != nil {
			return e
		}
	}
	if e = write(receipt, []byte(d.Revision), true); e != nil {
		return e
	}
	// Keep the reviewed draft available for an idempotent retry on index failure.
	if e = s.indexChange(ctx, d, existing, false); e != nil {
		return fmt.Errorf("published but index update failed, retry review: %w", e)
	}
	if e = os.Remove(src); e != nil {
		return e
	}
	if p := s.publication; p != nil {
		p.refs = append(p.refs, indexRef{d.ID, d.Revision})
	}

	return nil
}
