// Package devflow demonstrates a local task adapter with no workflow dependencies.
package devflow

import (
	"context"
	dk "github.com/sanm00/dayKnow"
)

func References(ctx context.Context, repo, task string, files []string) (dk.ContextResult, error) {
	client, e := dk.Open(ctx, dk.Options{WorkDir: repo})
	if e != nil {
		return dk.ContextResult{}, e
	}
	defer client.Close()
	return client.BuildContext(ctx, dk.ContextOptions{Task: task, Files: files, Tokens: 1000, Budget: 4000})
}
