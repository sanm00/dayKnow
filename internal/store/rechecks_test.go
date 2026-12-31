package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func reviewFixture(t *testing.T, s *Store) (Note, ReviewTarget) {
	t.Helper()
	n, e := s.ProposeAgent(t.Context(), Proposal{ValueAssessment: fixtureAssessment(), Owner: OwnerAgent, Content: "# Transfer fixture\nOld implementation", ReviewAfter: "2000-01-01"})
	must(t, e)
	ref := ReviewTarget{Citation: Citation{Owner: n.Owner, ID: n.ID, Source: n.Location(), Revision: n.Revision}, ReviewID: strings.Repeat("a", 32)}
	return n, ref
}

func TestReviewJournalIsolation(t *testing.T) {
	ctx := t.Context()
	s := policyLibrary(t)
	n, ref := reviewFixture(t, s)
	check := func(target ReviewTarget, want string) {
		t.Helper()
		r, e := s.CheckReview(ctx, target)
		must(t, e)
		if r.Status != want {
			t.Fatal(r, want)
		}
	}
	check(ref, "needs_review")
	path := s.reviewPath(n.owner, n.ID)
	if _, e := os.Stat(path); !os.IsNotExist(e) {
		t.Fatal("read wrote deferral history", e)
	}
	other := ref
	other.ReviewID = strings.Repeat("b", 32)
	if _, e := s.DeferRecheck(ctx, ref, "private text"); !errors.Is(e, ErrInvalid) {
		t.Fatal(e)
	}
	invalid := ref
	invalid.Source = "space=another"
	if _, e := s.DeferRecheck(ctx, invalid, "inconclusive"); !errors.Is(e, ErrConflict) {
		t.Fatal(e)
	}
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			if _, e := s.DeferRecheck(ctx, ref, "inconclusive"); e != nil {
				t.Error(e)
			}
		})
	}
	wg.Wait()
	check(ref, "deferred")
	check(other, "needs_review")
	records, e := s.ReviewHistory(ctx, n.ID, "")
	must(t, e)
	if len(records) != 1 || records[0].At == "" {
		t.Fatal(records)
	}
	unchanged, e := s.Get(ctx, n.ID, "")
	must(t, e)
	if unchanged.Revision != n.Revision || unchanged.Freshness != "due" || unchanged.VerifiedAt != "" || unchanged.ReviewAfter != n.ReviewAfter {
		t.Fatal(unchanged)
	}
	for i := range maxDeferrals + 3 {
		target := ref
		target.ReviewID = fmt.Sprintf("%032x", i)
		_, e = s.DeferRecheck(ctx, target, "tests_unavailable")
		must(t, e)
	}
	records, e = s.ReviewHistory(ctx, n.ID, "")
	must(t, e)
	if len(records) != maxDeferrals {
		t.Fatal(len(records))
	}
	check(ref, "needs_review")
	updated, e := s.RecheckAgent(ctx, n.ID, n.Revision, "# Transfer fixture\nNew implementation", Recheck{ReviewAfter: "2099-01-01", Reason: "local evidence"})
	must(t, e)
	ref.SubmittedRevision = updated.Revision
	check(ref, "corrected")
	check(other, "revision_changed")
	if _, e = s.DeferRecheck(ctx, other, "inconclusive"); !errors.Is(e, ErrConflict) {
		t.Fatal(e)
	}
	if a, e := s.AgentView().Get(ctx, n.ID, ""); e != nil || a.RecheckReason != "" || a.VerificationReason != "" {
		t.Fatal(a, e)
	}
	updated.Content += "\nNew change"
	next, e := s.ReviseAgent(ctx, n.ID, updated.Revision, updated.Proposal)
	must(t, e)
	if next.RecheckResult != "" || next.VerifiedAt != "" {
		t.Fatal(next)
	}
	check(ref, "revision_changed")
	records, e = s.ReviewHistory(ctx, n.ID, "")
	must(t, e)
	if len(records) != maxDeferrals+1 || records[0].Result != "corrected" || records[0].Reason != "local evidence" {
		t.Fatal(records)
	}
}

