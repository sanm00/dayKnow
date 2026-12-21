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
	"os/exec"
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

type Options struct{ Home, WorkDir string }
type Store struct {
	home, project string
	db            *sql.DB
}
type Proposal struct {
	Title   string `yaml:"title" json:"title"`
	Type    string `yaml:"type" json:"type"`
	Scope   string `yaml:"-" json:"scope"`
	Content string `yaml:"-" json:"content,omitempty"`
}
type Note struct {
	Proposal `yaml:",inline"`
	ID       string `yaml:"id" json:"id"`
	Revision string `yaml:"-" json:"revision"`
	Status   string `yaml:"-" json:"status"`
}

func hash(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }

func Open(ctx context.Context, o Options, init bool) (*Store, error) {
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
	cfg := filepath.Join(home, "config.yaml")
	if init {
		if err = os.MkdirAll(home, 0700); err != nil {
			return nil, err
		}
		if err = writeNew(cfg, []byte("version: 1\n")); err != nil && !errors.Is(err, os.ErrExist) {
			return nil, err
		}
	}
	raw, err := os.ReadFile(cfg)
	if err != nil {
		return nil, fmt.Errorf("run dk init: %w", err)
	}
	var config struct{ Version int }
	if yaml.Unmarshal(raw, &config) != nil || config.Version != 1 {
		return nil, errors.New("unsupported config.yaml")
	}
	s := &Store{home: home}
	cmd := exec.CommandContext(ctx, "git", "rev-parse", "--path-format=absolute", "--git-common-dir")
	cmd.Dir = o.WorkDir
	if out, e := cmd.Output(); e == nil {
		p, e := filepath.EvalSymlinks(strings.TrimSuffix(string(out), "\n"))
		if e != nil {
			return nil, e
		}
		s.project = "project-" + hash([]byte(p))
	} else if ctx.Err() != nil {
		return nil, ctx.Err()
	} else if _, ok := e.(*exec.ExitError); !ok && !errors.Is(e, exec.ErrNotFound) {
		return nil, e
	}

	path := filepath.Join(home, "index.sqlite")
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
func writeNew(path string, b []byte) error {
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
	return os.Link(f.Name(), path)
}
func (s *Store) scopes(scope string) ([]string, error) {
	switch scope {
	case "global", "personal":
		return []string{scope}, nil
	case "project":
		if s.project != "" {
			return []string{s.project}, nil
		}
	case "":
		if s.project != "" {
			return []string{s.project, "global"}, nil
		}
		return []string{"global"}, nil
	}
	return nil, fmt.Errorf("%w: choose a valid scope (project requires Git)", ErrInvalid)
}
func scopeName(key string) string {
	if strings.HasPrefix(key, "project-") {
		return "project"
	}
	return key
}
func (s *Store) path(dir, key, id string) string { return filepath.Join(s.home, dir, key, id+".md") }

func (s *Store) Propose(ctx context.Context, p Proposal) (Note, error) {
	if err := ctx.Err(); err != nil {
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
	n := Note{Proposal: p, ID: fmt.Sprintf("%x", id), Status: "draft"}
	meta, err := yaml.Marshal(n)
	if err != nil {
		return Note{}, err
	}
	b := []byte("---\n" + string(meta) + "---\n" + p.Content)
	n.Revision = hash(b)
	return n, writeNew(s.path("drafts", keys[0], n.ID), b)
}

func (s *Store) load(key, id string, draft bool) (Note, error) {
	if !validID.MatchString(id) {
		return Note{}, ErrNotFound
	}
	dir := "notes"
	if draft {
		dir = "drafts"
	}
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
	header, body, ok := bytes.Cut(b, []byte("\n---\n"))
	var n Note
	if !ok || !bytes.HasPrefix(header, []byte("---\n")) || yaml.Unmarshal(header[4:], &n) != nil || n.ID != id {
		return Note{}, ErrConflict
	}
	n.Content = string(body)
	n.Scope = scopeName(key)
	n.Revision = rev
	n.Status = "published"
	if draft {
		n.Status = "draft"
	}
	return n, nil
}

func (s *Store) List(ctx context.Context, scope string, draft bool) ([]Note, error) {
	keys, err := s.scopes(scope)
	if err != nil {
		return nil, err
	}
	out := []Note{}
	dir := "notes"
	if draft {
		dir = "drafts"
	}
	for _, k := range keys {
		entries, e := os.ReadDir(filepath.Join(s.home, dir, k))
		if errors.Is(e, os.ErrNotExist) {
			continue
		}
		if e != nil {
			return nil, e
		}
		for _, entry := range entries {
			if e = ctx.Err(); e != nil {
				return nil, e
			}
			id, ok := strings.CutSuffix(entry.Name(), ".md")
			if !ok || !validID.MatchString(id) {
				continue
			}
			n, e := s.load(k, id, draft)
			if errors.Is(e, os.ErrNotExist) || errors.Is(e, ErrConflict) {
				continue
			}
			if e != nil {
				return nil, e
			}
			out = append(out, n)
		}
	}
	return out, nil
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
		return n, e
	}
	return Note{}, ErrNotFound
}

// Approve only the bytes actually displayed to the reviewer.
func (s *Store) Approve(ctx context.Context, n Note) error {
	keys, err := s.scopes(n.Scope)
	if err != nil {
		return err
	}
	k := keys[0]
	if !validID.MatchString(n.ID) {
		return ErrInvalid
	}
	src := s.path("drafts", k, n.ID)
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if hash(b) != n.Revision {
		return ErrConflict
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	dst := s.path("notes", k, n.ID)
	if err = writeNew(dst, b); errors.Is(err, os.ErrExist) {
		old, e := os.ReadFile(dst)
		if e != nil || !bytes.Equal(old, b) {
			return ErrConflict
		}
	} else if err != nil {
		return err
	}
	if err = writeNew(s.path("approvals", k, n.ID), []byte(n.Revision)); err != nil {
		return err
	}
	if err = os.Remove(src); err != nil {
		return err
	}
	return s.Index(ctx, n.Scope, false)
}
