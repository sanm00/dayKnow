// Package store owns the local Markdown library and its derived SQLite index.
package store

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"github.com/sanm00/dayKnow/internal/config"
	"github.com/sanm00/dayKnow/internal/project"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	_ "github.com/ncruces/go-sqlite3/driver"
	_ "github.com/ncruces/go-sqlite3/embed"
	"gopkg.in/yaml.v3"
)

var (
	ErrInvalid  = errors.New("invalid input")
	ErrConflict = errors.New("revision conflict")
	ErrNotFound = errors.New("note not found")
	validID     = regexp.MustCompile("^[a-f0-9]{32}$")
)

type Options struct {
	Home, WorkDir string
	// Spaces selects named spaces or explicit Git paths. An empty selection reads default notes.
	Spaces                                     []string
	IncludeDefault, IncludePersonal, AllSpaces bool
}
type Store struct {
	Config  config.Config
	home    string
	keys    []string
	targets map[string]target
	db      *sql.DB
}
type Proposal struct {
	Tags        []string `yaml:"tags,omitempty" json:"tags,omitempty"`
	Task        string   `yaml:"task,omitempty" json:"task,omitempty"`
	Commit      string   `yaml:"commit,omitempty" json:"commit,omitempty"`
	Files       []string `yaml:"files,omitempty" json:"files,omitempty"`
	ReviewAfter string   `yaml:"review_after,omitempty" json:"review_after,omitempty"`
	Pinned      bool     `yaml:"pinned,omitempty" json:"pinned"`

	Title   string `yaml:"title" json:"title"`
	Type    string `yaml:"type" json:"type"`
	Scope   string `yaml:"-" json:"scope"`
	Content string `yaml:"-" json:"content,omitempty"`
}

// ReviewInfo describes the returned revision, not any other version of the
// same note. Derive it from verified storage state, never from user metadata.
type ReviewInfo struct {
	ReviewMode     string `yaml:"review_mode,omitempty" json:"review_mode,omitempty"`
	ReviewReason   string `yaml:"review_reason,omitempty" json:"review_reason,omitempty"`
	ReviewRequired bool   `yaml:"-" json:"review_required"`
	NextAction     string `yaml:"-" json:"next_action"`
}

func reviewInfo(status string) ReviewInfo {
	switch status {
	case "draft":
		return ReviewInfo{ReviewRequired: true, NextAction: "await_human_review"}
	case "rejected":
		return ReviewInfo{ReviewRequired: true, NextAction: "revise_and_resubmit"}
	default:
		return ReviewInfo{NextAction: "none"}
	}
}

func (n *Note) setStatus(status string) {
	if status == "draft" && n.Reason != "" {
		status = "rejected"
	}
	n.Status = status
	state := reviewInfo(status)
	n.ReviewRequired, n.NextAction = state.ReviewRequired, state.NextAction
	if status == "published" && n.ReviewReason != "auto" && n.ReviewReason != "low_risk" {
		n.ReviewReason = "human_approved"
	}
}

type Note struct {
	ReviewInfo `yaml:",inline"`
	Origin     string `yaml:"origin,omitempty" json:"origin,omitempty"`
	Space      string `yaml:"-" json:"space,omitempty"`
	owner      string

	Source     string `yaml:"source,omitempty" json:"source,omitempty"`
	SourceKey  string `yaml:"source_key,omitempty" json:"-"`
	SourceHash string `yaml:"source_hash,omitempty" json:"-"`
	Freshness  string `yaml:"-" json:"freshness,omitempty"`
	Base       string `yaml:"base_revision,omitempty" json:"base_revision,omitempty"`
	Reason     string `yaml:"rejection,omitempty" json:"rejection,omitempty"`
	Updated    string `yaml:"updated_at,omitempty" json:"updated_at,omitempty"`

	Proposal `yaml:",inline"`
	ID       string `yaml:"id" json:"id"`
	Revision string `yaml:"-" json:"revision"`
	Status   string `yaml:"-" json:"status"`
}

func hash(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }

func openLibrary(ctx context.Context, o Options, init bool) (*Store, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if o.Home == "" {
		h, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		o.Home = filepath.Join(h, ".dayknow")
	}
	home, err := filepath.Abs(o.Home)
	if err != nil {
		return nil, err
	}
	s := &Store{home: home}
	if err := s.selectSpaces(ctx, o); err != nil {
		return nil, err
	}
	cfg := filepath.Join(home, "config.yaml")
	if init {
		if err = os.MkdirAll(home, 0700); err != nil {
			return nil, err
		}
		defaults, _ := yaml.Marshal(config.Default())
		if err = writeNew(cfg, defaults); err != nil && !errors.Is(err, os.ErrExist) {
			return nil, err
		}
	}
	raw, err := os.ReadFile(cfg)
	if err != nil {
		return nil, fmt.Errorf("run dk init: %w", err)
	}
	cfgData, err := config.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	s.Config = cfgData
	return s, nil
}

