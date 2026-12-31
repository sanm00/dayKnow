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
// Supply a fresh assessment for each finding. A skipped result has no ID.
// Retrying an accepted finding reuses the original receipt.
func (m TaskMemory) Finish(ctx context.Context, destination, markdown string, value *dk.ValueAssessment) (dk.Note, error) {
	if !m.valid() || !slices.Contains(m.Spaces, destination) || strings.TrimSpace(markdown) == "" {
		return dk.Note{}, dk.ErrInvalid
	}
	c, e := dk.Open(ctx, dk.Options{Home: m.Home, Spaces: []string{destination}})
	if e != nil {
		return dk.Note{}, e
	}
	defer c.Close()
	return c.ProposeTask(ctx, dk.Proposal{Owner: "agent", ValueAssessment: value, Task: m.TaskID, Files: m.Files, Content: markdown, Type: "solution"})
}

// FinishWithReviews checks only the leads selected by this task. Pass an
// empty destination and body to finish without submitting a new finding.
// An unavailable review never suppresses an independent submission.
func (m TaskMemory) FinishWithReviews(ctx context.Context, refs []dk.ReviewTarget, destination, markdown string, value *dk.ValueAssessment) (dk.Note, []dk.ReviewStatus, error) {
	if !m.valid() {
		return dk.Note{}, nil, dk.ErrInvalid
	}
	var statuses []dk.ReviewStatus
	if len(refs) != 0 {
		c, err := dk.Open(ctx, dk.Options{Home: m.Home, Spaces: m.Spaces})
		if err == nil {
			defer c.Close()
		}
		for _, ref := range refs {
			status := dk.ReviewStatus{ReviewID: ref.ReviewID, Status: "unavailable"}
			if err == nil {
				if checked, e := c.CheckReview(ctx, ref); e == nil {
					status = checked
				}
			}
			statuses = append(statuses, status)
		}
	}
	if destination == "" && markdown == "" {
		return dk.Note{}, statuses, ctx.Err()
	}
	n, err := m.Finish(ctx, destination, markdown, value)
	return n, statuses, err
}
