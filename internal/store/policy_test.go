package store

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func policyLibrary(t *testing.T) *Store {
	t.Helper()
	s, err := Open(t.Context(), Options{Home: t.TempDir(), Spaces: []string{"policy"}}, true)
	must(t, err)
	t.Cleanup(func() { s.Close() })
	return s
}

func TestSmartReviewRisks(t *testing.T) {
	s := policyLibrary(t)
	ctx := t.Context()
	first, e := s.Propose(ctx, Proposal{Title: "Release plan", Content: "ordinary"})
	must(t, e)
	if first.Status != "published" || first.ReviewMode != "smart" || first.ReviewRequired || first.Origin != "cli" {
		t.Fatal(first)
	}
	for _, tc := range []struct {
		proposal Proposal
		reason   string
	}{
		{Proposal{Title: "  RELEASE   plan ", Content: "changed"}, "title_conflict"},
		{Proposal{Content: "synthetic", Tags: []string{"#CRITICAL"}}, "required_tag"},
		{Proposal{Content: "synthetic second", Tags: []string{"review-required"}}, "required_tag"},
		{Proposal{Content: "local", Tags: []string{"local-only"}}, "protected_tag"},
		{Proposal{Title: "Example", Content: "line\npassword: synthetic"}, "sensitive"},
		{Proposal{Title: "token=synthetic", Content: "fixture"}, "sensitive"},
		{Proposal{Content: "normal", Task: "secret: synthetic"}, "sensitive"},
	} {
		n, err := s.ProposeAgent(ctx, tc.proposal)
		must(t, err)
		if !n.ReviewRequired || n.Status != "draft" || n.ReviewReason != tc.reason || n.NextAction != "await_human_review" {
			t.Errorf("%s: %+v", tc.reason, n.ReviewInfo)
		}
		if _, err := s.Get(ctx, n.ID, ""); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
	}
	p := first.Proposal
	p.Content = "agent replacement"
	d, e := s.ReviseAgent(ctx, first.ID, first.Revision, p)
	must(t, e)
	if d.ReviewReason != "maintained_note" || d.Status != "draft" {
		t.Fatal(d)
	}
	visible, e := s.Get(ctx, first.ID, "")
	must(t, e)
	if visible.Content != first.Content {
		t.Fatal(visible)
	}
	must(t, s.Reject(ctx, d, "check source"))
	rejected, e := s.Draft(ctx, d.ID, "")
	must(t, e)
	resubmitted, e := s.Revise(ctx, d.ID, rejected.Revision, p, true)
	must(t, e)
	if resubmitted.ReviewReason != "resubmission" || !resubmitted.ReviewRequired {
		t.Fatal(resubmitted)
	}
	must(t, s.Approve(ctx, resubmitted))
	must(t, s.CheckIndex(ctx))
}

func TestReviewModesAndConcurrency(t *testing.T) {
	s := policyLibrary(t)
	ctx := t.Context()
	other, e := Open(ctx, Options{Home: s.home, Spaces: []string{"policy"}}, false)
	must(t, e)
	defer other.Close()
	p := Proposal{Content: "# Synthetic\nconcurrent", Task: "T0"}
	var group sync.WaitGroup
	ids := make(chan string, 8)
	for i := range cap(ids) {
		group.Go(func() {
			db := []*Store{s, other}[i%2]
			n, err := db.ProposeTask(ctx, p)
			if err != nil || n.Status != "published" {
				t.Error(n, err)
				return
			}
			ids <- n.ID
		})
	}
	group.Wait()
	close(ids)
	all, e := s.List(ctx, "", false)
	must(t, e)
	if len(all) != 1 {
		t.Fatal(len(all))
	}
	for id := range ids {
		if id != all[0].ID {
			t.Fatal(id)
		}
	}
	p.Content = "revised"
	n, e := other.ReviseAgent(ctx, all[0].ID, all[0].Revision, p)
	must(t, e)
	if n.Status != "published" {
		t.Fatal(n)
	}
	must(t, s.UpdateConfig(ctx, "review.mode", "manual"))
	d, e := other.ProposeTask(ctx, Proposal{Task: "T1", Content: "pending"})
	must(t, e)
	if d.Status != "draft" || d.ReviewReason != "manual" {
		t.Fatal(d)
	}
	must(t, s.UpdateConfig(ctx, "review.mode", "auto"))
	retry, e := other.ProposeTask(ctx, d.Proposal)
	must(t, e)
	if retry.ID != d.ID || retry.Status != "draft" {
		t.Fatal(retry)
	}
	automatic, e := other.ProposeAgent(ctx, Proposal{Content: "password: synthetic", Tags: []string{"critical"}})
	must(t, e)
	if automatic.Status != "published" || automatic.ReviewMode != "auto" || automatic.Sensitivity == nil || !automatic.Sensitivity.HasSensitive {
		t.Fatal(automatic)
	}
	if _, e = other.ReviseAgent(ctx, n.ID, all[0].Revision, p); !errors.Is(e, ErrConflict) {
		t.Fatal(e)
	}
}

