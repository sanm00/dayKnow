package project

import (
	"context"
	"path/filepath"
	"regexp"
	"strings"
)

var commitID = regexp.MustCompile("^[a-fA-F0-9]{7,64}$")

func ValidCommit(commit string) bool { return commitID.MatchString(commit) }

func ValidFile(path string) bool {
	return filepath.IsLocal(path) && filepath.Clean(path) == path && path != "." && !strings.ContainsRune(path, 0)
}

// Snapshot resolves HEAD once per repository and read. Never retain it across
// requests, particularly when verifying a previously returned citation.
type Snapshot struct {
	refs map[string]string
}

func (s *Snapshot) Compare(ctx context.Context, dir, commit string, files []string) (applicability, reason string) {
	if len(files) == 0 || commit == "" {
		return "general", ""
	}
	if !ValidCommit(commit) {
		return "unknown", "invalid_commit"
	}
	for _, path := range files {
		if !ValidFile(path) {
			return "unknown", "invalid_file_path"
		}
	}
	if dir == "" {
		return "unknown", "repository_unavailable"
	}
	if s.refs == nil {
		s.refs = make(map[string]string)
	}
	resolve := func(ref string) string {
		key := dir + "\x00" + ref
		if result, ok := s.refs[key]; ok {
			return result
		}
		cmd := git(ctx, dir, "rev-parse", "--verify", ref)
		// A partial clone must not fetch objects for a local memory check.
		cmd.Env = append(cmd.Env, "GIT_NO_LAZY_FETCH=1")
		b, err := cmd.Output()
		if err != nil {
			return ""
		}
		s.refs[key] = strings.TrimSpace(string(b))
		return s.refs[key]
	}
	head := resolve("HEAD^{commit}")
	if head == "" {
		return "unknown", "head_unavailable"
	}
	base := resolve(commit + "^{commit}")
	if base == "" {
		return "unknown", "commit_unavailable"
	}
	for _, path := range files {
		old := resolve(base + ":" + path)
		if old == "" {
			return "unknown", "baseline_file_unavailable"
		}
		if base != head && old != resolve(head+":"+path) {
			return "changed", "file_changed"
		}
	}
	if base == head {
		return "exact", ""
	}
	return "compatible", ""
}