// InspectLibrary validates the selection and reads configuration without
// creating files, registering spaces or opening the search index.
func InspectLibrary(ctx context.Context, opts Options) (string, config.Config, error) {
	s, err := openLibrary(ctx, opts, false)
	if err != nil {
		return "", config.Config{}, err
	}
	return s.Home(), s.Config, nil
}

// Open loads the library and its derived search index.
func Open(ctx context.Context, o Options, init bool) (*Store, error) {
	s, err := openLibrary(ctx, o, init)
	if err != nil {
		return nil, err
	}
	path := filepath.Join(s.home, "index.sqlite")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = f.Close(); err != nil {
		return nil, err
	}
	s.db, err = sql.Open("sqlite3", path)
	if err != nil {
		return nil, err
	}
	s.db.SetMaxOpenConns(1)
	if _, err = s.db.ExecContext(ctx, schema); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}
func (s *Store) Close() error { return s.db.Close() }

// Link a complete temporary file without replacing another writer's version.
func writeNew(path string, b []byte) error { return write(path, b, false) }
func write(path string, b []byte, replace bool) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".pending-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(b); err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	if replace {
		return os.Rename(f.Name(), path)
	}
	return os.Link(f.Name(), path)
}
func scopeName(key string) string {
	if strings.HasPrefix(key, "project-") {
		return "project"
	}
	return key
}
func (s *Store) path(dir, key, id string) string { return filepath.Join(s.home, dir, key, id+".md") }

func (s *Store) Propose(ctx context.Context, p Proposal) (Note, error) {
	return s.propose(ctx, p, false, "cli")
}

func (s *Store) ProposeAgent(ctx context.Context, p Proposal) (Note, error) {
	return s.propose(ctx, p, false, "agent")
}

// ProposeTask serializes duplicate checks and draft creation across processes.
func (s *Store) ProposeTask(ctx context.Context, p Proposal) (Note, error) {
	if strings.TrimSpace(p.Task) == "" || p.Scope != "" && p.Scope != "project" {
		return Note{}, ErrInvalid
	}
	return s.propose(ctx, p, true, "agent")
}
func (s *Store) propose(ctx context.Context, p Proposal, once bool, origin string) (Note, error) {
	if err := ctx.Err(); err != nil {
		return Note{}, err
	}
	if err := s.singleTarget(); err != nil {
		return Note{}, err
	}
	if p.Scope == "" {
		p.Scope = "project"
	}
	keys, err := s.scopes(p.Scope)
	if err != nil {
		return Note{}, err
	}
	if strings.TrimSpace(p.Content) == "" || !utf8.ValidString(p.Content) {
		return Note{}, ErrInvalid
	}
	if p.Title == "" {
		line, _, _ := strings.Cut(strings.TrimSpace(p.Content), "\n")
		p.Title = strings.TrimSpace(strings.TrimLeft(line, "#"))
	}
	if p.Title == "" {
		return Note{}, ErrInvalid
	}
	if p.Type == "" {
		p.Type = "note"
	}
	var id [16]byte
	if _, err = rand.Read(id[:]); err != nil {
		return Note{}, err
	}
	n := Note{Proposal: p, ID: fmt.Sprintf("%x", id), Origin: origin}
	err = s.mutate(ctx, func() error {
		policy, e := s.reviewPolicy()
		if e != nil {
			return e
		}
		var conflict bool
		if once || policy.Mode != "manual" {
			prior, clash, err := s.reviewMatches(ctx, keys[0], n, once)
			if err != nil {
				return err
			}
			if prior != nil {
				// Return only submitted fields and the original receipt.
				n.ID, n.Revision, n.Status, n.Space = prior.ID, prior.Revision, prior.Status, prior.Space
				n.ReviewInfo, n.Origin = prior.ReviewInfo, prior.Origin
				return nil
			}
			conflict = clash
		}
		n, e = s.submitLocked(ctx, keys[0], n, false, policy, nil, conflict)
		return e
	})
	return n, err
}

