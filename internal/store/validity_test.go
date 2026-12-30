package store

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestKnowledgeConflictAndReplacement(t *testing.T) {
	ctx := t.Context()
	s := policyLibrary(t)
	first, e := s.ProposeAgent(ctx, Proposal{Content: "# 支付回调策略\n支付回调失败重试 3 次。", Pinned: true})
	must(t, e)
	second, e := s.ProposeAgent(ctx, Proposal{Content: "# 支付异常处理\n支付回调失败重试 8 次。"})
	must(t, e)
	if second.ReviewReason != "fact_conflict" || !second.ReviewRequired || first.Status != "published" {
		t.Fatal(first, second)
	}
	view := s.AgentView()
	get := func(id string) Note { n, e := view.Get(ctx, id, ""); must(t, e); return n }
	check := func(want string, excluded int) {
		t.Helper()
		for _, opts := range []ContextOptions{{}, {Task: "支付回调"}, {Task: "支付回调", Smart: &SmartPolicy{}}, {Task: "支付回调", Hybrid: true}} {
			got, e := view.BuildContext(ctx, opts)
			must(t, e)
			if got.Excluded["conflict"] != excluded || want == "" && len(got.Sources) > 0 || want != "" && (len(got.Sources) != 1 || got.Sources[0].ID != want) {
				t.Fatal(got)
			}
		}
	}
	check(first.ID, 0)
	must(t, s.Approve(ctx, second))
	check("", 2)
	for _, id := range []string{first.ID, second.ID} {
		n := get(id)
		if n.Freshness != "conflict" || len(n.Conflicts) != 1 || n.Conflicts[0] == id {
			t.Fatal(n)
		}
	}
	hits, e := view.Search(ctx, SearchOptions{Query: "支付回调"})
	must(t, e)
	if len(hits) != 2 {
		t.Fatal(hits)
	}
	must(t, s.Verify(ctx, first, "2099-01-01", "synthetic evidence"))
	check("", 2)
	stale := second
	stale.Revision = "stale"
	if e = s.Replace(ctx, first, stale, false); !errors.Is(e, ErrConflict) {
		t.Fatal(e)
	}
	must(t, s.Replace(ctx, first, second, false))
	check(second.ID, 0)
	if n := get(first.ID); n.SupersededBy != second.ID || n.Freshness != "superseded" {
		t.Fatal(n)
	}
	if e = s.Replace(ctx, second, first, false); !errors.Is(e, ErrConflict) {
		t.Fatal("cycle", e)
	}
	must(t, s.Replace(ctx, first, Note{}, true))
	check("", 2)
	must(t, s.Replace(ctx, first, second, false))
	must(t, s.Move(ctx, second.ID, "", second.Revision, false))
	check("", 0)
	must(t, s.Move(ctx, second.ID, "", second.Revision, true))
	check(second.ID, 0)
}

func TestKnowledgeConflictScopes(t *testing.T) {
	for _, tc := range []struct {
		a, b     string
		conflict bool
	}{
		{"重试 3 次", "重试 8 次", true},
		{"DayKnow 默认使用 manual 审核策略。", "DayKnow 默认使用 smart 审核策略。", true},
		{"review.mode=manual", "默认审核模式为 smart", true},
		{"retry=3", "retry=3", false},
		{"retry=3", "timeout=8", false},
		{"生产环境重试 3 次", "测试环境重试 8 次", false},
		{"短信重试 3 次", "支付重试 8 次", false},
		{"retry=3", "```ini\nretry=8\n```", false},
	} {
		s := policyLibrary(t)
		_, e := s.Propose(t.Context(), Proposal{Title: "first", Content: tc.a})
		must(t, e)
		n, e := s.Propose(t.Context(), Proposal{Title: "second", Content: tc.b})
		must(t, e)
		if n.ReviewRequired != tc.conflict {
			t.Fatal(tc, n)
		}
	}
}

