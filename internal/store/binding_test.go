package store

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestProjectBindings(t *testing.T) {
	ctx := t.Context()
	s := library(t, t.TempDir())
	dir := t.TempDir()
	git := func(root string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
		if data, e := cmd.CombinedOutput(); e != nil {
			t.Fatal(e, string(data))
		}
	}
	repo := filepath.Join(dir, "Alpha")
	git(dir, "init", "-q", repo)
	git(repo, "-c", "user.name=Fixture", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-qm", "initial")
	worktree := filepath.Join(dir, "linked")
	git(repo, "worktree", "add", "--detach", "-q", worktree)
	sub := filepath.Join(repo, "sub")
	must(t, os.Mkdir(sub, 0700))
	alias := filepath.Join(dir, "alias")
	must(t, os.Symlink(sub, alias))
	must(t, s.ChangeSpace(ctx, "create", "alpha", ""))
	must(t, s.ChangeSpace(ctx, "create", "beta", ""))
	resolve := func(dir string) ProjectBinding {
		p, e := s.Project(ctx, dir)
		must(t, e)
		return p
	}
	p := resolve(sub)
	if p.Status != "unbound" || p.Candidate != "alpha" || p.Space != "" {
		t.Fatal(p)
	}
	must(t, s.Bind(ctx, sub, "alpha"))
	p = resolve(repo)
	if p.Status != "bound" || p.Selector != "alpha" || p.Revision == "" {
		t.Fatal(p)
	}
	for _, d := range []string{worktree, sub, alias} {
		if r := resolve(d); r.Key != p.Key || r.Selector != p.Selector {
			t.Fatal(r)
		}
	}
	for _, d := range []string{filepath.Join(dir, "other", "Alpha"), filepath.Join(sub, "nested")} {
		git(dir, "init", "-q", d)
		if r := resolve(d); r.Status != "unbound" || r.Key == p.Key {
			t.Fatal(r)
		}
	}
	if err := s.Bind(ctx, repo, "beta"); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	old, e := s.CheckedView(ctx, p.Selector, p.Revision, p.Key)
	must(t, e)
	must(t, s.ChangeSpace(ctx, "rename", "alpha", "renamed"))
	must(t, s.ChangeSpace(ctx, "create", "alpha", ""))
	if resolve(sub).Space != "renamed" {
		t.Fatal(resolve(sub))
	}
	if _, e = old.Propose(ctx, Proposal{Content: "wrong"}); !errors.Is(e, ErrConflict) {
		t.Fatal(e)
	}
	if _, e = s.CheckedView(ctx, "alpha", p.Revision, p.Key); !errors.Is(e, ErrConflict) {
		t.Fatal(e)
	}
	p = resolve(repo)
	must(t, s.ChangeSpace(ctx, "rm", "renamed", ""))
	if resolve(sub).Status != "unavailable" {
		t.Fatal(resolve(sub))
	}
	must(t, s.ChangeSpace(ctx, "restore", "renamed", ""))
	if _, e = s.CheckedView(ctx, p.Selector, p.Revision, p.Key); !errors.Is(e, ErrConflict) {
		t.Fatal(e)
	}
	p = resolve(sub)
	selected, e := s.CheckedView(ctx, p.Selector, p.Revision, p.Key)
	must(t, e)
	must(t, s.Bind(ctx, worktree, ""))
	if _, e = selected.Propose(ctx, Proposal{Content: "stale"}); !errors.Is(e, ErrConflict) {
		t.Fatal(e)
	}
	must(t, s.Bind(ctx, dir, "beta"))
	if resolve(filepath.Join(dir, "other")).Space != "beta" || resolve(repo).Space != "" {
		t.Fatal("wrong parent")
	}
}

func TestRetireCommon(t *testing.T) {
	ctx := t.Context()
	s := library(t, t.TempDir())
	must(t, s.ChangeSpace(ctx, "create", "common", ""))
	c, e := s.catalog()
	must(t, e)
	k, e := c.key("common")
	must(t, e)
	for _, dir := range []string{"notes", "drafts", "history", "grants", "approvals", "imports", "trash", "deleting"} {
		p := s.path(dir, k, "sentinel")
		must(t, writeNew(p, []byte("fixture")))
		if e = s.RetireCommon(ctx, false); !errors.Is(e, ErrConflict) {
			t.Fatal(dir, e)
		}
		must(t, os.Remove(p))
	}
	must(t, saveJSON(s.decisionPath(k), decisions{}))
	must(t, s.RetireCommon(ctx, true))
	_, e = s.HubView(ctx, "common")
	must(t, e)
	must(t, s.RetireCommon(ctx, false))
	if _, e = s.HubView(ctx, "common"); e == nil {
		t.Fatal("common still visible")
	}
	if rows, e := s.HubSpaces(ctx, true); e != nil || len(rows) > 0 {
		t.Fatal(rows, e)
	}
	if rows, e := s.HubSpaces(ctx, false); e != nil || len(rows) != 1 || rows[0].Space != "default" {
		t.Fatal(rows, e)
	}
}

func TestOwnershipBoundaries(t *testing.T) {
	ctx := context.Background()
	s := library(t, t.TempDir(), "sample")
	must(t, s.UpdateConfig(ctx, "review.mode", "smart"))
	n, e := s.ProposeAgent(ctx, Proposal{Content: "# Shared\nretry_count=3", Pinned: true})
	must(t, e)
	if n.Owner != "user" || n.Origin != "agent" {
		t.Fatal(n)
	}
	a, e := s.ProposeAgent(ctx, Proposal{ValueAssessment: fixtureAssessment(), Owner: "agent", Content: n.Content, Pinned: true})
	must(t, e)
	if a.ID == n.ID || a.Status != "published" {
		t.Fatal(a)
	}
	hits, _, _, e := s.Guided(ctx, SearchOptions{Query: "Shared"}, false)
	must(t, e)
	if len(hits) != 2 {
		t.Fatal(hits)
	}
	if _, e = s.ProposeAgent(ctx, Proposal{Content: n.Content, Owner: "all"}); !errors.Is(e, ErrInvalid) {
		t.Fatal(e)
	}
	if _, e = s.ReviseAgent(ctx, a.ID, a.Revision, Proposal{Content: "bad", Owner: "user"}); !errors.Is(e, ErrInvalid) {
		t.Fatal(e)
	}
	if e = s.Replace(ctx, n, a, false); !errors.Is(e, ErrInvalid) {
		t.Fatal(e)
	}
	a, e = s.ReviseAgent(ctx, a.ID, a.Revision, Proposal{Content: "# Shared\nretry_count=9", Pinned: true})
	must(t, e)
	if a.Status != "published" || a.Owner != "agent" {
		t.Fatal(a)
	}
	brief, e := s.BuildContext(ctx, ContextOptions{Filter: NoteFilter{Owner: "user"}, Limit: 1})
	must(t, e)
	if len(brief.Sources) != 1 || brief.Sources[0].Owner != "user" || brief.Sources[0].ID != n.ID || strings.Contains(brief.Markdown, "count=9") {
		t.Fatal(brief)
	}
	// Emulate a pre-ownership note with an intact approval hash.
	raw, e := os.ReadFile(s.path("notes", n.owner, n.ID))
	must(t, e)
	legacy := []byte(strings.Replace(string(raw), "owner: user\n", "", 1))
	must(t, write(s.path("notes", n.owner, n.ID), legacy, true))
	must(t, write(s.path("approvals", n.owner, n.ID), []byte(hash(legacy)), true))
	old, e := s.Get(ctx, n.ID, "")
	must(t, e)
	if old.Owner != "unknown" || !(NoteFilter{Owner: "user", IncludeUnassigned: true}).Match(old) || (NoteFilter{Owner: "user"}).Match(old) {
		t.Fatal(old)
	}
}
