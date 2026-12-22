package store

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGlobalSelectionAndShortIDs(t *testing.T) {
	ctx := t.Context()
	home := t.TempDir()
	def := library(t, home)
	publish(t, def, Proposal{Scope: "global", Content: "shared default"})
	private := publish(t, def, Proposal{Scope: "personal", Content: "shared private"})
	for i, space := range []string{"a", "b", "archived"} {
		db := library(t, home, space)
		n, e := db.EvaluationDraft("abcdef01"+strings.Repeat(string(rune('a'+i)), 24), "shared "+space)
		must(t, e)
		must(t, db.Approve(ctx, n))
	}
	must(t, def.ChangeSpace(ctx, "rm", "archived", ""))
	for _, tc := range []struct {
		o     Options
		count int
	}{
		{Options{}, 1}, {Options{AllSpaces: true}, 3}, {Options{IncludePersonal: true}, 1},
		{Options{AllSpaces: true, IncludePersonal: true}, 4},
		{Options{IncludeDefault: true, IncludePersonal: true}, 2},
		{Options{Spaces: []string{"a", "a"}, IncludePersonal: true}, 2},
	} {
		tc.o.Home = home
		db, e := Open(ctx, tc.o, false)
		must(t, e)
		hits, e := db.Search(ctx, SearchOptions{Query: "shared"})
		must(t, e)
		if len(hits) != tc.count {
			t.Fatal(tc, hits)
		}
		_, e = db.ResolveID(ctx, private.ID[:8], false, false)
		if tc.o.IncludePersonal {
			must(t, e)
		} else if !errors.Is(e, ErrNotFound) {
			t.Fatal(e)
		}
		if tc.o.AllSpaces {
			_, e = db.ResolveID(ctx, "abcdef01", false, false)
			if !errors.Is(e, ErrConflict) {
				t.Fatal(e)
			}
			n, e := db.ResolveID(ctx, "abcdef01a", false, false)
			must(t, e)
			if n.Space != "a" {
				t.Fatal(n)
			}
		}
		db.Close()
	}
}

func TestReviewableImport(t *testing.T) {
	home := t.TempDir()
	ctx := t.Context()
	s := library(t, home, "docs")
	dir := t.TempDir()
	for _, file := range []string{"a.md", "a.en.md"} {
		must(t, os.WriteFile(filepath.Join(dir, file), []byte(file), 0600))
	}
	r, e := ImportFiles(ctx, Options{Home: home, Spaces: []string{"docs"}}, []string{dir}, ImportOptions{Exclude: "*.en.md"})
	must(t, e)
	if r.Created != 1 {
		t.Fatal(r)
	}
	n, e := s.Draft(ctx, r.Items[0].ID, "project")
	must(t, e)
	if !s.ReviewableImport(ctx, n) {
		t.Fatal(n)
	}
	n.Content = "modified"
	changed, e := s.Revise(ctx, n.ID, n.Revision, n.Proposal, true)
	must(t, e)
	if s.ReviewableImport(ctx, changed) {
		t.Fatal("edited import eligible")
	}
	draft, e := s.Propose(ctx, Proposal{Content: "other"})
	must(t, e)
	if s.ReviewableImport(ctx, draft) {
		t.Fatal("untrusted draft eligible")
	}
}

func TestRerankSpaceGrant(t *testing.T) {
	ctx := t.Context()
	db := library(t, t.TempDir(), "demo")
	db.Config.Remote.Enabled = true
	must(t, db.SetSpaceGrant(ctx, "rerank", false))
	d := publish(t, db, Proposal{Content: "local"})
	n, e := db.Get(ctx, d.ID, "")
	must(t, e)
	if db.allowed(n, "embed") || !db.allowed(n, "rerank") {
		t.Fatal("grants not independent")
	}
	original := db.Config.Remote.Rerank
	db.Config.Remote.Rerank = "different"
	if db.allowed(n, "rerank") {
		t.Fatal("model changed")
	}
	db.Config.Remote.Rerank = original
	must(t, db.Authorize(ctx, n, "rerank", true))
	must(t, db.SetSpaceGrant(ctx, "rerank", true))
	must(t, db.SetSpaceGrant(ctx, "rerank", false))
	if db.allowed(n, "rerank") {
		t.Fatal("revoked note leaked")
	}
}

func TestContextFileCoverage(t *testing.T) {
	s := library(t, t.TempDir(), "api")
	publish(t, s, Proposal{Task: "T", Content: "one", Files: []string{"a"}})
	both := publish(t, s, Proposal{Task: "T", Content: "both", Files: []string{"a", "b"}})
	publish(t, s, Proposal{Task: "T", Content: "newer", Files: []string{"b"}})
	publish(t, s, Proposal{Task: "other", Pinned: true, Content: "excluded"})
	r, e := s.BuildContext(t.Context(), ContextOptions{Filter: NoteFilter{Task: "T"}, Files: []string{"a", "a", "b"}, Limit: 1})
	must(t, e)
	if len(r.Sources) != 1 || r.Sources[0].ID != both.ID || !r.Truncated {
		t.Fatal(r)
	}
}
