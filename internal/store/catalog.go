package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
)

var projectID = regexp.MustCompile("^project-(name-)?[0-9a-f]{64}$")

type entry struct {
	Name       string `json:"name"`
	Archived   bool   `json:"archived,omitempty"`
	Generation uint64 `json:"generation,omitempty"`
}
type catalog map[string]entry

func named(name string) bool {
	return validSelector(name) && name != "." && name != ".." && !strings.Contains(name, "/")
}
func (s *Store) catalog() (catalog, error) {
	c := catalog{}
	b, e := os.ReadFile(filepath.Join(s.home, "spaces.json"))
	if errors.Is(e, os.ErrNotExist) {
		return c, nil
	}
	if e != nil {
		return nil, e
	}
	if e = json.Unmarshal(b, &c); e != nil || c == nil {
		return nil, fmt.Errorf("%w: invalid spaces.json", ErrInvalid)
	}
	seen := map[string]bool{}
	for k, v := range c {
		if !projectID.MatchString(k) || !strings.HasPrefix(k, "project-name-") || !named(v.Name) || seen[v.Name] {
			return nil, fmt.Errorf("%w: invalid space mapping", ErrConflict)
		}
		seen[v.Name] = true
	}
	return c, nil
}
func (s *Store) saveCatalog(c catalog) error {
	b, e := json.MarshalIndent(c, "", "  ")
	if e != nil {
		return e
	}
	return write(filepath.Join(s.home, "spaces.json"), b, true)
}
func (c catalog) key(name string) (string, error) {
	for k, v := range c {
		if v.Name == name {
			if v.Archived {
				return "", fmt.Errorf("%w: archived space, use dk space unarchive %q", ErrConflict, name)
			}
			return k, nil
		}
	}
	// A renamed space keeps its original storage key. Reusing its name must
	// never expose that space, even after several rename cycles.
	k := "project-name-" + hash([]byte(name))
	for i := 1; ; i++ {
		if _, used := c[k]; !used {
			return k, nil
		}
		k = "project-name-" + hash([]byte(fmt.Sprintf("%s\x00%d", name, i)))
	}
}
func (s *Store) checkSpaces(register bool) error {
	if len(s.targets) == 0 {
		return nil
	}
	c, e := s.catalog()
	if e != nil {
		return e
	}
	dirty := false
	for key, t := range s.targets {
		if t.dir != "" {
			continue
		}
		if s.spaceRevision != "" && namedHubSpace(key, c[key]).Revision != s.spaceRevision {
			return ErrConflict
		}
		if s.bindingKey != "" {
			b, err := s.bindings()
			if err != nil {
				return err
			}
			if b[s.bindingKey] != key {
				return ErrConflict
			}
		}
		if s.catalogOnly {
			// Rechecked under the writer lock. Never follow a rename or
			// register an old name when a tool uses a stale selection.
			if v, ok := c[key]; !ok || v.Archived || v.Name != t.name {
				return fmt.Errorf("%w: space changed, refresh list_spaces", ErrConflict)
			}
			continue
		}
		k, e := c.key(t.name)
		if e != nil || k != key {
			return fmt.Errorf("%w: space changed, reopen client", ErrConflict)
		}
		if register && c[k].Name == "" {
			if t.name == "common" || t.name == "default" {
				return fmt.Errorf("%w: use --default for shared knowledge", ErrInvalid)
			}
			c[k] = entry{Name: t.name}
			dirty = true
		}
	}
	if dirty {
		return s.saveCatalog(c)
	}
	return nil
}

type SpaceInfo struct {
	Name          string `json:"name"`
	Kind          string `json:"kind"`
	Archived      bool   `json:"archived,omitempty"`
	Notes         int    `json:"notes"`
	Drafts        int    `json:"drafts"`
	ArchivedNotes int    `json:"archived_notes"`
	Vectors       int    `json:"vectors"`
}

func (s *Store) counts(ctx context.Context, k string, i SpaceInfo) (SpaceInfo, error) {
	for dir, dest := range map[string]*int{"notes": &i.Notes, "drafts": &i.Drafts, archiveDir: &i.ArchivedNotes} {
		files, e := os.ReadDir(filepath.Join(s.home, dir, k))
		if e != nil && !errors.Is(e, os.ErrNotExist) {
			return i, e
		}
		for _, f := range files {
			id, ok := strings.CutSuffix(f.Name(), ".md")
			if ok && validID.MatchString(id) && f.Type().IsRegular() {
				*dest++
			}
		}
	}
	err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM vectors WHERE owner=?", k).Scan(&i.Vectors)
	return i, err
}