func TestKnowledgeSourceRecovery(t *testing.T) {
	ctx := t.Context()
	s := library(t, t.TempDir(), "demo")
	dir := t.TempDir()
	path := filepath.Join(dir, "Guide.md")
	writeDoc := func(body string) { must(t, os.WriteFile(path, []byte(body), 0600)) }
	writeDoc("Guide revision one")
	r, e := s.Import(ctx, []string{dir}, ImportOptions{Sync: true})
	must(t, e)
	id := r.Items[0].ID
	approve := func() { n, e := s.Draft(ctx, id, ""); must(t, e); must(t, s.Approve(ctx, n)) }
	approve()
	check := func(status string) {
		t.Helper()
		n, e := s.AgentView().Get(ctx, id, "")
		must(t, e)
		if n.Freshness != status {
			t.Fatal(status, n)
		}
		c, e := s.AgentView().BuildContext(ctx, ContextOptions{Task: "Guide"})
		must(t, e)
		if (len(c.Sources) == 1) != (status == "current") {
			t.Fatal(c)
		}
	}
	check("current")
	must(t, os.Remove(path))
	_, e = s.Import(ctx, nil, ImportOptions{Sync: true, DryRun: true})
	must(t, e)
	check("current")
	must(t, os.Rename(dir, dir+".hidden"))
	r, e = s.Import(ctx, nil, ImportOptions{Sync: true})
	must(t, e)
	if r.Failed == 0 {
		t.Fatal(r)
	}
	check("current")
	must(t, os.Rename(dir+".hidden", dir))
	sync := func() { _, e := s.Import(ctx, nil, ImportOptions{Sync: true}); must(t, e) }
	sync()
	check("missing")
	writeDoc("Guide revision one")
	sync()
	check("current")
	must(t, os.Remove(path))
	sync()
	writeDoc("Guide revision two")
	sync()
	check("source_changed")
	approve()
	check("current")
}

func TestKnowledgeVerifyRevision(t *testing.T) {
	ctx := t.Context()
	s := library(t, t.TempDir(), "fixture")
	n := publish(t, s, Proposal{Content: "due", ReviewAfter: "2000-01-01"})
	must(t, s.Verify(ctx, n, "2099-01-01", "synthetic evidence"))
	a, e := s.Get(ctx, n.ID, "")
	must(t, e)
	if a.Freshness != "current" || a.VerifiedAt == "" || a.VerificationSource != "local" || a.NextReview != "2099-01-01" || a.ReviewAfter != "2000-01-01" {
		t.Fatal(a)
	}
	a.Content = "changed"
	next, e := s.Revise(ctx, n.ID, n.Revision, a.Proposal, false)
	must(t, e)
	must(t, s.Approve(ctx, next))
	if e = s.Verify(ctx, n, "2099-01-01", "stale"); !errors.Is(e, ErrConflict) {
		t.Fatal(e)
	}
	a, e = s.Get(ctx, n.ID, "")
	must(t, e)
	if a.Freshness != "due" || a.VerifiedAt != "" || a.NextReview != "" {
		t.Fatal(a)
	}
}

func TestKnowledgeArchiveDelete(t *testing.T) {
	ctx := t.Context()
	s := library(t, t.TempDir(), "test")
	first := publish(t, s, Proposal{Content: "Archive fixture password=Sample"})
	second, e := s.Revise(ctx, first.ID, first.Revision, Proposal{Content: "replacement"}, false)
	must(t, e)
	if e = s.Move(ctx, first.ID, "", first.Revision, false); !errors.Is(e, ErrConflict) {
		t.Fatal(e)
	}
	must(t, s.Approve(ctx, second))
	if _, e = s.PreviewDelete(ctx, first.ID); !errors.Is(e, ErrArchiveRequired) {
		t.Fatal(e)
	}
	other := publish(t, s, Proposal{Content: "[[" + first.ID + "]]"})
	must(t, s.Replace(ctx, other, second, false))
	must(t, s.Move(ctx, second.ID, "", second.Revision, false))
	must(t, s.Index(ctx, "", true))
	if _, e = s.AgentView().Get(ctx, second.ID, ""); !errors.Is(e, ErrNotFound) {
		t.Fatal(e)
	}
	p, e := s.PreviewDelete(ctx, first.ID)
	must(t, e)
	if p.History != 1 || p.References != 2 {
		t.Fatal(p)
	}
	must(t, s.Move(ctx, second.ID, "", second.Revision, true))
	if e = s.DeleteArchived(ctx, p); !errors.Is(e, ErrArchiveRequired) {
		t.Fatal(e)
	}
	must(t, s.Move(ctx, second.ID, "", second.Revision, false))
	p, e = s.PreviewDelete(ctx, first.ID)
	must(t, e)
	bad := p
	bad.Revision = strings.Repeat("a", 64)
	if e = s.DeleteArchived(ctx, bad); !errors.Is(e, ErrConflict) {
		t.Fatal(e)
	}
	// Force a partial failure after intent. A retry must finish without
	// making the archived document available to normal reads.
	_, e = s.db.Exec("CREATE TRIGGER blocked BEFORE DELETE ON sensitivity BEGIN SELECT RAISE(ABORT,'fixture'); END")
	must(t, e)
	if e = s.DeleteArchived(ctx, p); e == nil {
		t.Fatal("expected failure")
	}
	if e = s.Move(ctx, second.ID, "", second.Revision, true); !errors.Is(e, ErrConflict) {
		t.Fatal(e)
	}
	_, e = s.db.Exec("DROP TRIGGER blocked")
	must(t, e)
	p, e = s.PreviewDelete(ctx, first.ID)
	must(t, e)
	if !p.Resuming {
		t.Fatal(p)
	}
	must(t, s.DeleteArchived(ctx, p))
	for _, dir := range []string{archiveDir, "approvals", "deleting", "imports"} {
		if _, e = os.Stat(s.path(dir, first.owner, first.ID)); !errors.Is(e, os.ErrNotExist) {
			t.Fatal(dir, e)
		}
	}
	if _, e = os.Stat(filepath.Join(s.home, "history", first.owner, first.ID)); !errors.Is(e, os.ErrNotExist) {
		t.Fatal(e)
	}
	for _, table := range []string{"sensitivity", "docs", "agent_docs", "vectors", "failed_chunks"} {
		var count int
		must(t, s.db.QueryRow("SELECT count(*) FROM "+table+" WHERE id=?", first.ID).Scan(&count))
		if count != 0 {
			t.Fatal(table)
		}
	}
	n, e := s.Get(ctx, other.ID, "")
	must(t, e)
	if !slices.Contains(n.Issues, "superseded") || n.SupersededBy != "" {
		t.Fatal(n)
	}
	if _, e = s.Rollback(ctx, second.ID, "", second.Revision, first.Revision); e == nil {
		t.Fatal("resurrected")
	}
}