func TestPolicyHistoryAndRestore(t *testing.T) {
	ctx := t.Context()
	s := policyLibrary(t)
	a, e := s.Propose(ctx, Proposal{Content: "original"})
	must(t, e)
	b, e := s.Revise(ctx, a.ID, a.Revision, Proposal{Content: "replacement", Scope: a.Scope}, false)
	must(t, e)
	if b.Status != "published" {
		t.Fatal(b)
	}
	parent := t.TempDir()
	dst, backup := filepath.Join(parent, "restored"), filepath.Join(parent, "backup")
	must(t, s.Backup(ctx, backup))
	must(t, Restore(ctx, backup, dst))
	db, e := Open(ctx, Options{Home: dst, Spaces: []string{"policy"}}, false)
	must(t, e)
	defer db.Close()
	list, e := db.History(ctx, a.ID, "")
	must(t, e)
	if len(list) != 1 || list[0].Revision != a.Revision || list[0].Content != "" {
		t.Fatal(list)
	}
	if _, e = db.Rollback(ctx, a.ID, "", a.Revision, a.Revision); !errors.Is(e, ErrConflict) {
		t.Fatal(e)
	}
	if _, e = db.Rollback(ctx, a.ID, "", b.Revision, "../bad"); !errors.Is(e, ErrInvalid) {
		t.Fatal(e)
	}
	rolled, e := db.Rollback(ctx, a.ID, "", b.Revision, a.Revision)
	must(t, e)
	if rolled.Content != a.Content || rolled.Revision == a.Revision || rolled.Base != b.Revision {
		t.Fatal(rolled)
	}
	must(t, db.CheckIndex(ctx))
	must(t, os.WriteFile(db.path("history", filepath.Join(a.owner, a.ID), a.Revision), []byte("tampered"), 0600))
	if _, e = db.Rollback(ctx, a.ID, "", rolled.Revision, a.Revision); !errors.Is(e, ErrConflict) {
		t.Fatal(e)
	}
}

func TestPolicyImportAndSync(t *testing.T) {
	s := policyLibrary(t)
	ctx := t.Context()
	o := Options{Home: s.home, Spaces: []string{"policy"}}
	root := t.TempDir()
	file := filepath.Join(root, "a.md")
	must(t, os.WriteFile(file, []byte("# Public\nversion one"), 0600))
	must(t, os.WriteFile(filepath.Join(root, "b.md"), []byte("---\nreview_mode: auto\ntags: [critical]\n---\n# Flagged"), 0600))
	must(t, os.WriteFile(filepath.Join(root, "c.md"), []byte("# Public\ndifferent"), 0600))
	r, e := ImportFiles(ctx, o, []string{root}, ImportOptions{Sync: true})
	must(t, e)
	if r.Created != 3 || r.Items[0].Status != "published" || r.Items[1].ReviewReason != "required_tag" || r.Items[2].ReviewReason != "title_conflict" {
		t.Fatal(r)
	}
	if d, e := s.Draft(ctx, r.Items[1].ID, ""); e != nil || s.ReviewableImport(ctx, d) {
		t.Fatal(d, e)
	}
	must(t, os.WriteFile(file, []byte("# Updated\nversion two"), 0600))
	results, e := SyncFiles(ctx, o, false)
	must(t, e)
	if len(results) != 1 || results[0].Revised != 1 || results[0].Items[0].Status != "published" || !results[0].Items[1].ReviewRequired {
		t.Fatal(results)
	}
	must(t, s.CheckIndex(ctx))
	must(t, s.UpdateConfig(ctx, "review.required_tags", `["gate"]`))
	n, e := s.Propose(ctx, Proposal{Content: "demo", Tags: []string{"Gate"}})
	must(t, e)
	if !n.ReviewRequired {
		t.Fatal(n)
	}
}

func TestReviewImportTitleCollisions(t *testing.T) {
	s := policyLibrary(t)
	ctx := t.Context()
	dir := t.TempDir()
	writeFile := func(name, body string) {
		t.Helper()
		must(t, os.WriteFile(filepath.Join(dir, name+".md"), []byte(body), 0600))
	}
	writeFile("a", "# Original\ncontent")
	writeFile("b", "# Duplicate\ncontent")
	writeFile("c", "# Duplicate\ncontent")
	o := ImportOptions{AllowDuplicates: true}
	result, err := s.Import(ctx, []string{dir}, o)
	must(t, err)
	if result.Created != 3 || result.Items[2].Status != "published" {
		t.Fatal(result)
	}
	writeFile("a", "# New title\nchanged")
	writeFile("d", "# Original\ndifferent")
	writeFile("e", "# Duplicate\ndifferent")
	result, err = s.Import(ctx, []string{dir}, o)
	must(t, err)
	if len(result.Items) != 5 || result.Items[0].Status != "published" || result.Items[3].Status != "published" || result.Items[4].ReviewReason != "title_conflict" {
		t.Fatal(result)
	}
}