// Inventory reports file counts independently of the rebuildable index.
func (s *Store) Inventory(ctx context.Context, archived, personal bool) ([]SpaceInfo, error) {
	c, e := s.catalog()
	if e != nil {
		return nil, e
	}
	all := map[string]SpaceInfo{"global": {Name: "global", Kind: "global"}}
	if personal {
		all["personal"] = SpaceInfo{Name: "personal", Kind: "personal"}
	}
	for _, dir := range []string{"notes", "drafts", archiveDir} {
		files, e := os.ReadDir(filepath.Join(s.home, dir))
		if e != nil && !errors.Is(e, os.ErrNotExist) {
			return nil, e
		}
		for _, f := range files {
			k := f.Name()
			if !f.IsDir() || !projectID.MatchString(k) {
				continue
			}
			kind := "git"
			if strings.HasPrefix(k, "project-name-") {
				kind = "legacy"
			}
			all[k] = SpaceInfo{Name: k, Kind: kind}
		}
	}
	for k, v := range c {
		all[k] = SpaceInfo{Name: v.Name, Kind: "space", Archived: v.Archived}
	}
	out := []SpaceInfo{}
	for k, i := range all {
		if i.Archived != archived {
			continue
		}
		item, e := s.counts(ctx, k, i)
		if e != nil {
			return nil, e
		}
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}
func (s *Store) Details(ctx context.Context) (SpaceInfo, error) {
	if len(s.keys) != 1 || len(s.targets) != 1 {
		return SpaceInfo{}, ErrInvalid
	}
	k := s.keys[0]
	t := s.targets[k]
	kind := "space"
	if t.dir != "" {
		kind = "git"
	}
	i, e := s.counts(ctx, k, SpaceInfo{Name: t.name, Kind: kind})
	if e != nil {
		return i, e
	}
	if i.Notes+i.Drafts+i.ArchivedNotes == 0 {
		c, e := s.catalog()
		if e != nil {
			return i, e
		}
		if c[k].Name == "" {
			return i, ErrNotFound
		}
	}
	return i, nil
}
func (s *Store) ChangeSpace(ctx context.Context, op, name, next string) error {
	return s.changeSpace(ctx, op, name, next, nil)
}

// The CLI and hub use the same lock and transitions. Only the CLI can claim
// legacy data. Hub requests must still match the listed identity under lock.
func (s *Store) changeSpace(ctx context.Context, op, name, next string, change *SpaceChange) error {
	if !named(name) || !slices.Contains([]string{"create", "rename", "rm", "restore", "claim"}, op) {
		return ErrInvalid
	}
	return s.mutate(ctx, func() error {
		c, e := s.catalog()
		if e != nil {
			return e
		}
		var key string
		for k, v := range c {
			candidate := v.Name
			if change != nil && op != "create" {
				candidate = agentSpaceName(k, v.Name)
			}
			if candidate == name {
				key = k
			}
		}
		save := func(k string) error {
			if change == nil {
				return s.saveCatalog(c)
			}
			change.HubSpace = namedHubSpace(k, c[k])
			return s.saveHubChange(c, change)
		}
		if op == "create" {
			if key != "" {
				return ErrConflict
			}
			k, err := c.key(name)
			if err != nil {
				return err
			}
			if change != nil {
				if err := s.checkUnusedOwner(k); err != nil {
					return err
				}
			}
			c[k] = entry{Name: name}
			return save(k)
		}
		if key == "" {
			if op != "claim" {
				return ErrNotFound
			}
			k := "project-name-" + hash([]byte(name))
			if c[k].Name != "" {
				return ErrConflict
			}
			i, e := s.counts(ctx, k, SpaceInfo{})
			if e != nil {
				return e
			}
			if i.Notes+i.Drafts+i.ArchivedNotes == 0 {
				return ErrNotFound
			}
			c[k] = entry{Name: name}
			return s.saveCatalog(c)
		}
		v := c[key]
		if change != nil && namedHubSpace(key, v).Revision != change.Revision {
			return fmt.Errorf("%w: space changed, refresh list_spaces", ErrConflict)
		}
		if v.Archived != (op == "restore") {
			return ErrConflict
		}
		switch op {
		case "rename":
			if !named(next) {
				return ErrInvalid
			}
			dest, e := c.key(next)
			if e != nil || c[dest].Name != "" {
				return ErrConflict
			}
			i, e := s.counts(ctx, dest, SpaceInfo{})
			if e != nil {
				return e
			}
			if i.Notes+i.Drafts+i.ArchivedNotes > 0 {
				return ErrConflict
			}
			v.Name = next
		case "rm":
			v.Archived = true
		case "restore":
			v.Archived = false
		case "claim":
			return nil
		}
		v.Generation++
		c[key] = v
		return save(key)
	})
}
