package store

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMissingSourceNeverSchedulesEmbedding(t *testing.T) {
	ctx := t.Context()
	s := library(t, t.TempDir(), "docs")
	calls := 0
	fakeEmbedding(t, s, func() int { calls++; return 200 })
	must(t, s.AuthorizeSpace(ctx, false))
	dir := t.TempDir()
	for _, name := range []string{"a.md", "b.md"} {
		must(t, os.WriteFile(filepath.Join(dir, name), []byte(name), 0600))
	}
	r, e := s.Import(ctx, []string{dir}, ImportOptions{Sync: true})
	must(t, e)
	n, e := s.Draft(ctx, r.Items[0].ID, "")
	must(t, e)
	must(t, s.Approve(ctx, n))
	for _, item := range r.Items {
		must(t, os.Remove(item.Path))
	}
	r, e = s.Import(ctx, nil, ImportOptions{Sync: true, Embed: true})
	must(t, e)
	if r.Missing != 2 || r.Embedding.Queued != 0 || calls != 0 {
		t.Fatalf("missing sources scheduled: %+v, calls=%d", r.Embedding, calls)
	}
}

func TestContextFreshBeforeLimit(t *testing.T) {
	ctx := t.Context()
	s := library(t, t.TempDir(), "docs")
	publish(t, s, Proposal{Title: "needle", Content: "needle", ReviewAfter: "2000-01-01"})
	fresh := publish(t, s, Proposal{Title: "other", Content: "valid needle evidence"})
	for _, hybrid := range []bool{false, true} {
		r, e := s.BuildContext(ctx, ContextOptions{Task: "needle", Limit: 1, Hybrid: hybrid})
		must(t, e)
		if len(r.Sources) != 1 || r.Sources[0].ID != fresh.ID {
			t.Errorf("hybrid=%t got %+v", hybrid, r)
		}
	}
}

func TestRetryApprovalAfterIndexFailure(t *testing.T) {
	ctx := t.Context()
	s := library(t, t.TempDir(), "docs")
	n, e := s.Propose(ctx, Proposal{Content: "synthetic"})
	must(t, e)
	_, e = s.db.ExecContext(ctx, "DROP TABLE docs")
	must(t, e)
	if s.Approve(ctx, n) == nil {
		t.Fatal("expected index error")
	}
	_, e = s.db.ExecContext(ctx, schema)
	must(t, e)
	must(t, s.Approve(ctx, n))
	must(t, s.CheckIndex(ctx))
}

func TestBackupPreservesImportReceipts(t *testing.T) {
	ctx := t.Context()
	home := t.TempDir()
	s := library(t, home, "docs")
	path := filepath.Join(t.TempDir(), "test.md")
	must(t, os.WriteFile(path, []byte("synthetic"), 0600))
	r, e := ImportFiles(ctx, Options{Home: home, Spaces: []string{"docs"}}, []string{path}, ImportOptions{})
	must(t, e)
	b, d := filepath.Join(t.TempDir(), "backup"), filepath.Join(t.TempDir(), "restored")
	must(t, s.Backup(ctx, b))
	must(t, Restore(ctx, b, d))
	copy := library(t, d, "docs")
	n, e := copy.Draft(ctx, r.Items[0].ID, "")
	must(t, e)
	if !copy.ReviewableImport(ctx, n) {
		t.Fatal("lost CLI import receipt")
	}
}

func TestRevisionReviewInfo(t *testing.T) {
	ctx := t.Context()
	s := library(t, t.TempDir(), "sample")
	check := func(n Note, status string, required bool, next string) {
		t.Helper()
		if n.Status != status || n.ReviewRequired != required || n.NextAction != next {
			t.Fatalf("got %s %+v, want %s %t %s", n.Status, n.ReviewInfo, status, required, next)
		}
	}
	p := Proposal{Task: "T7", Content: "# Test\nsynthetic"}
	n, e := s.ProposeTask(ctx, p)
	must(t, e)
	check(n, "draft", true, "await_human_review")
	must(t, s.Reject(ctx, n, "update the example"))
	n, e = s.Draft(ctx, n.ID, "")
	must(t, e)
	check(n, "rejected", true, "revise_and_resubmit")
	n, e = s.Revise(ctx, n.ID, n.Revision, n.Proposal, true)
	must(t, e)
	check(n, "draft", true, "await_human_review")
	must(t, s.Approve(ctx, n))
	n, e = s.ProposeTask(ctx, p)
	must(t, e)
	check(n, "published", false, "none")
	p.Content = "# Test\nrevision"
	revision, e := s.Revise(ctx, n.ID, n.Revision, p, false)
	must(t, e)
	check(revision, "draft", true, "await_human_review")
	visible, e := s.Get(ctx, n.ID, "")
	must(t, e)
	check(visible, "published", false, "none")
	if visible.Revision != revision.Base || visible.Revision == revision.Revision {
		t.Fatal("lost the published revision")
	}
}
