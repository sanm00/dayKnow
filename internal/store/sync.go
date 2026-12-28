package store

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
)

type SyncResult struct {
	Location string `json:"location"`
	ImportReport
}

// SyncFiles replays existing plans only. Only new publications follow the library indexing policy.
func SyncFiles(ctx context.Context, opts Options, dry bool) ([]SyncResult, error) {
	open := Open
	if dry {
		open = openLibrary
	}
	s, e := open(ctx, opts, false)
	if e != nil {
		return nil, e
	}
	if !dry {
		defer s.Close()
	}
	sources, e := s.Sources()
	if e != nil {
		return nil, e
	}
	out := []SyncResult{}
	for _, one := range sources {
		key := one.keys[0]
		location := scopeName(key)
		if location == "global" {
			location = "default"
		} else if location == "project" {
			location = "space=" + one.targets[key].name
		}
		_, e = os.Stat(filepath.Join(s.home, "sync", key+".json"))
		if errors.Is(e, os.ErrNotExist) && opts.AllSpaces {
			continue
		}
		if e != nil {
			return out, fmt.Errorf("%w: %s 缺少可读同步计划，请先 dk import PATH --sync: %v", ErrInvalid, location, e)
		}
		r, err := one.Import(ctx, nil, ImportOptions{Scope: scopeName(key), Sync: true, DryRun: dry, cliImport: true})
		if err != nil {
			return out, err
		}
		out = append(out, SyncResult{location, r})
	}
	return out, nil
}

type CopyInfo struct {
	Owner    string `json:"owner"`
	Location string `json:"location"`
	ID       string `json:"id"`
	Title    string `json:"title"`
	Source   string `json:"source,omitempty"`
}

func (s *Store) Duplicates(ctx context.Context) ([][]CopyInfo, error) {
	notes, e := s.List(ctx, "", false)
	if e != nil {
		return nil, e
	}
	groups := map[string][]CopyInfo{}
	for _, n := range notes {
		digest := hash([]byte(n.Content))
		loc := n.Location()
		if loc == "global" {
			loc = "default"
		}
		groups[digest] = append(groups[digest], CopyInfo{n.Owner, loc, n.ID, n.Title, n.Source})
	}
	out := [][]CopyInfo{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		if len(groups[key]) > 1 {
			out = append(out, groups[key])
		}
	}
	return out, nil
}
