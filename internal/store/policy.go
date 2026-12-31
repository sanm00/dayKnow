package store

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/sanm00/dayKnow/internal/config"
	"github.com/sanm00/dayKnow/internal/search"
)

// Read once per write transaction so a long-running MCP server observes
// policy changes without letting callers choose a policy in their proposal.
func (s *Store) reviewPolicy() (config.Review, error) {
	cfg, err := s.currentConfig()
	return cfg.Review, err
}

func (s *Store) currentConfig() (config.Config, error) {
	raw, err := os.ReadFile(filepath.Join(s.home, "config.yaml"))
	if err != nil {
		return config.Config{}, err
	}
	cfg, err := config.Parse(raw)
	if err != nil {
		return config.Config{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	return cfg, nil
}

func sameProposal(a, b Proposal) bool {
	return a.Owner == b.Owner && a.Title == b.Title && a.Type == b.Type && a.Scope == b.Scope && a.Content == b.Content &&
		a.Task == b.Task && a.Commit == b.Commit && a.ReviewAfter == b.ReviewAfter && a.Pinned == b.Pinned &&
		slices.Equal(a.Tags, b.Tags) && slices.Equal(a.Files, b.Files)
}

func titleKey(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

func tagRisk(p config.Review, tags []string) string {
	for _, tag := range tags {
		for _, required := range p.RequiredTags {
			if strings.EqualFold(strings.TrimPrefix(strings.TrimSpace(tag), "#"), strings.TrimPrefix(strings.TrimSpace(required), "#")) {
				return "required_tag"
			}
		}
	}
	if search.ProtectedTags(tags) {
		return "protected_tag"
	}
	return ""
}
func risk(p config.Review, n Note) string {
	if reason := tagRisk(p, n.Tags); reason != "" {
		return reason
	}
	if p.DetectSensitive && AgentNote(n).Redacted {
		return "sensitive"
	}
	return ""
}

func reviewDecision(p config.Review, n Note, old *Note, conflict bool) string {
	switch p.Mode {
	case "auto":
		return "auto"
	case "smart":
		if reason := risk(p, n); reason != "" {
			return reason
		}
		if old != nil {
			if old.Status == "rejected" {
				return "resubmission"
			}
			if n.Origin != "cli" {
				if reason := risk(p, *old); reason != "" {
					return reason
				}
				if old.Origin != n.Origin || old.ReviewReason == "human_approved" {
					return "maintained_note"
				}
			}
		}
		if p.DetectConflict && conflict {
			return "title_conflict"
		}
		return "low_risk"
	default:
		return "manual"
	}
}

func (s *Store) submitLocked(ctx context.Context, key string, n Note, replace bool, p config.Review, old *Note, conflict bool) (Note, error) {
	n.ReviewMode = p.Mode
	n.ReviewReason = reviewDecision(p, n, old, conflict)
	if n.ReviewReason == "low_risk" && p.DetectConflict {
		n.owner = key
		v := s.validity(ctx, key)
		v.assess(ctx, s, &n, n.ReviewAfter)
		ids, _, e := v.conflicts(ctx, s, n, extractClaims(n, s.scans))
		if e != nil {
			return Note{}, e
		}
		if len(ids) > 0 {
			n.ReviewReason = "fact_conflict"
		}
	}
	saved, err := s.saveDraft(ctx, key, n, replace)
	saved.Action = "created"
	if n.Base != "" {
		saved.Action = "updated"
	}
	if err != nil || (saved.ReviewReason != "auto" && saved.ReviewReason != "low_risk") {
		return saved, err
	}
	if err = s.publishLocked(ctx, saved, p.KeepHistory); err != nil {
		return saved, err
	}
	saved.setStatus("published")
	s.fresh(ctx, &saved)
	return saved, nil
}
