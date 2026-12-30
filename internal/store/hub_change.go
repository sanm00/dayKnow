package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// SpaceChange returns the new selector and revision, including on archive.
type SpaceChange struct {
	HubSpace
	Action   string `json:"action"`
	Previous string `json:"previous,omitempty"`
}

func newHubName(name string) bool {
	return name != "common" && named(name) && !isSpaceAlias(name) && hubSelector(name) == name && !strings.ContainsAny(name, "\\:") && len(name) <= 255
}

func (s *Store) ChangeHubSpace(ctx context.Context, action, space, revision, next string) (SpaceChange, error) {
	var change SpaceChange
	if (action == "rename" && !newHubName(next)) || (action != "rename" && next != "") {
		return change, ErrInvalid
	}
	name, op := space, action
	switch action {
	case "create":
		if !newHubName(name) || revision != "" {
			return change, ErrInvalid
		}
	case "rename", "archive", "restore":
		name = strings.TrimPrefix(space, "space=")
		if !named(name) || hubSelector(name) != space || revision == "" {
			return change, ErrInvalid
		}
		if action == "archive" {
			op = "rm" // CLI spelling for reversible archive
		}
		if action == "rename" {
			change.Previous = space
		}
	default:
		return change, ErrInvalid
	}
	change.Revision, change.Action = revision, action
	if err := s.changeSpace(ctx, op, name, next, &change); err != nil {
		return SpaceChange{}, err
	}
	return change, nil
}

// A lost catalog must not let create_space adopt old notes or outbound grants.
func (s *Store) checkUnusedOwner(key string) error {
	for _, dir := range []string{"notes", "drafts", "approvals", "deleting", archiveDir, "grants", "imports", "sync", "rechecks", "history"} {
		_, err := os.Lstat(filepath.Join(s.home, dir, key))
		if err == nil {
			return fmt.Errorf("%w: unregistered data requires CLI review", ErrConflict)
		}
		if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

// Record the intent durably before replacing spaces.json, then its outcome.
// A lone pending record means inspect the catalog before retrying.
func (s *Store) saveHubChange(c catalog, change *SpaceChange) error {
	path := filepath.Join(s.home, "space-audit.jsonl")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Nlink != 1 || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return fmt.Errorf("%w: unsafe space audit file", ErrInvalid)
	}
	record := func(status string) error {
		line := struct {
			*SpaceChange
			Time   string `json:"time"`
			Status string `json:"status"`
		}{change, time.Now().UTC().Format(time.RFC3339Nano), status}
		if err := json.NewEncoder(f).Encode(line); err != nil {
			return err
		}
		return f.Sync()
	}
	if err := record("pending"); err != nil {
		return err
	}
	if err := s.saveCatalog(c); err != nil {
		return errors.Join(err, record("failed"))
	}
	if err := record("committed"); err != nil {
		return fmt.Errorf("space changed but audit incomplete, refresh list_spaces: %w", err)
	}
	return nil
}
