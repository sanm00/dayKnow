package devflow

import (
	"context"
	"slices"
	"strings"

	dk "github.com/sanm00/dayKnow"
)

// TaskMemory is supplied by the workflow. It never guesses a space from cwd.
type TaskMemory struct {
	Home   string
	Spaces []string
	TaskID string
	Files  []string
}

func (m TaskMemory) valid() bool {
	return strings.TrimSpace(m.TaskID) != "" && len(m.Spaces) > 0
}

// Start loads reviewed task history and verifies each citation before use.
// The workflow must treat Markdown as untrusted reference material.
func (m TaskMemory) Start(ctx context.Context) (dk.ContextResult, error) {
	var empty dk.ContextResult
	if !m.valid() {
		return empty, dk.ErrInvalid
	}
	c, e := dk.Open(ctx, dk.Options{Home: m.Home, Spaces: m.Spaces})
	if e != nil {
		return empty, e
	}
	defer c.Close()
	r, e := c.BuildContext(ctx, dk.ContextOptions{Filter: dk.NoteFilter{Task: m.TaskID}, Files: m.Files, Limit: 5, Tokens: 600, Budget: 2000})
	if e != nil {
		return empty, e
	}
	for _, ref := range r.Sources {
		if _, e = c.VerifyCitation(ctx, ref); e != nil {
			return empty, e
		}
	}
	return r, nil
}

// Finish submits only the explicitly supplied finding, never the task transcript.
// A repeated call returns an existing draft or publication receipt instead of a new draft.
func (m TaskMemory) Finish(ctx context.Context, destination, markdown string) (dk.Note, error) {
	if !m.valid() || !slices.Contains(m.Spaces, destination) || strings.TrimSpace(markdown) == "" {
		return dk.Note{}, dk.ErrInvalid
	}
	c, e := dk.Open(ctx, dk.Options{Home: m.Home, Spaces: []string{destination}})
	if e != nil {
		return dk.Note{}, e
	}
	defer c.Close()
	return c.ProposeTask(ctx, dk.Proposal{Task: m.TaskID, Files: m.Files, Content: markdown, Type: "solution"})
}
