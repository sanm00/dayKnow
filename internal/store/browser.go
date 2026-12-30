package store

import (
	"os"
	"path/filepath"
	"time"
)

// BrowserStamp covers the current selection only. DayKnow replaces notes and
// approvals atomically, so their parent directories change even on edits.
// Polling never opens note bodies, scans the index or touches remote services.
type BrowserStamp struct {
	Catalog time.Time
	Data    []time.Time
}

func (s *Store) BrowserStamp() BrowserStamp {
	modified := func(path string) time.Time {
		if info, err := os.Stat(path); err == nil {
			return info.ModTime()
		}
		return time.Time{}
	}
	stamp := BrowserStamp{Catalog: modified(filepath.Join(s.home, "spaces.json"))}
	stamp.Data = append(stamp.Data, modified(filepath.Join(s.home, "bindings.json")), modified(filepath.Join(s.home, repositoryFile)))
	for _, key := range s.keys {
		for _, dir := range []string{"notes", "approvals", "drafts", archiveDir} {
			stamp.Data = append(stamp.Data, modified(filepath.Join(s.home, dir, key)))
		}
		stamp.Data = append(stamp.Data, modified(s.decisionPath(key)), modified(filepath.Join(s.home, "sync", key+".json")))
	}
	return stamp
}
