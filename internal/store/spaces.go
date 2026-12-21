package store

import (
	"context"
	"fmt"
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
		}
		if _, ok := s.targets[key]; !ok {
			s.targets[key] = target{name, dir}
			s.keys = append(s.keys, key)
		}
	}
	if len(s.keys) == 0 || o.IncludeGlobal {
		s.keys = append(s.keys, "global")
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
	if scope == "personal" && len(s.targets) == 0 {
		return []string{scope}, nil
	}
	var out []string
	for _, k := range s.keys {
		if scopeName(k) == scope {
			out = append(out, k)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%w: select a space with -space NAME or choose --global or --personal", ErrInvalid)
	}
	return out, nil
}

func (s *Store) singleTarget() error {
	if len(s.keys) > 1 {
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
