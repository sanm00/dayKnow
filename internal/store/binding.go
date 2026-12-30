package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/sanm00/dayKnow/internal/project"
)

var ErrSpaceRequired = errors.New("space_required: use -s NAME, --default or dk space bind NAME")

// ProjectBinding never exposes an absolute path. A key is a lookup hint,
// not a capability. Only the local CLI resolves directories.
type ProjectBinding struct {
	Key       string `json:"key,omitempty"`
	Name      string `json:"name,omitempty"`
	Space     string `json:"space,omitempty"`
	Selector  string `json:"selector,omitempty"`
	Revision  string `json:"revision,omitempty"`
	Candidate string `json:"candidate,omitempty"`
	Status    string `json:"status"`
}

// ProjectStatus is usable from read-only agent sandboxes. It reads only the
// local directory identity and mappings, without opening configuration or SQLite.
func ProjectStatus(ctx context.Context, home string) (ProjectBinding, error) {
	if home == "" {
		h, err := os.UserHomeDir()
		if err != nil {
			return ProjectBinding{}, err
		}
		home = filepath.Join(h, ".dayknow")
	}
	return (&Store{home: home}).Project(ctx, ".")
}

func (s *Store) bindings() (map[string]string, error) {
	b := map[string]string{}
	raw, err := os.ReadFile(filepath.Join(s.home, "bindings.json"))
	if errors.Is(err, os.ErrNotExist) {
		return b, nil
	}
	if err != nil {
		return nil, err
	}
	if json.Unmarshal(raw, &b) != nil || b == nil {
		return nil, ErrConflict
	}
	for k, v := range b {
		if !validRevision(k) || !projectID.MatchString(v) || !strings.HasPrefix(v, "project-name-") {
			return nil, ErrConflict
		}
	}
	return b, nil
}

func (s *Store) binding(key string) (ProjectBinding, error) {
	p := ProjectBinding{Key: key, Status: "unbound"}
	if !validRevision(key) {
		return p, ErrInvalid
	}
	b, err := s.bindings()
	if err != nil {
		return p, err
	}
	k, ok := b[key]
	if !ok {
		return p, nil
	}
	c, err := s.catalog()
	if err != nil {
		return p, err
	}
	v, ok := c[k]
	if !ok || v.Archived {
		p.Status = "unavailable"
		return p, nil
	}
	h := namedHubSpace(k, v)
	p.Space, p.Selector, p.Revision, p.Status = v.Name, h.Space, h.Revision, "bound"
	return p, nil
}

// Git worktrees share a common identity. Directory bindings are limited to
// non-Git directories and never inherited across a repository boundary.
func (s *Store) Project(ctx context.Context, dir string) (ProjectBinding, error) {
	abs, e := filepath.Abs(dir)
	if e != nil {
		return ProjectBinding{}, e
	}
	root, e := filepath.EvalSymlinks(abs)
	if e != nil {
		return ProjectBinding{}, e
	}
	gitRoot, gitKey, gitErr := project.Resolve(ctx, root)
	if ctx.Err() != nil {
		return ProjectBinding{}, ctx.Err()
	}
	var p ProjectBinding
	if gitErr == nil {
		root = gitRoot
		p, e = s.binding(hash([]byte(gitKey)))
	} else {
		b, err := s.bindings()
		if err != nil {
			return p, err
		}
		current := root
		for {
			if _, err := os.Lstat(filepath.Join(current, ".git")); !errors.Is(err, os.ErrNotExist) {
				return ProjectBinding{Status: "unavailable"}, nil
			}
			key := hash([]byte("dir:" + current))
			if _, ok := b[key]; ok {
				root = current
				break
			}
			parent := filepath.Dir(current)
			if parent == current {
				break
			}
			current = parent
		}
		p, e = s.binding(hash([]byte("dir:" + root)))
	}
	if e != nil {
		return p, e
	}
	p.Name = filepath.Base(root)
	if p.Status == "unbound" {
		c, err := s.catalog()
		if err != nil {
			return p, err
		}
		for _, v := range c {
			if !v.Archived && newHubName(v.Name) && strings.EqualFold(v.Name, p.Name) {
				if p.Candidate != "" {
					p.Candidate = ""
					break
				}
				p.Candidate = v.Name
			}
		}
	}
	return p, nil
}

func (s *Store) Bind(ctx context.Context, dir, name string) error {
	return s.mutate(ctx, func() error {
		p, err := s.Project(ctx, dir)
		if err != nil {
			return err
		}
		if p.Key == "" {
			return ErrSpaceRequired
		}
		b, err := s.bindings()
		if err != nil {
			return err
		}
		if name == "" {
			if _, ok := b[p.Key]; !ok {
				return ErrNotFound
			}
			if err := s.forgetRepository(p.Key); err != nil {
				return err
			}
			delete(b, p.Key)
		} else {
			if !newHubName(name) {
				return ErrInvalid
			}
			c, err := s.catalog()
			if err != nil {
				return err
			}
			k, err := c.key(name)
			if err != nil {
				return err
			}
			if c[k].Name == "" {
				return ErrNotFound
			}
			if prev := b[p.Key]; prev != "" && prev != k {
				return fmt.Errorf("%w: unbind first", ErrConflict)
			}
			b[p.Key] = k
		}
		return saveJSON(filepath.Join(s.home, "bindings.json"), b)
	})
}

func (s *Store) SuggestedSpace(key string) (string, error) {
	p, e := s.binding(key)
	return p.Selector, e
}

// Pin the catalog revision in the selected view for a second check under
// the writer lock, including archive/restore and binding changes.
func (s *Store) CheckedView(ctx context.Context, space, revision, key string) (*Store, error) {
	if key != "" {
		p, e := s.binding(key)
		if e != nil {
			return nil, e
		}
		if p.Selector == "" || p.Selector != space || revision != p.Revision {
			return nil, ErrConflict
		}
	}
	v, err := s.HubView(ctx, space)
	if err != nil {
		return nil, err
	}
	if revision != "" {
		if space == "" || space == "default" || !validRevision(revision) {
			return nil, ErrInvalid
		}
		v.spaceRevision = revision
		v.bindingKey = key
		if err = v.checkSpaces(false); err != nil {
			return nil, err
		}
	}
	return v, nil
}
