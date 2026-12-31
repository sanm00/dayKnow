package agent

import (
	"context"
	"regexp"
	"sync"

	"github.com/mark3labs/mcp-go/mcp"
	dk "github.com/sanm00/dayKnow"
)

// A stdio connection can serve unrelated tasks. Retain only bounded,
// explicit handles, never the last query, note text, or an implicit task.
type reviewHandle struct {
	dk.ReviewTarget
	space string
}

type reviewCache struct {
	mu    sync.Mutex
	items []reviewHandle
	next  int
}

func (c *reviewCache) remember(ref dk.ReferenceCandidate) {
	c.mu.Lock()
	defer c.mu.Unlock()
	h := reviewHandle{ref.ReviewTarget(), ref.Space}
	if len(c.items) < 256 {
		c.items = append(c.items, h)
		return
	}
	c.items[c.next] = h
	c.next = (c.next + 1) % len(c.items)
}

func (c *reviewCache) lookup(id string) (reviewHandle, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, v := range c.items {
		if v.ReviewID == id {
			return v, true
		}
	}
	return reviewHandle{}, false
}

func (c *reviewCache) submitted(id string, receipt dk.Note) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for i := range c.items {
		if c.items[i].ReviewID == id {
			c.items[i].SubmittedID = receipt.ID
			c.items[i].SubmittedRevision = receipt.Revision
			return
		}
	}
}

func (s *session) reviewForWrite(r request) (reviewHandle, error) {
	h, ok := s.reviews.lookup(r.GetString("review_id", ""))
	if !ok || s.Hub && h.space != r.GetString("space", "") {
		return reviewHandle{}, dk.ErrConflict
	}
	return h, nil
}

func (s *session) checkReview(ctx context.Context, id string) dk.ReviewStatus {
	unknown := dk.ReviewStatus{ReviewID: id, Status: "unavailable"}
	h, ok := s.reviews.lookup(id)
	if !ok {
		return unknown
	}
	c := s.fixed
	if s.Hub {
		var err error
		c, err = s.hub.View(ctx, h.space)
		if err != nil {
			return unknown
		}
	}
	status, err := c.CheckReview(ctx, h.ReviewTarget)
	if err != nil {
		return unknown
	}
	if s.ReadOnly && status.Status == "needs_review" {
		status.Status = "read_only"
	}
	return status
}

var reviewIDPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

func (s *session) registerReviews() {
	s.register("check_task_reviews", "Before finishing, check review_ids of directly relevant historical leads from this connection. Read-only, local, no note bodies. Resolve needs_review or disclose limitations. Never use this as a citation.",
		func(ctx context.Context, r request) (any, error) {
			args := r.GetArguments()
			ids, ok := args["review_ids"].([]any)
			if !ok || len(args) != 1 || len(ids) == 0 || len(ids) > 32 {
				return nil, dk.ErrInvalid
			}
			seen := map[string]bool{}
			result := struct {
				Items       []dk.ReviewStatus `json:"items"`
				NeedsReview int               `json:"needs_review"`
				Unresolved  int               `json:"unresolved"`
			}{}
			for _, raw := range ids {
				id, ok := raw.(string)
				if !ok || !reviewIDPattern.MatchString(id) {
					return nil, dk.ErrInvalid
				}
				if seen[id] {
					continue
				}
				seen[id] = true
				status := s.checkReview(ctx, id)
				if ctx.Err() != nil {
					return nil, ctx.Err()
				}
				if status.Status == "needs_review" {
					result.NeedsReview++
				}
				switch status.Status {
				case "confirmed", "corrected", "current":
				default:
					result.Unresolved++
				}
				result.Items = append(result.Items, status)
			}
			return result, nil
		}, mcp.WithArray("review_ids", mcp.Required(), mcp.WithStringItems()), mcp.WithReadOnlyHintAnnotation(true), mcp.WithOpenWorldHintAnnotation(false))
	if s.ReadOnly {
		return
	}
	s.add("defer_recheck", "Preserve ownership. Record a blocked attempt for an unmasked agent lead in its original space. Use a reason code only. Does not verify, edit, publish or postpone the note.",
		func(ctx context.Context, c *dk.Client, r request) (any, error) {
			h, err := s.reviewForWrite(r)
			if err != nil {
				return nil, err
			}
			return c.DeferRecheck(ctx, h.ReviewTarget, r.GetString("reason", ""))
		}, mcp.WithString("review_id", mcp.Required()), mcp.WithString("reason", mcp.Required(), mcp.Enum("insufficient_evidence", "repository_unavailable", "source_unavailable", "tests_unavailable", "inconclusive")))
}
