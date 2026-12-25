package store

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/sanm00/dayKnow/internal/project"
)

func validSelector(name string) bool {
	return name != "" && !strings.HasPrefix(name, "-") && strings.TrimSpace(name) == name && utf8.ValidString(name) && strings.IndexFunc(name, unicode.IsControl) < 0
}

type target struct{ name, dir string }

// Bare names never depend on what exists in the current directory.
func (s *Store) selectSpaces(ctx context.Context, o Options) error {
	s.targets = make(map[string]target)
	if o.WorkDir != "" {
		if len(o.Spaces) > 0 {
			return fmt.Errorf("%w: use either WorkDir or Spaces", ErrInvalid)
		}
		key, err := project.Key(ctx, o.WorkDir)
		if err != nil {
			return err
		}
		if key != "" {
			s.targets[key] = target{o.WorkDir, o.WorkDir}
			s.keys = append(s.keys, key)
		}
	}
	c, e := s.catalog()
	if e != nil {
		return e
	}
	if o.AllSpaces {
		if len(o.Spaces) > 0 || o.WorkDir != "" || o.IncludeDefault {
			return ErrInvalid
		}
		for key, v := range c {
			if !v.Archived {
				s.keys = append(s.keys, key)
				s.targets[key] = target{name: v.Name}
			}
		}
		slices.SortFunc(s.keys, func(a, b string) int {
			return strings.Compare(s.targets[a].name, s.targets[b].name)
		})
	}
	for _, name := range o.Spaces {
		if !validSelector(name) {
			return fmt.Errorf("%w: invalid space name", ErrInvalid)
		}
		key, dir := "", ""
		if name == "." || name == ".." || strings.Contains(name, "/") {
			var err error
			dir, key, err = project.Resolve(ctx, name)
			if err != nil {
				return fmt.Errorf("%w: %v", ErrInvalid, err)
			}
		}
		if dir == "" {
			key, e = c.key(name)
			if e != nil {
				return e
			}
			if o.RequireRegistered && c[key].Name != name {
				return fmt.Errorf("%w: select an existing named space", ErrInvalid)
			}
		}
		if _, ok := s.targets[key]; !ok {
			s.targets[key] = target{name, dir}
			s.keys = append(s.keys, key)
		}
	}
	if len(s.keys) == 0 && !o.IncludePersonal || o.IncludeDefault || o.AllSpaces {
		s.keys = append(s.keys, "global")
	}
	if o.IncludePersonal {
		s.keys = append(s.keys, "personal")
	}
	return nil
}

func (s *Store) scopes(scope string) ([]string, error) {
	if e := s.checkSpaces(false); e != nil {
		return nil, e
	}
	if scope == "" {
		return s.keys, nil
	}
	if scope == "personal" && len(s.targets) == 0 && !s.catalogOnly {
		return []string{scope}, nil
	}
	var out []string
	for _, k := range s.keys {
		if scopeName(k) == scope {
			out = append(out, k)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%w: select a space with -space NAME or choose --default or --personal", ErrInvalid)
	}
	return out, nil
}

func (s *Store) singleTarget() error {
	if s.merged || len(s.keys) > 1 {
		return fmt.Errorf("%w: select one destination for writes", ErrInvalid)
	}
	return nil
}

func (n Note) Location() string {
	if n.Space != "" {
		return "space=" + n.Space
	}
	return n.Scope
}

func (n Note) identity() string { return n.owner + "/" + n.ID }

// SelectedInventory reports only the active sources chosen by the caller.
func (s *Store) SelectedInventory(ctx context.Context) ([]SpaceInfo, error) {
	keys, err := s.scopes("")
	if err != nil {
		return nil, err
	}
	out := make([]SpaceInfo, 0, len(keys))
	for _, key := range keys {
		info := SpaceInfo{Name: key, Kind: key}
		if key == "global" {
			info.Name = "default"
			info.Kind = "default"
		}
		if t, ok := s.targets[key]; ok {
			info.Name = t.name
			info.Kind = "space"
			if t.dir != "" {
				info.Kind = "git"
			}
		}
		row, e := s.counts(ctx, key, info)
		if e != nil {
			return nil, e
		}
		out = append(out, row)
	}
	return out, nil
}

// Owner returns a single-source view sharing the parent's database. Only
// the original store owns Close. Never expand a selection from note metadata.
func (s *Store) Owner(n Note) (*Store, error) {
	if !slices.Contains(s.keys, n.owner) {
		return nil, ErrNotFound
	}
	one := *s
	one.keys = []string{n.owner}
	one.targets = map[string]target{}
	if t, ok := s.targets[n.owner]; ok {
		one.targets[n.owner] = t
	}
	return &one, nil
}

// ResolveID checks every selected directory before resolving an ID. Avoid
// loading unrelated note bodies when looking up a short prefix.
func (s *Store) ResolveID(ctx context.Context, id string, draft, archived bool) (Note, error) {
	if len(id) < 8 || len(id) > 32 || strings.Trim(id, "0123456789abcdef") != "" {
		return Note{}, fmt.Errorf("%w: 请输入 8 至 32 位小写十六进制 ID", ErrInvalid)
	}
	dir := "notes"
	if draft {
		dir = "drafts"
	} else if archived {
		dir = archiveDir
	}
	keys, err := s.scopes("")
	if err != nil {
		return Note{}, err
	}
	var key, full string
	for _, k := range keys {
		if err = ctx.Err(); err != nil {
			return Note{}, err
		}
		files, e := os.ReadDir(filepath.Join(s.home, dir, k))
		if os.IsNotExist(e) {
			continue
		}
		if e != nil {
			return Note{}, e
		}
		for _, f := range files {
			candidate, ok := strings.CutSuffix(f.Name(), ".md")
			if !ok || !validID.MatchString(candidate) || !strings.HasPrefix(candidate, id) {
				continue
			}
			if full != "" {
				return Note{}, fmt.Errorf("%w: ID 不唯一，请补充字符或指定空间", ErrConflict)
			}
			key, full = k, candidate
		}
	}
	if full == "" {
		return Note{}, ErrNotFound
	}
	n, err := s.read(dir, key, full)
	if err == nil {
		s.fresh(ctx, &n)
		if archived && !s.agentRead {
			s.scan(&n)
		}
	}
	return n, err
}

// Sources returns single-owner views for explicit index maintenance.
func (s *Store) Sources() ([]*Store, error) {
	keys, e := s.scopes("")
	if e != nil {
		return nil, e
	}
	out := make([]*Store, 0, len(keys))
	for _, k := range keys {
		one, e := s.Owner(Note{owner: k})
		if e != nil {
			return nil, e
		}
		out = append(out, one)
	}
	return out, nil
}
