package project

import (
	"context"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var commitID = regexp.MustCompile("^[a-fA-F0-9]{7,64}$")

// Freshness compares committed blobs, ignoring changes in the working tree.
func Freshness(ctx context.Context, dir, date, commit string, files []string) string {
	if date != "" && date <= time.Now().UTC().Format(time.DateOnly) {
		return "due"
	}
	if len(files) == 0 || commit == "" {
		return "current"
	}
	if !commitID.MatchString(commit) {
		return "unknown"
	}
	for _, path := range files {
		if !filepath.IsLocal(path) || filepath.Clean(path) != path {
			return "unknown"
		}
		blob := func(ref string) string {
			cmd := exec.CommandContext(ctx, "git", "rev-parse", "--verify", ref+":"+path)
			cmd.Dir = dir
			b, e := cmd.Output()
			if e != nil {
				return ""
			}
			return strings.TrimSpace(string(b))
		}
		old := blob(commit)
		if old == "" {
			return "unknown"
		}
		if old != blob("HEAD") {
			return "changed"
		}
	}
	return "current"
}