func TestKnowledgeDeleteImportedArchive(t *testing.T) {
	ctx := t.Context()
	s := library(t, t.TempDir(), "import-scope")
	root := t.TempDir()
	path := filepath.Join(root, "fixture.md")
	must(t, os.WriteFile(path, []byte("external synthetic source"), 0600))
	report, err := s.Import(ctx, []string{root}, ImportOptions{Sync: true})
	must(t, err)
	id := report.Items[0].ID
	n, err := s.Draft(ctx, id, "")
	must(t, err)
	must(t, s.Approve(ctx, n))
	must(t, s.Move(ctx, id, "", n.Revision, false))
	p, err := s.PreviewDelete(ctx, id)
	must(t, err)
	if !p.Imported {
		t.Fatal(p)
	}
	must(t, s.DeleteArchived(ctx, p))
	raw, err := os.ReadFile(filepath.Join(s.home, "sync", n.owner+".json"))
	must(t, err)
	if strings.Contains(string(raw), id) {
		t.Fatal("deleted ID remains in sync metadata")
	}
	source, err := os.ReadFile(path)
	must(t, err)
	if string(source) != "external synthetic source" {
		t.Fatal("source changed")
	}
	report, err = s.Import(ctx, nil, ImportOptions{Sync: true})
	must(t, err)
	if report.Created != 1 || report.Items[0].ID == id {
		t.Fatal(report)
	}
}

func TestKnowledgeDeletionRejectsRedirectedHistory(t *testing.T) {
	ctx := t.Context()
	s := library(t, t.TempDir(), "fixture")
	n := publish(t, s, Proposal{Content: "synthetic document"})
	must(t, s.Move(ctx, n.ID, "", n.Revision, false))
	p, err := s.PreviewDelete(ctx, n.ID)
	must(t, err)
	root := filepath.Join(s.home, "history")
	must(t, os.MkdirAll(root, 0700))
	must(t, os.Symlink(t.TempDir(), filepath.Join(root, n.owner)))
	if err = s.DeleteArchived(ctx, p); !errors.Is(err, ErrConflict) {
		t.Fatal("redirected history directory", err)
	}
	_, err = os.Stat(s.path("approvals", n.owner, n.ID))
	must(t, err)
}

func TestKnowledgeRecheckEditedClaims(t *testing.T) {
	ctx := t.Context()
	s := policyLibrary(t)
	a, err := s.Propose(ctx, Proposal{Title: "A", Content: "retry=3"})
	must(t, err)
	b, err := s.Propose(ctx, Proposal{Title: "B", Content: "timeout=8"})
	must(t, err)
	if _, err = s.Get(ctx, b.ID, ""); err != nil {
		t.Fatal(err)
	}
	b.Content = "retry=8"
	revised, err := s.Revise(ctx, b.ID, b.Revision, b.Proposal, false)
	must(t, err)
	if !revised.ReviewRequired || revised.ReviewReason != "fact_conflict" {
		t.Fatal(revised)
	}
	must(t, s.Approve(ctx, revised))
	old, err := s.Get(ctx, a.ID, "")
	must(t, err)
	if !slices.Equal(old.Conflicts, []string{b.ID}) {
		t.Fatal(old)
	}
}