func TestReviewJournalLifecycle(t *testing.T) {
	ctx := t.Context()
	s := policyLibrary(t)
	n, ref := reviewFixture(t, s)
	_, err := s.DeferRecheck(ctx, ref, "tests_unavailable")
	must(t, err)
	dir := t.TempDir()
	backup, restored := filepath.Join(dir, "backup"), filepath.Join(dir, "restored")
	must(t, s.Backup(ctx, backup))
	must(t, Restore(ctx, backup, restored))
	c, err := Open(ctx, Options{Home: restored, Spaces: []string{"policy"}}, false)
	must(t, err)
	defer c.Close()
	h, err := c.ReviewHistory(ctx, n.ID, "")
	must(t, err)
	if len(h) != 1 || h[0].Reason != "tests_unavailable" {
		t.Fatal(h)
	}
	must(t, s.Move(ctx, n.ID, "", n.Revision, false))
	if _, err = s.CheckReview(ctx, ref); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	preview, err := s.PreviewDelete(ctx, n.ID)
	must(t, err)
	must(t, s.DeleteArchived(ctx, preview))
	if _, err = os.Stat(s.reviewPath(n.owner, n.ID)); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

func TestReviewJournalFailureDoesNotChangeRecall(t *testing.T) {
	ctx := t.Context()
	s := policyLibrary(t)
	n, ref := reviewFixture(t, s)
	path := s.reviewPath(n.owner, n.ID)
	must(t, writeNew(path, []byte("broken")))
	if _, err := s.DeferRecheck(ctx, ref, "inconclusive"); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	if _, err := s.CheckReview(ctx, ref); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	c, err := s.AgentView().BuildContext(ctx, ContextOptions{Task: "Transfer"})
	must(t, err)
	if len(c.ReferenceCandidates) != 1 || len(c.Sources) > 0 {
		t.Fatal(c)
	}
	reviewed, err := s.RecheckAgent(ctx, n.ID, n.Revision, n.Content, Recheck{Reason: "verified", ReviewAfter: "2099-01-01"})
	must(t, err)
	if reviewed.Freshness != "current" || reviewed.RecheckResult != "confirmed" || reviewed.VerificationSource != "agent" {
		t.Fatal(reviewed)
	}
}

func TestReviewReceiptAndLocalVerification(t *testing.T) {
	ctx := t.Context()
	s := policyLibrary(t)
	n, ref := reviewFixture(t, s)
	must(t, s.UpdateConfig(ctx, "review.mode", "manual"))
	draft, err := s.RecheckAgent(ctx, n.ID, n.Revision, n.Content, Recheck{Reason: "code inspected", ReviewAfter: "2099-01-01"})
	must(t, err)
	ref.SubmittedRevision = draft.Revision
	check := func(want string) {
		t.Helper()
		status, err := s.CheckReview(ctx, ref)
		must(t, err)
		if status.Status != want {
			t.Fatal(status, want)
		}
	}
	check("pending_review")
	must(t, s.Approve(ctx, draft))
	check("confirmed")
	must(t, s.Verify(ctx, draft, "2099-02-01", "local check"))
	got, err := s.AgentView().Get(ctx, n.ID, "")
	must(t, err)
	if got.VerificationSource != "local" || got.VerificationReason != "" || got.RecheckReason != "" {
		t.Fatal(got)
	}
	history, err := s.ReviewHistory(ctx, n.ID, "")
	must(t, err)
	if len(history) != 2 || history[0].Result != "manual" || history[1].Result != "confirmed" || history[1].At != draft.Updated {
		t.Fatal(history)
	}
}

func TestReviewReceiptWithUnavailableEvidence(t *testing.T) {
	ctx := t.Context()
	s := policyLibrary(t)
	n, ref := reviewFixture(t, s)
	updated, err := s.RecheckAgent(ctx, n.ID, n.Revision, n.Content, Recheck{
		Reason: "checked text", ReviewAfter: "2099-01-01",
		Commit: strings.Repeat("1", 40), Files: []string{"test.go"},
	})
	must(t, err)
	ref.SubmittedRevision = updated.Revision
	status, err := s.CheckReview(ctx, ref)
	must(t, err)
	if status.Status != "still_stale" {
		t.Fatal(status, updated.Freshness, updated.Status)
	}
}
