package store

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestHistoricalReferences(t *testing.T) {
	ctx := t.Context()
	s := policyLibrary(t)
	add := func(p Proposal) Note {
		n, err := s.ProposeAgent(ctx, p)
		must(t, err)
		if n.Status != "published" {
			t.Fatal(n)
		}
		return n
	}
	live := add(Proposal{ValueAssessment: fixtureAssessment(), Content: "# Ledger live\nCurrent ledger", Owner: OwnerAgent})
	old := add(Proposal{ValueAssessment: fixtureAssessment(), Content: "# Ledger history\nA previous accounting method", Owner: OwnerAgent, ReviewAfter: "2000-01-01", Files: []string{"ledger.go"}, Task: "legacy"})
	add(Proposal{Content: "# Ledger other\nOther notes", Owner: OwnerUser, ReviewAfter: "2000-01-01"})
	add(Proposal{ValueAssessment: fixtureAssessment(), Content: "# Unrelated\nOther material", Owner: OwnerAgent, ReviewAfter: "2000-01-01", Pinned: true})
	load := func(o ContextOptions) ContextResult {
		c, err := s.AgentView().BuildContext(ctx, o)
		must(t, err)
		return c
	}
	o := ContextOptions{Task: "Ledger", Filter: NoteFilter{Owner: OwnerAgent}, Limit: 1}
	got := load(o)
	if len(got.Sources) != 1 || got.Sources[0].ID != live.ID || strings.Contains(got.Markdown, "history") || got.Excluded["due"] != 2 || len(got.ReferenceCandidates) != 1 {
		t.Fatal(got)
	}
	ref := got.ReferenceCandidates[0]
	if ref.ID != old.ID || ref.Revision != old.Revision || ref.Source != "space=policy" || !ref.RequiresVerification || got.ReferenceTokens > 160 || got.ReferenceTokens == 0 {
		t.Fatal(got)
	}
	o.Filter.CurrentOnly = true
	strict := load(o)
	if len(strict.ReferenceCandidates) != 0 || strict.Markdown != got.Markdown || strict.EstimatedTokens != got.EstimatedTokens {
		t.Fatal(strict)
	}
	for _, q := range []ContextOptions{{}, {Task: "nomatchxyz"}, {Filter: NoteFilter{Task: "other"}}, {Task: "Ledger", Filter: NoteFilter{Tags: []string{"no"}}}} {
		if c := load(q); len(c.ReferenceCandidates) != 0 {
			t.Fatal(c)
		}
	}
	for _, q := range []ContextOptions{{Files: []string{"ledger.go"}}, {Filter: NoteFilter{Task: "legacy"}}, {Task: "Ledger", Files: []string{"ledger.go"}, Tokens: 12, Budget: 12}} {
		c := load(q)
		if len(c.ReferenceCandidates) == 0 || c.ReferenceCandidates[0].ID != old.ID || q.Tokens != 0 && c.ReferenceTokens > q.Tokens {
			t.Fatal(c)
		}
	}
	must(t, s.Replace(ctx, old, live, false))
	if c := load(ContextOptions{Files: []string{"ledger.go"}}); len(c.ReferenceCandidates) != 0 || c.Excluded["superseded"] != 1 {
		t.Fatal(c)
	}
}

func TestReferenceSafety(t *testing.T) {
	ctx := t.Context()
	s := library(t, t.TempDir(), "policy")
	n := publish(t, s, Proposal{Content: "# Legacy\npassword: syntheticPassword", Owner: OwnerAgent, ReviewAfter: "2000-01-01"})
	check := func() ContextResult {
		c, err := s.AgentView().BuildContext(ctx, ContextOptions{Task: "Legacy"})
		must(t, err)
		return c
	}
	got := check()
	raw, err := json.Marshal(got)
	must(t, err)
	if !got.Redacted || len(got.ReferenceCandidates) != 1 || strings.Contains(string(raw), "syntheticPassword") {
		t.Fatal(string(raw))
	}
	ref := got.ReferenceCandidates[0].ReviewTarget()
	ref.ReviewID = strings.Repeat("a", 32)
	status, err := s.CheckReview(ctx, ref)
	must(t, err)
	if status.Status != "manual_only" {
		t.Fatal(status)
	}
	if _, err = s.DeferRecheck(ctx, ref, "inconclusive"); !errors.Is(err, ErrRedacted) {
		t.Fatal(err)
	}
	_, err = s.RecheckAgent(ctx, n.ID, n.Revision, n.Content, Recheck{Reason: "checked", ReviewAfter: "2099-01-01"})
	if !errors.Is(err, ErrRedacted) {
		t.Fatal(err)
	}
	must(t, write(s.decisionPath(n.owner), []byte("bad"), true))
	if c := check(); len(c.ReferenceCandidates) != 0 || c.Excluded["unknown"] != 1 {
		t.Fatal(c)
	}
	for _, issue := range []string{"missing", "superseded", "conflict", "unexpected"} {
		if (Note{Status: "published", Issues: []string{"due", issue}}).referenceEligible() {
			t.Fatal(issue)
		}
	}
}

