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

// Evidence compares committed blobs, ignoring changes in the working tree.
// A missing repository is different from evidence that the file changed.
func Evidence(ctx context.Context, dir, commit string, files []string) (state, reason string) {
	if len(files) == 0 || commit == "" {
		return "none", ""
	}
	if !ValidCommit(commit) {
		return "unavailable", "invalid_commit"
	}
	for _, path := range files {
		if !ValidFile(path) {
			return "unavailable", "invalid_file_path"
		}
	}
	if dir == "" {
		return "unavailable", "repository_unavailable"
	}
	resolve := func(ref string) string {
		cmd := git(ctx, dir, "rev-parse", "--verify", ref)
		// A partial clone must not fetch objects for a local memory check.
		cmd.Env = append(cmd.Env, "GIT_NO_LAZY_FETCH=1")
		b, err := cmd.Output()
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(b))
	}
	head := resolve("HEAD^{commit}")
	if head == "" {
		return "unavailable", "head_unavailable"
	}
	base := resolve(commit + "^{commit}")
	if base == "" {
		return "unavailable", "commit_unavailable"
	}
	for _, path := range files {
		old := resolve(base + ":" + path)
		if old == "" {
			return "unavailable", "baseline_file_unavailable"
		}
		if base != head && old != resolve(head+":"+path) {
			return "changed", "file_changed"
		}
	}
	return "verified", ""
}
