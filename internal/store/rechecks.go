package store

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// ReviewTarget contains no query, title or body. Each recall gets a new ID
// so a deferral in one task cannot discharge another task's review.
type ReviewTarget struct {
	Citation
	ReviewID          string
	SubmittedRevision string
	SubmittedID       string
}

type ReviewStatus struct {
	ReviewID string `json:"review_id"`
	Status   string `json:"status"`
	Reason   string `json:"reason,omitempty"`
	At       string `json:"at,omitempty"`
}

// ReviewRecord is local history. Successful reviews live in the approved
// revision itself. Deferrals never change that revision or its eligibility.
type ReviewRecord struct {
	Revision string `json:"revision"`
	At       string `json:"at"`
	Result   string `json:"result"`
	Reason   string `json:"reason"`
	ReviewID string `json:"review_id,omitempty"`
}

const maxDeferrals = 16

func validDeferral(reason string) bool {
	switch reason {
	case "insufficient_evidence", "repository_unavailable", "source_unavailable", "tests_unavailable", "inconclusive":
		return true
	}
	return false
}

func (s *Store) reviewPath(key, id string) string {
	return filepath.Join(s.home, "rechecks", key, id+".json")
}

// Keep optional history separate from decisions. A damaged journal must
// not affect search or make valid notes unavailable.
func (s *Store) deferrals(n Note) ([]ReviewRecord, error) {
	path := s.reviewPath(n.owner, n.ID)
	for dir := filepath.Dir(path); dir != filepath.Clean(s.home); dir = filepath.Dir(dir) {
		fi, err := os.Lstat(dir)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil || !fi.IsDir() {
			return nil, ErrConflict
		}
	}
	fi, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > 16384 {
		return nil, ErrConflict
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var records []ReviewRecord
	if json.Unmarshal(b, &records) != nil || len(records) > maxDeferrals {
		return nil, ErrConflict
	}
	for _, r := range records {
		_, err := time.Parse(time.RFC3339Nano, r.At)
		if err != nil || !validRevision(r.Revision) || !validID.MatchString(r.ReviewID) || r.Result != "deferred" || !validDeferral(r.Reason) {
			return nil, ErrConflict
		}
	}
	return records, nil
}

func (s *Store) reviewNote(ctx context.Context, ref ReviewTarget) (Note, error) {
	if !validID.MatchString(ref.ReviewID) || !validRevision(ref.Revision) || !validID.MatchString(ref.ID) || ref.Source == "" {
		return Note{}, ErrInvalid
	}
	n, err := s.AgentView().Get(ctx, ref.ID, "")
	if err != nil {
		return Note{}, err
	}
	if n.Scope == "personal" || n.Owner != ref.Owner || n.Location() != ref.Source {
		return Note{}, ErrConflict
	}
	return n, nil
}

// DeferRecheck records only a fixed reason code, never free text or task data.
func (s *Store) DeferRecheck(ctx context.Context, ref ReviewTarget, reason string) (ReviewStatus, error) {
	out := ReviewStatus{ReviewID: ref.ReviewID, Status: "deferred", Reason: reason}
	if !validDeferral(reason) || len(s.keys) != 1 || ref.SubmittedRevision != "" {
		return ReviewStatus{}, ErrInvalid
	}
	view := *s
	view.catalogOnly = true
	err := view.mutate(ctx, func() error {
		n, err := s.reviewNote(ctx, ref)
		if err != nil {
			return err
		}
		if n.Revision != ref.Revision || !n.referenceEligible() {
			return ErrConflict
		}
		if n.Owner != OwnerAgent || n.reviewAction() == "sync_source" {
			return ErrInvalid
		}
		if n.Redacted {
			return ErrRedacted
		}
		records, err := s.deferrals(n)
		if err != nil {
			return err
		}
		for _, r := range records {
			if r.ReviewID == ref.ReviewID {
				if r.Revision != n.Revision || r.Reason != reason {
					return ErrConflict
				}
				out.At = r.At
				return nil
			}
		}
		out.At = time.Now().UTC().Format(time.RFC3339Nano)
		records = append(records, ReviewRecord{Revision: n.Revision, At: out.At, Result: out.Status, Reason: reason, ReviewID: ref.ReviewID})
		return saveJSON(s.reviewPath(n.owner, n.ID), records[max(0, len(records)-maxDeferrals):])
	})
	if err != nil {
		return ReviewStatus{}, err
	}
	return out, nil
}

// CheckReview never certifies a citation. Re-read the selected source and
// distinguish an actual, still-current recheck from an unrelated revision.
func (s *Store) CheckReview(ctx context.Context, ref ReviewTarget) (ReviewStatus, error) {
	out := ReviewStatus{ReviewID: ref.ReviewID}
	n, err := s.reviewNote(ctx, ref)
	if err != nil {
		return ReviewStatus{}, err
	}
	if ref.SubmittedID != "" && ref.SubmittedID != ref.ID {
		out.Status = "revision_changed"
		if n.Revision != ref.Revision || !validRevision(ref.SubmittedRevision) || !validID.MatchString(ref.SubmittedID) {
			return out, nil
		}
		// Match the exact child receipt in the source space. A different
		// task's draft or another revision cannot complete this review.
		child, err := s.load(n.owner, ref.SubmittedID, false)
		if errors.Is(err, os.ErrNotExist) {
			child, err = s.load(n.owner, ref.SubmittedID, true)
		}
		if errors.Is(err, os.ErrNotExist) {
			return out, nil
		}
		if err != nil {
			return ReviewStatus{}, err
		}
		if child.Revision != ref.SubmittedRevision || child.VersionOf != ref.ID || child.VersionOfRevision != ref.Revision || child.Owner != OwnerAgent || child.RecheckResult != "corrected" {
			return out, nil
		}
		switch child.Status {
		case "draft":
			out.Status = "pending_review"
		case "published":
			s.fresh(ctx, &child)
			out.Status, out.At = child.RecheckResult, child.Updated
			if child.Freshness != "current" {
				out.Status = "still_stale"
			}
		}
		return out, nil
	}
	switch {
	case n.Revision != ref.Revision:
		out.Status = "revision_changed"
		if n.Base == ref.Revision && ref.SubmittedRevision == n.Revision && (n.RecheckResult == "confirmed" || n.RecheckResult == "corrected") {
			out.Status, out.At = n.RecheckResult, n.Updated
			if n.Freshness != "current" {
				out.Status = "still_stale"
			}
		}
	case n.Freshness == "current":
		out.Status = "current"
	case !n.referenceEligible():
		out.Status = "blocked"
	case n.reviewAction() != "verify_evidence":
		out.Status = n.reviewAction()
	case ref.SubmittedRevision != "":
		// Only acknowledge a draft matching the caller's own exact receipt.
		out.Status = "revision_changed"
		d, err := s.load(n.owner, n.ID, true)
		if err == nil && d.Base == n.Revision && d.Revision == ref.SubmittedRevision && d.RecheckResult != "" && d.Status == "draft" {
			out.Status = "pending_review"
		}
	default:
		out.Status = "needs_review"
		records, err := s.deferrals(n)
		if err != nil {
			return ReviewStatus{}, err
		}
		for _, r := range records {
			if r.ReviewID == ref.ReviewID && r.Revision == ref.Revision {
				out.Status, out.At, out.Reason = r.Result, r.At, r.Reason
				break
			}
		}
	}
	return out, nil
}

// ReviewHistory is for local CLI use only. Do not expose free-text
// verification evidence over MCP or include it in retrieval indexes.
func (s *Store) ReviewHistory(ctx context.Context, id, scope string) ([]ReviewRecord, error) {
	n, err := s.Get(ctx, id, scope)
	if err != nil {
		return nil, err
	}
	records, err := s.deferrals(n)
	if err != nil {
		return nil, err
	}
	history, err := s.History(ctx, id, scope)
	if err != nil {
		return nil, err
	}
	for _, rev := range append(history, n) {
		if rev.RecheckReason != "" {
			result := rev.RecheckResult
			if result == "" {
				result = "rechecked"
			}
			records = append(records, ReviewRecord{Revision: rev.Revision, At: rev.Updated, Result: result, Reason: rev.RecheckReason})
		}
	}
	if n.VerificationSource == "local" {
		records = append(records, ReviewRecord{Revision: n.Revision, At: n.VerifiedAt, Result: "manual", Reason: n.VerificationReason})
	}
	slices.SortStableFunc(records, func(a, b ReviewRecord) int {
		left, _ := time.Parse(time.RFC3339Nano, a.At)
		right, _ := time.Parse(time.RFC3339Nano, b.At)
		return right.Compare(left)
	})
	if records == nil {
		records = []ReviewRecord{}
	}
	return records, nil
}