func TestBoundRepositoryRecheck(t *testing.T) {
	ctx := t.Context()
	s := policyLibrary(t)
	repo := t.TempDir()
	t.Chdir(repo)
	git := func(args ...string) string {
		t.Helper()
		data, err := exec.Command("git", args...).CombinedOutput()
		if err != nil {
			t.Fatal(err, string(data))
		}
		return strings.TrimSpace(string(data))
	}
	git("init", "-q")
	commit := func(contents string) string {
		must(t, os.WriteFile(filepath.Join(repo, "rules.go"), []byte(contents), 0600))
		git("add", "rules.go")
		git("-c", "user.name=Fixture", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false", "commit", "-qm", "fixture")
		return git("rev-parse", "HEAD")
	}
	first := commit("first")
	n, err := s.ProposeAgent(ctx, Proposal{ValueAssessment: fixtureAssessment(), Content: "# Evidence\nCheck the rule", Owner: OwnerAgent, Files: []string{"rules.go"}, Commit: first})
	must(t, err)
	if n.EvidenceReason != "repository_unavailable" {
		t.Fatal(n)
	}
	view, err := s.HubView(ctx, "")
	must(t, err)
	read := func() Note {
		got, err := view.Get(ctx, n.ID, "")
		must(t, err)
		return got
	}
	load := func() ContextResult {
		c, err := view.AgentView().BuildContext(ctx, ContextOptions{Task: "Evidence"})
		must(t, err)
		return c
	}
	if c := load(); len(c.ReferenceCandidates) != 1 || len(c.Sources) != 0 {
		t.Fatal(c)
	}
	must(t, s.Bind(ctx, repo, "policy"))
	if a := read(); a.Freshness != "current" || a.EvidenceState != "verified" {
		t.Fatal(a)
	}
	head := commit("second")
	if a := read(); a.Freshness != "changed" || a.EvidenceReason != "file_changed" {
		t.Fatal(a)
	}
	if c := load(); len(c.ReferenceCandidates) != 1 || len(c.Sources) != 0 {
		t.Fatal(c)
	}
	must(t, s.Verify(ctx, n, "2099-01-01", "date only"))
	if read().Freshness != "changed" {
		t.Fatal(read())
	}
	r := Recheck{Reason: "checked latest implementation", ReviewAfter: "2099-06-01", Commit: head}
	next, err := s.RecheckAgent(ctx, n.ID, n.Revision, n.Content, r)
	must(t, err)
	if next.Status != "published" || next.ID != n.ID || next.Base != n.Revision || next.Revision == n.Revision {
		t.Fatal(next)
	}
	if a := read(); a.Freshness != "current" || a.Commit != head || a.VerificationReason != r.Reason || a.VerifiedAt == "" || !slices.Equal(a.Files, n.Files) {
		t.Fatal(a)
	}
	if c := load(); len(c.ReferenceCandidates) != 0 || len(c.Sources) != 1 || c.Sources[0].Revision != next.Revision {
		t.Fatal(c)
	}
	if _, err = s.RecheckAgent(ctx, n.ID, n.Revision, "overwrite", r); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	must(t, s.Bind(ctx, repo, ""))
	if a := read(); a.EvidenceReason != "repository_unavailable" {
		t.Fatal(a)
	}
}

func TestRecheckReviewPolicy(t *testing.T) {
	ctx := t.Context()
	s := policyLibrary(t)
	n, err := s.ProposeAgent(ctx, Proposal{ValueAssessment: fixtureAssessment(), Owner: OwnerAgent, Content: "# Scheduled\nOld text", ReviewAfter: "2001-01-01"})
	must(t, err)
	for _, bad := range []Recheck{{Reason: "checked"}, {ReviewAfter: "2099-01-01"}, {Reason: "checked", ReviewAfter: "2000-01-01"}, {Reason: "checked", ReviewAfter: "2099-01-01", Files: []string{"../bad"}}} {
		if _, err = s.RecheckAgent(ctx, n.ID, n.Revision, n.Content, bad); !errors.Is(err, ErrInvalid) {
			t.Fatal(bad, err)
		}
	}
	r := Recheck{ReviewAfter: "2099-01-01", Reason: "verified fixture"}
	user, err := s.ProposeAgent(ctx, Proposal{Owner: OwnerUser, Content: "# User\nOld text", ReviewAfter: "2001-01-01"})
	must(t, err)
	if _, err = s.RecheckAgent(ctx, user.ID, user.Revision, user.Content, r); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	must(t, s.UpdateConfig(ctx, "review.mode", "manual"))
	next, err := s.RecheckAgent(ctx, n.ID, n.Revision, "# Scheduled\nUpdated text", r)
	must(t, err)
	if !next.ReviewRequired || next.Status != "draft" {
		t.Fatal(next)
	}
	original, err := s.Get(ctx, n.ID, "")
	must(t, err)
	if original.Freshness != "due" || original.Revision != n.Revision {
		t.Fatal(original)
	}
	must(t, s.Approve(ctx, next))
	updated, err := s.Get(ctx, n.ID, "")
	must(t, err)
	if updated.Freshness != "current" || updated.VerificationReason != r.Reason || updated.Content != next.Content {
		t.Fatal(updated)
	}
}

func TestHistoricalConflictDoesNotDisplaceCurrent(t *testing.T) {
	s := policyLibrary(t)
	ctx := t.Context()
	old, err := s.ProposeAgent(ctx, Proposal{ValueAssessment: fixtureAssessment(), Content: "# Callback old\nretry_count=3", Owner: OwnerAgent, ReviewAfter: "2000-01-01"})
	must(t, err)
	live, err := s.ProposeAgent(ctx, Proposal{ValueAssessment: fixtureAssessment(), Content: "# Callback new\nretry_count=8", Owner: OwnerAgent})
	must(t, err)
	got, err := s.AgentView().BuildContext(ctx, ContextOptions{Task: "Callback"})
	must(t, err)
	if len(got.ReferenceCandidates) != 0 || len(got.Sources) != 1 || got.Sources[0].ID != live.ID || got.Excluded["conflict"] != 1 {
		t.Fatal(got)
	}
	_, err = s.RecheckAgent(ctx, old.ID, old.Revision, old.Content, Recheck{Reason: "stale", ReviewAfter: "2099-01-01"})
	if !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
}
