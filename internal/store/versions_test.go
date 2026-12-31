package store

import (
	"errors"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

func versionFixture(t *testing.T) (*Store, func(...string) string, func(string) string) {
	t.Helper()
	ctx := t.Context()
	s := policyLibrary(t)
	repo := t.TempDir()
	t.Chdir(repo)
	git := func(args ...string) string {
		t.Helper()
		b, err := exec.Command("git", append([]string{"-c", "user.name=Fixture", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatal(err, string(b))
		}
		return strings.TrimSpace(string(b))
	}
	git("init", "-q", "-b", "release")
	commit := func(body string) string {
		t.Helper()
		must(t, os.WriteFile("rules", []byte(body), 0600))
		git("add", "rules")
		git("commit", "-qm", "fixture")
		return git("rev-parse", "HEAD")
	}
	must(t, s.Bind(ctx, repo, "policy"))
	return s, git, commit
}

func TestVersionedRecallAndRecheck(t *testing.T) {
	s, git, commit := versionFixture(t)
	ctx := t.Context()
	base := commit("3")
	original, err := s.ProposeTask(ctx, Proposal{ValueAssessment: fixtureAssessment(), Content: "# VersionFixture\nretry_count=3", Task: "task", Owner: OwnerAgent, Commit: base, Files: []string{"rules"}})
	must(t, err)
	check := func(n Note, want string) {
		t.Helper()
		got, err := s.Get(ctx, n.ID, "")
		must(t, err)
		if got.Validity != "current" || len(got.ValidityIssues) > 0 || got.Applicability != want || got.Revision != n.Revision || got.Content != n.Content || got.Commit != n.Commit {
			t.Fatal(want, got)
		}
	}
	load := func() ContextResult {
		t.Helper()
		c, err := s.AgentView().BuildContext(ctx, ContextOptions{Task: "VersionFixture", Limit: 1})
		must(t, err)
		return c
	}
	cite := func(n Note) {
		t.Helper()
		c := load()
		if len(c.Sources) != 1 || c.Sources[0].ID != n.ID || len(c.ReferenceCandidates) != 0 {
			t.Fatal(c)
		}
		hits, _, _, err := s.Guided(ctx, SearchOptions{Query: "VersionFixture", Limit: 1}, false)
		must(t, err)
		if len(hits) != 1 || hits[0].ID != n.ID {
			t.Fatal(hits)
		}
	}
	check(original, "exact")
	git("switch", "-qc", "feature")
	must(t, os.WriteFile("rules", []byte("dirty"), 0600))
	check(original, "exact")
	git("commit", "-qm", "unrelated", "--allow-empty")
	check(original, "compatible")
	cite(original)
	head := commit("8")
	check(original, "changed")
	browse, err := s.Browse(ctx)
	must(t, err)
	if len(browse) != 1 || browse[0].Validity != "current" || browse[0].Applicability != "unchecked" || browse[0].Freshness == "current" {
		t.Fatal(browse)
	}
	c := load()
	if len(c.Sources) != 0 || c.Markdown != "" || len(c.ReferenceCandidates) != 1 {
		t.Fatal(c)
	}
	lead := c.ReferenceCandidates[0]
	if lead.Commit != base || lead.Applicability != "changed" || lead.Validity != "current" || lead.ReviewAction != "verify_evidence" {
		t.Fatal(lead)
	}
	ref := lead.ReviewTarget()
	ref.ReviewID = strings.Repeat("a", 32)
	status := func(want string) {
		t.Helper()
		out, err := s.CheckReview(ctx, ref)
		must(t, err)
		if out.Status != want {
			t.Fatal(want, out)
		}
	}
	status("needs_review")
	content := "# VersionFixture\nretry_count=8"
	r := Recheck{Reason: "checked rules", ReviewAfter: "2099-01-01"}
	if _, err = s.RecheckAgent(ctx, original.ID, original.Revision, content, r); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	r.Commit = head
	must(t, s.UpdateConfig(ctx, "review.mode", "manual"))
	correct := func() Note {
		n, err := s.RecheckAgent(ctx, original.ID, original.Revision, content, r)
		must(t, err)
		return n
	}
	child := correct()
	if child.ID == original.ID || child.Base != "" || child.VersionOf != original.ID || child.VersionOfRevision != original.Revision || child.Status != "draft" || child.Action != "created" {
		t.Fatal(child)
	}
	ref.SubmittedID, ref.SubmittedRevision = child.ID, child.Revision
	status("pending_review")
	if retry := correct(); retry.ID != child.ID || retry.Action != "duplicate" {
		t.Fatal(retry)
	}
	must(t, s.Approve(ctx, child))
	status("corrected")
	check(original, "changed")
	check(child, "exact")
	cite(child)
	history, err := s.ReviewHistory(ctx, child.ID, "")
	must(t, err)
	if len(history) != 1 || history[0].Result != "corrected" || history[0].Reason != r.Reason {
		t.Fatal(history)
	}
	git("switch", "-q", "release")
	status("still_stale")
	check(child, "changed")
	check(original, "exact")
	cite(original)
	git("switch", "-q", "feature")
	status("corrected")
	ref.SubmittedRevision = original.Revision
	status("revision_changed")
}

func TestVersionedTitleAndClaimScope(t *testing.T) {
	s, git, commit := versionFixture(t)
	ctx := t.Context()
	p := Proposal{ValueAssessment: fixtureAssessment(), Owner: OwnerAgent, Task: "setup", Commit: commit("1"), Files: []string{"rules"}, Content: "# VersionFixture\nretry_count=1"}
	save := func() Note { n, err := s.ProposeTask(ctx, p); must(t, err); return n }
	a := save()
	git("switch", "-qc", "next")
	p.Commit = commit("2")
	p.Content = "# VersionFixture\nretry_count=2"
	b := save()
	if a.ID == b.ID || b.Status != "published" || b.Freshness != "current" || save().ID != b.ID {
		t.Fatal(a, b)
	}
	p.Content = "# VersionFixture\nretry_count=3"
	if conflict := save(); conflict.ReviewReason != "title_conflict" {
		t.Fatal(conflict)
	}
	p.Content = "# OtherFixture\nretry_count=3"
	if conflict := save(); conflict.ReviewReason != "fact_conflict" {
		t.Fatal(conflict)
	}
	git("commit", "--allow-empty", "-qm", "same files")
	p.Commit = git("rev-parse", "HEAD")
	p.Content = "# ThirdFixture\nretry_count=4"
	overlap := save()
	if overlap.ReviewReason != "fact_conflict" {
		t.Fatal(overlap)
	}
	must(t, s.Approve(ctx, overlap))
	for _, id := range []string{b.ID, overlap.ID} {
		n, err := s.Get(ctx, id, "")
		must(t, err)
		if n.Validity != "current" || !slices.Contains(n.Issues, "conflict") || n.referenceEligible() {
			t.Fatal(n)
		}
	}
	git("switch", "-q", "release")
	n, err := s.Get(ctx, a.ID, "")
	must(t, err)
	if n.Freshness != "current" || n.Validity != "current" || n.Applicability != "exact" {
		t.Fatal(n)
	}
}

func TestLegacyEvidenceAndDueAreIndependent(t *testing.T) {
	s := policyLibrary(t)
	ctx := t.Context()
	for _, tc := range []struct {
		commit string
		files  []string
		want   string
	}{
		{"", nil, "general"}, {"", []string{"rules"}, "general"}, {"1234567", nil, "general"}, {"1234567", []string{"rules"}, "unknown"},
	} {
		p := Proposal{ValueAssessment: fixtureAssessment(), Owner: OwnerAgent, Content: "# Legacy " + tc.commit + strings.Join(tc.files, ""), Commit: tc.commit, Files: tc.files, ReviewAfter: "2000-01-01"}
		n, err := s.ProposeAgent(ctx, p)
		must(t, err)
		if n.Validity != "due" || !slices.Equal(n.ValidityIssues, []string{"due"}) || n.Applicability != tc.want {
			t.Fatal(n)
		}
		must(t, s.Verify(ctx, n, "2099-01-01", "checked date"))
		got, err := s.Get(ctx, n.ID, "")
		must(t, err)
		if got.Revision != n.Revision || got.Validity != "current" || got.Applicability != tc.want || (got.Freshness == "current") != (tc.want == "general") {
			t.Fatal(got)
		}
	}
}

func TestSameConclusionAcrossVersions(t *testing.T) {
	s, git, commit := versionFixture(t)
	ctx := t.Context()
	base := commit("1")
	n, err := s.ProposeAgent(ctx, Proposal{ValueAssessment: fixtureAssessment(), Content: "# Confirmed\nResult unchanged", Owner: OwnerAgent, Commit: base, Files: []string{"rules"}})
	must(t, err)
	git("switch", "-qc", "feature")
	head := commit("2")
	updated, err := s.RecheckAgent(ctx, n.ID, n.Revision, n.Content, Recheck{Commit: head, ReviewAfter: "2099-01-01", Reason: "verified both revisions"})
	must(t, err)
	if updated.ID != n.ID || !slices.Equal(updated.ConfirmedCommits, []string{base}) {
		t.Fatal(updated)
	}
	git("switch", "-q", "release")
	got, err := s.Get(ctx, n.ID, "")
	must(t, err)
	if got.Freshness != "current" || !got.matchesCommit(base[:9]) || got.MatchedCommit != base || got.Applicability != "exact" {
		t.Fatal(got)
	}
	git("switch", "-q", "feature")
	p := updated.Proposal
	p.Content = "# Confirmed\nDifferent conclusion"
	changed, err := s.ReviseAgent(ctx, n.ID, updated.Revision, p)
	must(t, err)
	git("switch", "-q", "release")
	got, err = s.Get(ctx, n.ID, "")
	must(t, err)
	if changed.Status != "published" || got.Applicability != "changed" || len(got.ConfirmedCommits) != 0 {
		t.Fatal(got)
	}
}
