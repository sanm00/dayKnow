package store

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSyncPlansAndCopies(t *testing.T) {
	ctx := t.Context()
	home, dir := t.TempDir(), t.TempDir()
	file := filepath.Join(dir, "doc.md")
	must(t, os.WriteFile(file, []byte("# one"), 0600))
	for _, space := range []string{"a", "b"} {
		s := library(t, home, space)
		r, e := s.Import(ctx, []string{dir}, ImportOptions{Sync: true})
		must(t, e)
		n, e := s.Draft(ctx, r.Items[0].ID, "")
		must(t, e)
		must(t, s.Approve(ctx, n))
	}
	both := library(t, home, "a", "b")
	groups, e := both.Duplicates(ctx)
	must(t, e)
	if len(groups) != 1 || len(groups[0]) != 2 {
		t.Fatal(groups)
	}
	must(t, os.WriteFile(file, []byte("# two"), 0600))
	opts := Options{Home: home, AllSpaces: true}
	for _, dry := range []bool{true, false} {
		reports, e := SyncFiles(ctx, opts, dry)
		must(t, e)
		if len(reports) != 2 || reports[0].Revised != 1 || reports[1].Revised != 1 {
			t.Fatal(reports)
		}
		drafts, e := both.List(ctx, "", true)
		must(t, e)
		if dry != (len(drafts) == 0) {
			t.Fatal(drafts)
		}
	}
	must(t, os.Remove(file))
	reports, e := SyncFiles(ctx, opts, false)
	must(t, e)
	if reports[0].Missing != 1 || reports[1].Missing != 1 {
		t.Fatal(reports)
	}
	notes, e := both.List(ctx, "", false)
	must(t, e)
	if len(notes) != 2 || notes[0].Content != "# one" {
		t.Fatal(notes)
	}
}

func TestReuseReviewedChunks(t *testing.T) {
	ctx := t.Context()
	s := library(t, t.TempDir(), "a")
	calls := 0
	fakeEmbedding(t, s, func() int { calls++; return 200 })
	must(t, s.AuthorizeSpace(ctx, false))
	n := publish(t, s, Proposal{Content: "# same\ntext\n# before"})
	_, e := s.Embed(ctx, "")
	must(t, e)
	if calls != 2 {
		t.Fatal(calls)
	}
	p := n.Proposal
	p.Content = "# same\ntext\n# after"
	d, e := s.Revise(ctx, n.ID, n.Revision, p, false)
	must(t, e)
	must(t, s.Approve(ctx, d))
	r, e := s.EmbedWithOptions(ctx, "", EmbedOptions{Workers: 1, BatchSize: 1, Rate: 100})
	must(t, e)
	if r.Cached != 1 || r.Requests != 1 || calls != 3 {
		t.Fatal(r, calls)
	}
}

func TestConcurrentTaskRetries(t *testing.T) {
	home := t.TempDir()
	a, b := library(t, home, "api"), library(t, home, "api")
	type result struct {
		n Note
		e error
	}
	results := make(chan result, 2)
	for _, s := range []*Store{a, b} {
		go func() {
			n, e := s.ProposeTask(t.Context(), Proposal{Task: "T", Content: "same evidence"})
			results <- result{n, e}
		}()
	}
	one, two := <-results, <-results
	must(t, one.e)
	must(t, two.e)
	if one.n.ID == "" || one.n.ID != two.n.ID {
		t.Fatal(one, two)
	}
	drafts, e := a.List(t.Context(), "", true)
	must(t, e)
	if len(drafts) != 1 {
		t.Fatal(len(drafts))
	}
}
