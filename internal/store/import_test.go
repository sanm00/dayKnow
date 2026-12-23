package store

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestImportBatch(t *testing.T) {
	ctx := t.Context()
	root := t.TempDir()
	home := filepath.Join(root, "library")
	opt := Options{Home: home, WorkDir: root}
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	s, e := Open(ctx, opt, true)
	check(e)
	defer s.Close()
	check(s.UpdateConfig(ctx, "review.mode", "manual"))
	writeFile := func(name, content string) string {
		p := filepath.Join(root, name)
		check(os.MkdirAll(filepath.Dir(p), 0700))
		check(os.WriteFile(p, []byte(content), 0600))
		return p
	}
	raw := "---\r\ntitle: 缓存\r\ntype: guide\r\ntags: [go, sql]\r\nid: unsafe\r\nscope: personal\r\npinned: true\r\n---\r\n正文"
	file := writeFile("a/test.MD", raw)
	writeFile("copy.markdown", raw)
	writeFile(".hidden/x.md", "hidden")
	writeFile("ignore.txt", "ignore")
	check(os.Symlink(file, filepath.Join(root, "link.md")))
	options := ImportOptions{Scope: "global", Tags: []string{"sql", "extra"}, DryRun: true}
	run := func(o ImportOptions) ImportReport {
		r, e := ImportFiles(ctx, opt, []string{root}, o)
		check(e)
		return r
	}
	r := run(options)
	if !r.DryRun || r.Created != 1 || r.Skipped != 1 || len(r.Items) != 2 {
		t.Fatal(r)
	}
	if _, e = os.Stat(filepath.Join(home, "drafts")); !errors.Is(e, os.ErrNotExist) {
		t.Fatal(e)
	}
	if r = run(ImportOptions{Scope: "global", Shallow: true, DryRun: true}); len(r.Items) != 1 {
		t.Fatal(r)
	}
	options.DryRun = false
	r = run(options)
	if r.Created != 1 || r.Skipped != 1 {
		t.Fatal(r)
	}
	n, e := s.Draft(ctx, r.Items[0].ID, "global")
	check(e)
	if n.Title != "缓存" || n.Source != "a/test.MD" || n.Type != "guide" || n.Scope != "global" || n.Pinned || n.ID == "unsafe" || n.Content != raw || !reflect.DeepEqual(n.Tags, []string{"go", "sql", "extra"}) {
		t.Fatal(n)
	}
	if r = run(options); r.Skipped != 2 {
		t.Fatal(r)
	}
	if hits, e := s.Search(ctx, SearchOptions{Query: "正文"}); e != nil || len(hits) != 0 {
		t.Fatal(hits, e)
	}
	check(s.Approve(ctx, n))
	// The duplicate is a separate path. Only re-import the original for updates.
	changed := "# 修订\n更新内容"
	writeFile("a/test.MD", changed)
	update := func() ImportReport { r, e := s.Import(ctx, []string{file}, options); check(e); return r }
	if r = update(); r.Revised != 1 || r.Items[0].ID != n.ID {
		t.Fatal(r)
	}
	d, e := s.Draft(ctx, n.ID, "global")
	check(e)
	if d.Base != n.Revision || d.Content != changed {
		t.Fatal(d)
	}
	old, e := s.Get(ctx, n.ID, "global")
	check(e)
	if old.Content != raw {
		t.Fatal(old)
	}
	writeFile("a/test.MD", "more")
	if r = update(); r.Failed != 1 {
		t.Fatal(r)
	}
	check(s.Approve(ctx, d))
	check(s.Move(ctx, d.ID, "global", d.Revision, false))
	if r = update(); r.Failed != 1 {
		t.Fatal(r)
	}
	data, e := os.ReadFile(file)
	check(e)
	if string(data) != "more" {
		t.Fatal("source changed")
	}
}
func TestImportFailures(t *testing.T) {
	ctx := t.Context()
	root := t.TempDir()
	s, e := Open(ctx, Options{Home: t.TempDir(), WorkDir: root}, true)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	for file, data := range map[string]string{"good.md": "# Good", "empty.md": " ", "broken.md": "---\ntags: [\n---\nbad", "bad.md": "\xff"} {
		if e = os.WriteFile(filepath.Join(root, file), []byte(data), 0600); e != nil {
			t.Fatal(e)
		}
	}
	if _, e = s.Import(ctx, []string{root}, ImportOptions{}); !errors.Is(e, ErrInvalid) {
		t.Fatal(e)
	}
	r, e := s.Import(ctx, []string{root, s.home}, ImportOptions{Scope: "personal"})
	if e != nil || r.Created != 1 || r.Failed != 4 {
		t.Fatal(r, e)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, e = s.Import(cancelled, []string{root}, ImportOptions{Scope: "global"}); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
}

func TestImportMetadata(t *testing.T) {
	for _, input := range []string{"---\n---\n", "---\ntitle: only\n---", "\x00"} {
		if _, e := parseImport([]byte(input), "empty.md", ImportOptions{}); e == nil {
			t.Fatal("expected invalid input")
		}
	}
	p, e := parseImport([]byte("---\ntags: a,b\ntype: note\n---\nBody"), "nested/fallback.md", ImportOptions{Type: "guide", Tags: []string{"b", "c"}})
	if e != nil || p.Title != "fallback" || p.Type != "guide" || !reflect.DeepEqual(p.Tags, []string{"a", "b", "c"}) {
		t.Fatal(p, e)
	}
}

func TestImportDistinctPaths(t *testing.T) {
	ctx := t.Context()
	root := t.TempDir()
	opts := Options{Home: t.TempDir(), WorkDir: root}
	s, e := Open(ctx, opts, true)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	paths := []string{filepath.Join(root, "a.md"), filepath.Join(root, "b.md")}
	for _, p := range paths {
		if e = os.WriteFile(p, []byte("Hello"), 0600); e != nil {
			t.Fatal(e)
		}
	}
	o := ImportOptions{Scope: "global", AllowDuplicates: true}
	r, e := ImportFiles(ctx, opts, paths, o)
	if e != nil || r.Created != 2 || r.Items[0].ID == r.Items[1].ID {
		t.Fatal(r, e)
	}
	r, e = ImportFiles(ctx, opts, paths, o)
	if e != nil || r.Skipped != 2 {
		t.Fatal(r, e)
	}
}
