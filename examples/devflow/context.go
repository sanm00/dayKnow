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

// SpaceReferences assembles a task brief using only explicitly selected sources.
func SpaceReferences(ctx context.Context, home string, spaces []string, includeGlobal bool, task string, files []string) (dk.ContextResult, error) {
	if len(spaces) == 0 && !includeGlobal {
		return dk.ContextResult{}, dk.ErrInvalid
	}
	client, e := dk.Open(ctx, dk.Options{Home: home, Spaces: spaces, IncludeGlobal: includeGlobal})
	if e != nil {
		return dk.ContextResult{}, e
	}
	defer client.Close()
	return client.BuildContext(ctx, dk.ContextOptions{Task: task, Files: files, Tokens: 1000, Budget: 4000})
}