// Check exact retries and title collisions inside the destination only.
// Check Git freshness only on a matching retry, never on unrelated notes.
func (s *Store) reviewMatches(ctx context.Context, key string, n Note, once bool) (*Note, bool, error) {
	p := n.Proposal
	title := titleKey(p.Title)
	conflict := false
	for _, dir := range []string{"notes", "drafts"} {
		var match *Note
		err := s.visitNotes(ctx, key, dir, func(existing Note) bool {
			if existing.ID == n.ID {
				return true
			}
			if existing.Content != p.Content {
				if titleKey(existing.Title) == title {
					conflict = true
				}
				return true
			}
			// Only new submissions may reuse an existing receipt.
			if n.Revision == "" && existing.Task == p.Task && (once || sameProposal(existing.Proposal, p)) {
				match = &existing
				return false
			}
			return true
		})
		if err != nil {
			return nil, false, err
		}
		if match != nil {
			if dir == "notes" {
				s.fresh(ctx, match)
			}
			if match.Status == "rejected" || dir == "notes" && match.Freshness != "current" {
				return nil, false, ErrConflict
			}
			return match, false, nil
		}
	}
	return nil, conflict, nil
}

func (s *Store) load(key, id string, draft bool) (Note, error) {
	if !validID.MatchString(id) {
		return Note{}, ErrNotFound
	}
	dir := "notes"
	if draft {
		dir = "drafts"
	}
	return s.read(dir, key, id)
}
func (s *Store) read(dir, key, id string) (Note, error) {
	if !validID.MatchString(id) {
		return Note{}, ErrNotFound
	}
	draft := dir == "drafts"
	path := s.path(dir, key, id)
	info, err := os.Lstat(path)
	if err != nil {
		return Note{}, err
	}
	if !info.Mode().IsRegular() {
		return Note{}, ErrConflict
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return Note{}, err
	}
	rev := hash(b)
	if !draft {
		receipt, e := os.ReadFile(s.path("approvals", key, id))
		if e != nil {
			return Note{}, e
		}
		if string(receipt) != rev {
			return Note{}, ErrConflict
		}
	}
	return s.decodeNote(dir, key, id, b, rev)
}

func (s *Store) decodeNote(dir, key, id string, b []byte, rev string) (Note, error) {
	header, body, ok := bytes.Cut(b, []byte("\n---\n"))
	var n Note
	if !ok || !bytes.HasPrefix(header, []byte("---\n")) || yaml.Unmarshal(header[4:], &n) != nil || n.ID != id {
		return Note{}, ErrConflict
	}
	n.Content = string(body)
	n.Scope = scopeName(key)
	n.owner, n.Space = key, s.targets[key].name
	n.Revision = rev
	switch {
	case dir == "drafts":
		n.setStatus("draft")
	case dir == "trash":
		n.setStatus("trash")
	default:
		n.setStatus("published")
	}
	return n, nil
}

func (s *Store) List(ctx context.Context, scope string, draft bool) ([]Note, error) {
	dir := "notes"
	if draft {
		dir = "drafts"
	}
	return s.list(ctx, scope, dir)
}
func (s *Store) list(ctx context.Context, scope, dir string) ([]Note, error) {
	keys, err := s.scopes(scope)
	if err != nil {
		return nil, err
	}
	out := []Note{}
	for _, k := range keys {
		err := s.visitNotes(ctx, k, dir, func(n Note) bool {
			s.fresh(ctx, &n)
			out = append(out, n)
			return true
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// visitNotes avoids retaining a whole library of bodies during a policy check.
func (s *Store) visitNotes(ctx context.Context, k, dir string, visit func(Note) bool) error {
	entries, e := os.ReadDir(filepath.Join(s.home, dir, k))
	if errors.Is(e, os.ErrNotExist) {
		return nil
	}
	if e != nil {
		return e
	}
	for _, entry := range entries {
		if e = ctx.Err(); e != nil {
			return e
		}
		id, ok := strings.CutSuffix(entry.Name(), ".md")
		if !ok || !validID.MatchString(id) {
			continue
		}
		n, e := s.read(dir, k, id)
		if errors.Is(e, os.ErrNotExist) || errors.Is(e, ErrConflict) {
			continue
		}
		if e != nil {
			return e
		}
		if !visit(n) {
			break
		}
	}

	return nil

}

func (s *Store) Get(ctx context.Context, id, scope string) (Note, error) {
	keys, err := s.scopes(scope)
	if err != nil {
		return Note{}, err
	}
	for _, k := range keys {
		if err = ctx.Err(); err != nil {
			return Note{}, err
		}
		n, e := s.load(k, id, false)
		if errors.Is(e, os.ErrNotExist) {
			continue
		}
		if e == nil {
			s.fresh(ctx, &n)
		}
		return n, e
	}
	return Note{}, ErrNotFound
}

func (s *Store) fresh(ctx context.Context, n *Note) {
	commit := n.Commit
	if n.Scope != "project" {
		commit = ""
	}
	n.Freshness = project.Freshness(ctx, s.targets[n.owner].dir, n.ReviewAfter, commit, n.Files)
}
