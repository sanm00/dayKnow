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
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	_ "github.com/ncruces/go-sqlite3/driver"
	_ "github.com/ncruces/go-sqlite3/embed"
	"github.com/sanm00/dayKnow/internal/config"
	"github.com/sanm00/dayKnow/internal/credentials"
	"github.com/sanm00/dayKnow/internal/privacy"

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
	Spaces []string
	// RequireRegistered prevents a fixed agent connection from claiming a missing name.
	RequireRegistered                          bool
	IncludeDefault, IncludePersonal, AllSpaces bool
}
type Store struct {
	spaceRevision, bindingKey string
	scans                     *privacy.Cache
	facts                     *claimCache
	agentRead                 bool
	catalogOnly               bool // never register a missing space from an agent request
	merged                    bool // the hub's all-space view remains read-only even in an empty library
	background                *indexQueue
	publication               *indexPlan
	Config                    config.Config
	home                      string
	keys                      []string
	targets                   map[string]target
	db                        *sql.DB
}
type Proposal struct {
	// Transient input for new automatic saves only. Never part of note identity.
	ValueAssessment *ValueAssessment `yaml:"-" json:"-"`
	// Owner is the knowledge attribution. Note.owner is the internal storage key.
	Owner       string   `yaml:"owner,omitempty" json:"owner"`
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
	ValueLevel string `yaml:"value_level,omitempty" json:"value_level,omitempty"`
	SkipReason string `yaml:"-" json:"skip_reason,omitempty"`
	// Validity is independent of the checkout. Freshness and Issues remain
	// the conservative combined assessment for older clients.
	Validity       string   `yaml:"-" json:"validity,omitempty"`
	ValidityIssues []string `yaml:"-" json:"validity_issues,omitempty"`
	Applicability  string   `yaml:"-" json:"applicability,omitempty"`
	// Confirmations with an unchanged body and file set may apply to more
	// than one baseline. Only a successful Git comparison can select one.
	ConfirmedCommits  []string `yaml:"confirmed_commits,omitempty" json:"confirmed_commits,omitempty"`
	MatchedCommit     string   `yaml:"-" json:"matched_commit,omitempty"`
	VersionOf         string   `yaml:"version_of,omitempty" json:"version_of,omitempty"`
	VersionOfRevision string   `yaml:"version_of_revision,omitempty" json:"version_of_revision,omitempty"`
	EvidenceState     string   `yaml:"-" json:"evidence_state,omitempty"`
	EvidenceReason    string   `yaml:"-" json:"evidence_reason,omitempty"`
	// Part of the reviewed revision, never copied to an unrelated edit.
	RecheckResult      string          `yaml:"recheck_result,omitempty" json:"recheck_result,omitempty"`
	RecheckReason      string          `yaml:"recheck_reason,omitempty" json:"-"`
	SpaceReason        string          `yaml:"-" json:"space_reason,omitempty"`
	VerificationReason string          `yaml:"-" json:"verification_reason,omitempty"`
	Issues             []string        `yaml:"-" json:"issues,omitempty"`
	Conflicts          []string        `yaml:"-" json:"conflicts,omitempty"`
	SupersededBy       string          `yaml:"-" json:"superseded_by,omitempty"`
	NextReview         string          `yaml:"-" json:"next_review,omitempty"`
	VerificationSource string          `yaml:"-" json:"verification_source,omitempty"`
	VerifiedAt         string          `yaml:"-" json:"verified_at,omitempty"`
	Sensitivity        *privacy.Report `yaml:"-" json:"sensitivity,omitempty"`
	Redacted           bool            `yaml:"-" json:"redacted,omitempty"`
	Action             string          `yaml:"-" json:"action,omitempty"`
	ReviewInfo         `yaml:",inline"`
	Origin             string `yaml:"origin,omitempty" json:"origin,omitempty"`
	Space              string `yaml:"-" json:"space,omitempty"`
	owner              string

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
	s := &Store{scans: new(privacy.Cache), facts: new(claimCache), home: home, catalogOnly: o.RequireRegistered, background: newIndexQueue()}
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
func (s *Store) Close() error {
	s.background.wait.Wait()
	return s.db.Close()
}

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
	validScope := p.Scope == "" || p.Scope == "project" || (s.catalogOnly && p.Scope == "global")
	if strings.TrimSpace(p.Task) == "" || !validScope {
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
	if p.Owner == "" {
		if origin == "agent" && p.ValueAssessment != nil {
			return Note{}, fmt.Errorf("%w: explicitly specify owner=agent with value_assessment", ErrInvalid)
		}
		p.Owner = OwnerUser
	}
	if !ValidOwner(p.Owner) {
		return Note{}, ErrInvalid
	}
	if p.Scope == "" {
		p.Scope = "project"
	}
	keys, err := s.scopes(p.Scope)
	if err != nil {
		return Note{}, err
	}
	if strings.TrimSpace(p.Content) == "" || !utf8.ValidString(p.Content) || credentials.IsCredential(p.Content) {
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
	var value ValueDecision
	if origin == "agent" && p.Owner == OwnerAgent {
		if p.ValueAssessment == nil {
			return Note{}, fmt.Errorf("%w: value_assessment required for automatic saves", ErrInvalid)
		}
		value, err = p.ValueAssessment.Evaluate()
		if err != nil {
			return Note{}, err
		}
		if value.SkipReason != "" {
			// No identity, draft, history, index work or copy of the input.
			return Note{Proposal: Proposal{Owner: p.Owner, Scope: p.Scope}, owner: keys[0], Space: s.targets[keys[0]].name,
				Origin: origin, Status: "skipped", Action: "skipped", ValueLevel: value.Level, SkipReason: value.SkipReason,
				ReviewInfo: ReviewInfo{NextAction: "none"}}, nil
		}
	}
	p.ValueAssessment = nil
	n := Note{Proposal: p, ID: newNoteID(), Origin: origin, ValueLevel: value.Level}
	err = s.publishing(ctx, func(s *Store) error {
		policy, e := s.reviewPolicy()
		if e != nil {
			return e
		}
		var matches proposalMatches
		if once || policy.Mode != "manual" {
			matches, e = s.reviewMatches(ctx, keys[0], n, once, policy.Mode == "smart")
			if e != nil {
				return e
			}
			if prior := matches.duplicate; prior != nil {
				// Never echo unrelated fields or the stored body of a pending draft.
				n.ID, n.Revision, n.Status, n.Space, n.owner = prior.ID, prior.Revision, prior.Status, prior.Space, prior.owner
				n.ReviewInfo, n.Origin, n.Action = prior.ReviewInfo, prior.Origin, "duplicate"
				n.ValueLevel = prior.ValueLevel
				return nil
			}
		}
		var previous *Note
		if policy.Mode == "smart" && policy.DetectConflict && policy.KeepHistory && matches.unique != nil {
			candidate := matches.unique
			if canExtend(*candidate, n) && (origin != "agent" || !AgentNote(*candidate).Redacted) {
				s.fresh(ctx, candidate)
				if candidate.Freshness == "current" {
					n.ID, n.Base = candidate.ID, candidate.Revision
					previous = candidate
					if n.ValueLevel == "" {
						n.ValueLevel = candidate.ValueLevel
					}
					matches.conflict = false
				}
			}
		}
		n, e = s.submitLocked(ctx, keys[0], n, false, policy, previous, matches.conflict)
		return e
	})
	return n, err
}

func newNoteID() string {
	var id [16]byte
	rand.Read(id[:])
	return fmt.Sprintf("%x", id)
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
		if dir == archiveDir && errors.Is(e, os.ErrNotExist) {
			receipt, e = os.ReadFile(s.path("deleting", key, id))
		}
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
	// An unrecognized optional label must not make a legacy note unreadable.
	if n.ValueLevel != "standard" && n.ValueLevel != "high" {
		n.ValueLevel = ""
	}
	if n.Owner == "" {
		n.Owner = OwnerUnknown
	}
	if !ValidOwner(n.Owner) && n.Owner != OwnerUnknown {
		return Note{}, ErrConflict
	}
	n.Content = string(body)
	n.Scope = scopeName(key)
	n.owner, n.Space = key, s.targets[key].name
	n.Revision = rev
	switch {
	case dir == "drafts":
		n.setStatus("draft")
	case dir == archiveDir:
		n.setStatus("archived")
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
	notes, err := s.rawList(ctx, scope, dir)
	if s.agentRead {
		for i := range notes {
			notes[i] = s.visible(notes[i])
		}
	}
	return notes, err
}

// Only compare verified metadata here. No excerpts or returned agent data.
func (s *Store) rawList(ctx context.Context, scope, dir string) ([]Note, error) {
	ctx = withValidity(ctx)
	keys, err := s.scopes(scope)
	if err != nil {
		return nil, err
	}
	out := []Note{}
	for _, k := range keys {
		err := s.visitNotes(ctx, k, dir, func(n Note) bool {
			if !s.agentRead {
				s.scan(&n)
			}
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
	n, err := s.rawGet(ctx, id, scope)
	if err != nil {
		return Note{}, err
	}
	return s.visible(n), nil
}

func (s *Store) rawGet(ctx context.Context, id, scope string) (Note, error) {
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
			if !s.agentRead {
				s.scan(&n)
			}
			s.fresh(ctx, &n)
		}
		return n, e
	}
	return Note{}, ErrNotFound
}
