package project

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
)

func Key(ctx context.Context, dir string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", "rev-parse", "--path-format=absolute", "--git-common-dir")
	cmd.Dir = dir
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
