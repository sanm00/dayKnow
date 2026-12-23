package dayknow_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	dk "github.com/sanm00/dayKnow"
	"github.com/sanm00/dayKnow/internal/store"
)

func check(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}
func repo(t *testing.T) string {
	d := t.TempDir()
	check(t, exec.Command("git", "init", "-q", d).Run())
	return d
}
func manualLibrary(t *testing.T, home string) {
	t.Helper()
	s, err := store.Open(t.Context(), dk.Options{Home: home}, false)
	check(t, err)
	defer s.Close()
	check(t, s.UpdateConfig(t.Context(), "review.mode", "manual"))
}

func TestProjectMemory(t *testing.T) {
	ctx := t.Context()
	o := dk.Options{Home: t.TempDir(), WorkDir: repo(t)}
	check(t, dk.Init(ctx, o))
	manualLibrary(t, o.Home)

	c, e := dk.Open(ctx, o)
	check(t, e)
	defer c.Close()
	n, e := c.Propose(ctx, dk.Proposal{Content: "# 结论\nSQLite 支持跨会话长期记忆共享"})
	check(t, e)
	search := func(client *dk.Client, q string, count int) {
		t.Helper()
		hits, e := client.Search(ctx, dk.SearchOptions{Query: q})
		check(t, e)
		if len(hits) != count || count == 1 && hits[0].ID != n.ID {
			t.Fatalf("%s got %+v", q, hits)
		}
	}
	search(c, "记忆", 0)
	if _, e = c.Get(ctx, n.ID); !errors.Is(e, dk.ErrNotFound) {
		t.Fatal(e)
	}
	s, e := store.Open(ctx, o, false)
	check(t, e)
	defer s.Close()
	changed := n
	changed.Revision = "bad"
	if e = s.Approve(ctx, changed); !errors.Is(e, dk.ErrConflict) {
		t.Fatal(e)
	}
	check(t, s.Approve(ctx, n))
	search(c, "长期记忆 sqlite", 1)
	search(c, "忆", 1)
	search(c, "记忆长期", 0)
	res, e := c.BuildContext(ctx, dk.ContextOptions{Task: "长期", Budget: 46})
	check(t, e)
	if !res.Truncated || utf8.RuneCountInString(res.Markdown) != 46 || !strings.Contains(res.Markdown, n.ID) {
		t.Fatal(res)
	}
	other, e := dk.Open(ctx, dk.Options{Home: o.Home, WorkDir: repo(t)})
	check(t, e)
	defer other.Close()
	search(other, "记忆", 0)
	// A linked checkout points to a private gitdir with a shared commondir.
	linked := t.TempDir()
	private := filepath.Join(o.WorkDir, ".git", "worktrees", "second")
	check(t, os.MkdirAll(private, 0700))
	check(t, os.WriteFile(filepath.Join(private, "commondir"), []byte("../..\n"), 0600))
	check(t, os.WriteFile(filepath.Join(private, "HEAD"), []byte("ref: refs/heads/second\n"), 0600))
	check(t, os.WriteFile(filepath.Join(linked, ".git"), []byte("gitdir: "+private+"\n"), 0600))
	shared, e := dk.Open(ctx, dk.Options{Home: o.Home, WorkDir: linked})
	check(t, e)
	defer shared.Close()
	search(shared, "记忆", 1)
	paths, e := filepath.Glob(filepath.Join(o.Home, "notes", "*", n.ID+".md"))
	check(t, e)
	if len(paths) != 1 {
		t.Fatal(paths)
	}
	check(t, os.WriteFile(paths[0], []byte("tampered"), 0600))
	search(c, "记忆", 0)
	check(t, s.Index(ctx, "", true))
	search(c, "记忆", 0)
}

