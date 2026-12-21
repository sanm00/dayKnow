package project

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// A Git hook may export the caller's repository. Resolve the selected directory independently.
func git(ctx context.Context, dir string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	if dir == "" {
		return cmd
	}
	for _, v := range cmd.Environ() {
		k, _, _ := strings.Cut(v, "=")
		switch k {
		case "GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES":
			continue
		}
		cmd.Env = append(cmd.Env, v)
	}
	return cmd
}
func Resolve(ctx context.Context, path string) (string, string, error) {
	if path == "" {
		return "", "", fmt.Errorf("empty project path")
	}
	if strings.HasPrefix(path, "~/") {
		home, e := os.UserHomeDir()
		if e != nil {
			return "", "", e
		}
		path = filepath.Join(home, path[2:])
	}
	abs, e := filepath.Abs(path)
	if e != nil {
		return "", "", e
	}
	out, e := git(ctx, abs, "rev-parse", "--show-toplevel").Output()
	if e != nil {
		return "", "", fmt.Errorf("not a Git worktree: %q", path)
	}
	root, e := filepath.EvalSymlinks(strings.TrimSuffix(string(out), "\n"))
	if e != nil {
		return "", "", e
	}
	key, e := Key(ctx, root)
	if e != nil {
		return "", "", e
	}
	if key == "" {
		return "", "", fmt.Errorf("cannot resolve Git project: %q", path)
	}
	return root, key, nil
}

func Key(ctx context.Context, dir string) (string, error) {
	cmd := git(ctx, dir, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if out, e := cmd.Output(); e == nil {
		p, e := filepath.EvalSymlinks(strings.TrimSuffix(string(out), "\n"))
		if e != nil {
			return "", e
		}
		return fmt.Sprintf("project-%x", sha256.Sum256([]byte(p))), nil
	} else if ctx.Err() != nil {
		return "", ctx.Err()
	} else if _, ok := e.(*exec.ExitError); !ok && !errors.Is(e, exec.ErrNotFound) {
		return "", e
	}

	return "", nil
}
