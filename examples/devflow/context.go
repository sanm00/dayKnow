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
	client, e := dk.Open(ctx, dk.Options{Home: home, Spaces: spaces, IncludeDefault: includeGlobal})
	if e != nil {
		return dk.ContextResult{}, e
	}
	defer client.Close()
	return client.BuildContext(ctx, dk.ContextOptions{Task: task, Files: files, Tokens: 1000, Budget: 4000})
}

// ApprovedReferences permits external processing of task, never the file hints.
// Only independently authorized snippets may be sent for optional reranking.
func ApprovedReferences(ctx context.Context, home string, spaces []string, task string, files []string, rerank bool) (dk.ContextResult, error) {
	if len(spaces) == 0 {
		return dk.ContextResult{}, dk.ErrInvalid
	}
	c, e := dk.Open(ctx, dk.Options{Home: home, Spaces: spaces})
	if e != nil {
		return dk.ContextResult{}, e
	}
	defer c.Close()
	return c.BuildContext(ctx, dk.ContextOptions{Task: task, Files: files, Hybrid: true, Rerank: rerank, Tokens: 1000, Budget: 4000})
}

// PolicyReferences applies the library preference within the caller's explicit
// permissions for this task. Reject mismatches before any remote operation.
func PolicyReferences(ctx context.Context, home string, spaces []string, task string, files []string, allowHybrid, allowRerank bool) (dk.ContextResult, error) {
	if len(spaces) == 0 || allowRerank && !allowHybrid {
		return dk.ContextResult{}, dk.ErrInvalid
	}
	client, err := dk.Open(ctx, dk.Options{Home: home, Spaces: spaces})
	if err != nil {
		return dk.ContextResult{}, err
	}
	defer client.Close()
	if client.AgentRetrieval() == "smart" {
		policy := dk.SmartPolicy{AllowHybrid: allowHybrid, AllowRerank: allowRerank}
		return client.BuildContext(ctx, dk.ContextOptions{Task: task, Files: files, Smart: &policy, Tokens: 1000, Budget: 4000})
	}
	hybrid, rank := client.AgentModes()
	if hybrid && !allowHybrid || rank && !allowRerank {
		return dk.ContextResult{}, dk.ErrInvalid
	}
	return client.BuildContext(ctx, dk.ContextOptions{Task: task, Files: files, UsePolicy: true, Tokens: 1000, Budget: 4000})
}