func TestScopesAndRebuild(t *testing.T) {
	ctx := t.Context()
	o := dk.Options{Home: t.TempDir(), WorkDir: t.TempDir()}
	s, e := store.Open(ctx, o, true)
	check(t, e)
	check(t, s.UpdateConfig(ctx, "review.mode", "manual"))
	if _, e = s.Propose(ctx, dk.Proposal{Content: "outside"}); !errors.Is(e, dk.ErrInvalid) {
		t.Fatal(e)
	}
	for _, scope := range []string{"global", "personal"} {
		n, e := s.Propose(ctx, dk.Proposal{Scope: scope, Content: "测试案例"})
		check(t, e)
		check(t, s.Approve(ctx, n))
	}
	check(t, s.Close())
	check(t, os.Remove(filepath.Join(o.Home, "index.sqlite")))
	s, e = store.Open(ctx, o, false)
	check(t, e)
	defer s.Close()
	check(t, s.Index(ctx, "", true))
	check(t, s.Index(ctx, "", false))
	hits, e := s.Search(ctx, dk.SearchOptions{Query: "测试"})
	check(t, e)
	if len(hits) != 1 || hits[0].Scope != "global" {
		t.Fatal(hits)
	}
	client, e := dk.Open(ctx, o)
	check(t, e)
	defer client.Close()
	if _, e = client.Search(ctx, dk.SearchOptions{Scope: "personal", Query: "测试"}); !errors.Is(e, dk.ErrInvalid) {
		t.Fatal(e)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, e = s.Search(cancelled, dk.SearchOptions{Query: "测试"}); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
}

func TestLifecycle(t *testing.T) {
	ctx := t.Context()
	o := dk.Options{Home: t.TempDir()}
	s, e := store.Open(ctx, o, true)
	check(t, e)
	check(t, s.UpdateConfig(ctx, "review.mode", "manual"))
	defer s.Close()
	c, e := dk.Open(ctx, o)
	check(t, e)
	defer c.Close()
	n, e := c.Propose(ctx, dk.Proposal{Scope: "global", Content: "old"})
	check(t, e)
	check(t, s.Approve(ctx, n))
	p := n.Proposal
	p.Content = "new"
	d, e := c.ProposeUpdate(ctx, n.ID, n.Revision, p)
	check(t, e)
	if _, e = c.ProposeUpdate(ctx, n.ID, n.Revision, p); !errors.Is(e, dk.ErrConflict) {
		t.Fatal(e)
	}
	check(t, s.Reject(ctx, d, "source?"))
	if e = s.Approve(ctx, d); !errors.Is(e, dk.ErrConflict) {
		t.Fatal(e)
	}
	old, e := c.Get(ctx, n.ID)
	check(t, e)
	if old.Content != "old" {
		t.Fatal(old)
	}
	d, e = s.Draft(ctx, n.ID, "")
	check(t, e)
	d, e = s.Revise(ctx, n.ID, d.Revision, p, true)
	check(t, e)
	check(t, s.Approve(ctx, d))
	if e = s.Move(ctx, n.ID, "", n.Revision, false); !errors.Is(e, dk.ErrConflict) {
		t.Fatal(e)
	}
	check(t, s.Move(ctx, n.ID, "", d.Revision, false))
	if _, e = c.Get(ctx, n.ID); !errors.Is(e, dk.ErrNotFound) {
		t.Fatal(e)
	}
	check(t, s.Move(ctx, n.ID, "", d.Revision, true))
	hits, e := c.Search(ctx, dk.SearchOptions{Query: "new"})
	check(t, e)
	if len(hits) != 1 {
		t.Fatal(hits)
	}
}

func TestPrivateUpdateWithImplicitScope(t *testing.T) {
	ctx := t.Context()
	o := dk.Options{Home: t.TempDir(), IncludePersonal: true}
	s, e := store.Open(ctx, o, true)
	check(t, e)
	check(t, s.UpdateConfig(ctx, "review.mode", "manual"))
	defer s.Close()
	n, e := s.Propose(ctx, store.Proposal{Scope: "personal", Content: "fixture"})
	check(t, e)
	check(t, s.Approve(ctx, n))
	c, e := dk.Open(ctx, o)
	check(t, e)
	defer c.Close()
	if _, e = c.ProposeUpdate(ctx, n.ID, n.Revision, dk.Proposal{Content: "replacement"}); !errors.Is(e, dk.ErrInvalid) {
		t.Fatal(e)
	}
}

func TestContextBudget(t *testing.T) {
	ctx := t.Context()
	s, e := store.Open(ctx, store.Options{Home: t.TempDir()}, true)
	check(t, e)
	check(t, s.UpdateConfig(ctx, "review.mode", "manual"))
	defer s.Close()
	for _, date := range []string{"2001-01-01", ""} {
		n, e := s.Propose(ctx, store.Proposal{Scope: "global", Title: "pinned " + date, Content: strings.Repeat("中文", 100), Pinned: true, ReviewAfter: date})
		check(t, e)
		check(t, s.Approve(ctx, n))
	}
	result, e := s.BuildContext(ctx, store.ContextOptions{Tokens: 30})
	check(t, e)
	if !result.Truncated || result.EstimatedTokens > 30 || !strings.Contains(result.Markdown, "pinned") || strings.Contains(result.Markdown, "2001") {
		t.Fatal(result)
	}
}

func TestConcurrentRevisions(t *testing.T) {
	ctx := t.Context()
	opts := dk.Options{Home: t.TempDir()}
	s, e := store.Open(ctx, opts, true)
	check(t, e)
	check(t, s.UpdateConfig(ctx, "review.mode", "manual"))
	defer s.Close()
	n, e := s.Propose(ctx, dk.Proposal{Content: "hello", Scope: "global"})
	check(t, e)
	check(t, s.Approve(ctx, n))
	errs := make(chan error, 8)
	for range cap(errs) {
		go func() {
			c, e := dk.Open(ctx, opts)
			if e == nil {
				defer c.Close()
				_, e = c.ProposeUpdate(ctx, n.ID, n.Revision, n.Proposal)
			}
			errs <- e
		}()
	}
	won := 0
	for range cap(errs) {
		e := <-errs
		if e == nil {
			won++
		} else if !errors.Is(e, dk.ErrConflict) {
			t.Fatal(e)
		}
	}
	if won != 1 {
		t.Fatalf("expected one writer, got %d", won)
	}
}
func BenchmarkKeyword(b *testing.B) {
	ctx := b.Context()
	s, e := store.Open(ctx, store.Options{Home: b.TempDir()}, true)
	if e != nil {
		b.Fatal(e)
	}
	defer s.Close()
	if err := s.UpdateConfig(ctx, "review.mode", "manual"); err != nil {
		b.Fatal(err)
	}
	for range 20 {
		n, e := s.Propose(ctx, dk.Proposal{Content: "SQLite 中文检索", Scope: "global"})
		if e != nil {
			b.Fatal(e)
		}
		if e = s.Approve(ctx, n); e != nil {
			b.Fatal(e)
		}
	}
	for b.Loop() {
		hits, e := s.Search(ctx, dk.SearchOptions{Query: "检索"})
		if e != nil || len(hits) != 10 {
			b.Fatal(e)
		}
	}
}

func TestImportSDK(t *testing.T) {
	ctx := t.Context()
	opts := dk.Options{Home: t.TempDir(), WorkDir: repo(t)}
	check(t, dk.Init(ctx, opts))
	c, e := dk.Open(ctx, opts)
	check(t, e)
	defer c.Close()
	check(t, os.WriteFile(filepath.Join(opts.WorkDir, "a.md"), []byte("source"), 0600))
	paths := []string{opts.WorkDir}
	if _, e = c.Import(ctx, paths, dk.ImportOptions{Scope: "personal"}); !errors.Is(e, dk.ErrInvalid) {
		t.Fatal(e)
	}
	results := make(chan dk.ImportReport, 2)
	for range 2 {
		go func() {
			r, e := c.Import(ctx, paths, dk.ImportOptions{})
			if e != nil {
				t.Error(e)
			}
			results <- r
		}()
	}
	a, b := <-results, <-results
	if a.Created+b.Created != 1 || a.Skipped+b.Skipped != 1 {
		t.Fatal(a, b)
	}
}

func TestExplicitSpaces(t *testing.T) {
	ctx := t.Context()
	home, repoA, repoB := t.TempDir(), repo(t), repo(t)
	t.Chdir(repoA)
	check(t, dk.Init(ctx, dk.Options{Home: home}))
	manualLibrary(t, home)

	open := func(global bool, spaces ...string) *store.Store {
		s, err := store.Open(ctx, dk.Options{Home: home, Spaces: spaces, IncludeDefault: global}, false)
		check(t, err)
		t.Cleanup(func() { s.Close() })
		return s
	}
	publish := func(s *store.Store, scope, body string) string {
		n, err := s.Propose(ctx, dk.Proposal{Scope: scope, Content: "sharedword " + body})
		check(t, err)
		check(t, s.Approve(ctx, n))
		return n.ID
	}
	g := open(false)
	if _, err := g.Propose(ctx, dk.Proposal{Content: "no automatic selection"}); !errors.Is(err, dk.ErrInvalid) {
		t.Fatal(err)
	}
	global := publish(g, "global", "common")
	publish(g, "personal", "secret")
	legacy := publish(open(false, "."), "", "legacy")
	web := publish(open(false, "web"), "", "frontend")
	api := publish(open(false, "api"), "", "backend")
	t.Chdir(repoB)
	t.Setenv("GIT_DIR", filepath.Join(repoB, ".git"))
	for _, tc := range []struct {
		s    *store.Store
		want []string
	}{
		{open(false), []string{global}},
		{open(false, repoA), []string{legacy}},
		{open(false, "."), nil},
		{open(false, "web"), []string{web}},
		{open(false, "web", "api"), []string{web, api}},
		{open(true, "web", "api", "web"), []string{web, api, global}},
	} {
		hits, err := tc.s.Search(ctx, dk.SearchOptions{Query: "sharedword"})
		check(t, err)
		if len(hits) != len(tc.want) {
			t.Fatalf("got %v want %v", hits, tc.want)
		}
		res, err := tc.s.BuildContext(ctx, dk.ContextOptions{Task: "sharedword"})
		check(t, err)
		for _, id := range tc.want {
			if !strings.Contains(res.Markdown, id) {
				t.Fatal(res)
			}
		}
		if len(tc.want) > 1 {
			for _, label := range []string{"space=web", "space=api"} {
				if !strings.Contains(res.Markdown, label) {
					t.Fatal(res)
				}
			}
			if _, err = tc.s.Propose(ctx, dk.Proposal{Content: "ambiguous"}); !errors.Is(err, dk.ErrInvalid) {
				t.Fatal(err)
			}
			if _, err = tc.s.Import(ctx, []string{"."}, dk.ImportOptions{DryRun: true}); !errors.Is(err, dk.ErrInvalid) {
				t.Fatal(err)
			}
		}
	}
	for _, sel := range []string{"", " ", t.TempDir(), "./missing"} {
		if _, err := dk.Open(ctx, dk.Options{Home: home, Spaces: []string{sel}}); !errors.Is(err, dk.ErrInvalid) {
			t.Fatal(sel, err)
		}
	}
}

func TestEmbeddingWithoutGrant(t *testing.T) {
	ctx := t.Context()
	o := dk.Options{Home: t.TempDir(), Spaces: []string{"web"}}
	check(t, dk.Init(ctx, o))
	client, e := dk.Open(ctx, o)
	check(t, e)
	defer client.Close()
	_, e = client.Propose(ctx, dk.Proposal{Scope: "project", Content: "# Pending\nSynthetic example"})
	check(t, e)
	stats, e := client.EmbeddingProgress(ctx)
	check(t, e)
	if stats.Authorized || stats.Name != "web" {
		t.Fatalf("%+v", stats)
	}
	r, e := client.Embed(ctx, dk.EmbedOptions{Workers: 2, BatchSize: 8, Rate: 4, Retries: 2})
	check(t, e)
	if r.Total != 0 || r.Requests != 0 {
		t.Fatalf("%+v", r)
	}
}

func TestTaskMemoryAcrossSessions(t *testing.T) {
	ctx := t.Context()
	opts := dk.Options{Home: t.TempDir(), Spaces: []string{"api"}}
	if e := dk.Init(ctx, opts); e != nil {
		t.Fatal(e)
	}

	manualLibrary(t, opts.Home)
	open := func() *dk.Client {
		c, e := dk.Open(ctx, opts)
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { c.Close() })
		return c
	}
	client := open()
	n, e := client.Propose(ctx, dk.Proposal{Content: "# DayKnow\n## Quick start\ndk init", Task: "T42", Tags: []string{"guide"}})
	if e != nil {
		t.Fatal(e)
	}
	req := dk.ContextOptions{Filter: dk.NoteFilter{Task: "T42"}, Limit: 1}
	if r, e := client.BuildContext(ctx, req); e != nil || len(r.Sources) != 0 {
		t.Fatal(r, e)
	}
	client.Close()
	human, e := store.Open(ctx, opts, false)
	if e != nil {
		t.Fatal(e)
	}
	defer human.Close()
	if e = human.Approve(ctx, n); e != nil {
		t.Fatal(e)
	}
	next := open()
	r, e := next.BuildContext(ctx, req)
	if e != nil || len(r.Sources) != 1 {
		t.Fatal(r, e)
	}
	guide, e := next.BuildContext(ctx, dk.ContextOptions{Task: "how to use daykown"})
	if e != nil || !strings.Contains(guide.Markdown, "dk init") {
		t.Fatal(guide, e)
	}
	ref := r.Sources[0]
	current, e := next.VerifyCitation(ctx, ref)
	if e != nil || current.ID != n.ID {
		t.Fatal(current, e)
	}
	hits, e := next.LocalSearch(ctx, dk.SearchOptions{Query: "daykown", Filter: req.Filter})
	if e != nil || len(hits) != 1 {
		t.Fatal(hits, e)
	}
	current.Content = "replacement"
	d, e := next.ProposeUpdate(ctx, current.ID, current.Revision, current.Proposal)
	if e != nil {
		t.Fatal(e)
	}
	if e = human.Approve(ctx, d); e != nil {
		t.Fatal(e)
	}
	if _, e = next.VerifyCitation(ctx, ref); !errors.Is(e, dk.ErrConflict) {
		t.Fatal(e)
	}
}
