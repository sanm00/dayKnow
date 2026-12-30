package store

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/sanm00/dayKnow/internal/project"
)

// Local checkouts are optional hints for Git evidence only. Backup uses an
// allowlist and deliberately excludes this file as well as bindings.json.
const repositoryFile = "local-repositories.json"

func (s *Store) repositories() (map[string]string, error) {
	roots := make(map[string]string)
	path := filepath.Join(s.home, repositoryFile)
	fi, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return roots, nil
	}
	if err != nil || !fi.Mode().IsRegular() || fi.Mode().Perm()&0077 != 0 {
		return nil, ErrConflict
	}
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &roots) != nil || roots == nil {
		return nil, ErrConflict
	}
	for key, dir := range roots {
		if !validRevision(key) || !filepath.IsAbs(dir) || filepath.Clean(dir) != dir {
			return nil, ErrConflict
		}
	}
	return roots, nil
}

func (s *Store) forgetRepository(key string) error {
	roots, err := s.repositories()
	if err != nil || roots[key] == "" {
		return err
	}
	delete(roots, key)
	return saveJSON(filepath.Join(s.home, repositoryFile), roots)
}

// RememberRepository is local CLI only. It cannot create a project binding
// or change which space receives a submission.
func (s *Store) RememberRepository(ctx context.Context, remember bool) error {
	return s.mutate(ctx, func() error {
		root, repo, err := project.Resolve(ctx, ".")
		if err != nil {
			return ErrSpaceRequired
		}
		key := hash([]byte(repo))
		if !remember {
			return s.forgetRepository(key)
		}
		p, err := s.binding(key)
		if err != nil {
			return err
		}
		if p.Status != "bound" {
			return ErrSpaceRequired
		}
		roots, err := s.repositories()
		if err != nil {
			return err
		}
		roots[key] = root
		return saveJSON(filepath.Join(s.home, repositoryFile), roots)
	})
}

func (s *Store) rememberedRepository(ctx context.Context, space string, bindings map[string]string) string {
	roots, err := s.repositories()
	if err != nil {
		return ""
	}
	var key string
	for k := range roots {
		if bindings[k] == space {
			if key != "" {
				return "" // multiple checkouts for one space, do not guess
			}
			key = k
		}
	}
	if key == "" {
		return ""
	}
	root, repo, err := project.Resolve(ctx, roots[key])
	if err != nil || root != roots[key] || hash([]byte(repo)) != key {
		return ""
	}
	return root
}
