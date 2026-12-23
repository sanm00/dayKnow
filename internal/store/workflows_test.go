package store

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func must(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}
func library(t *testing.T, home string, spaces ...string) *Store {
	t.Helper()
	db, e := Open(t.Context(), Options{Home: home, Spaces: spaces}, true)
	must(t, e)
	t.Cleanup(func() { db.Close() })
	// Lifecycle fixtures exercise the explicit draft -> human approval path.
	if db.Config.Review.Mode != "manual" {
		must(t, db.UpdateConfig(t.Context(), "review.mode", "manual"))
	}
	return db
}
func publish(t *testing.T, s *Store, p Proposal) Note {
	t.Helper()
	n, e := s.Propose(t.Context(), p)
	must(t, e)
	must(t, s.Approve(t.Context(), n))
	return n
}
func TestCatalogAndSync(t *testing.T) {
	ctx := t.Context()
	home := t.TempDir()
	src := t.TempDir()
	admin := library(t, home)
	old := library(t, home, "测试")
	path := filepath.Join(src, "a.md")
	must(t, os.WriteFile(path, []byte("# 登录流程"), 0600))
	opts := ImportOptions{Sync: true, Tags: []string{"auth"}}
	r, e := old.Import(ctx, []string{src}, opts)
	must(t, e)
	if r.Created != 1 {
		t.Fatal(r)
	}
	first, e := old.Draft(ctx, r.Items[0].ID, "")
	must(t, e)
	must(t, old.Approve(ctx, first))
	info, e := old.Details(ctx)
	must(t, e)
	if info.Notes != 1 || info.Drafts != 0 {
		t.Fatal(info)
	}
	must(t, admin.ChangeSpace(ctx, "rename", "测试", "api"))
	if _, e = old.List(ctx, "", false); !errors.Is(e, ErrConflict) {
		t.Fatal("stale client", e)
	}
	clean := library(t, home, "测试")
	if _, e = clean.Get(ctx, first.ID, ""); !errors.Is(e, ErrNotFound) {
		t.Fatal(e)
	}
	publish(t, clean, Proposal{Content: "unrelated"})
	if e = admin.ChangeSpace(ctx, "rename", "api", "测试"); !errors.Is(e, ErrConflict) {
		t.Fatal(e)
	}
	api := library(t, home, "api")
	r, e = api.Import(ctx, nil, ImportOptions{Sync: true})
	must(t, e)
	if r.Skipped != 1 {
		t.Fatal(r)
	}
	must(t, os.WriteFile(path, []byte("# 登录流程更新"), 0600))
	must(t, os.WriteFile(filepath.Join(src, "b.md"), []byte("new"), 0600))
	for _, preview := range []bool{true, false} {
		r, e = api.Import(ctx, nil, ImportOptions{Sync: true, DryRun: preview})
		must(t, e)
		if r.Revised != 1 || r.Created != 1 || r.Items[0].ID != first.ID {
			t.Fatal(r)
		}
	}
	n, e := api.Draft(ctx, first.ID, "")
	must(t, e)
	if len(n.Tags) != 1 || n.Tags[0] != "auth" {
		t.Fatal(n)
	}
	must(t, admin.ChangeSpace(ctx, "rm", "api", ""))
	if _, e = api.Search(ctx, SearchOptions{Query: "登录"}); !errors.Is(e, ErrConflict) {
		t.Fatal(e)
	}
	hidden, e := admin.Inventory(ctx, true, false)
	must(t, e)
	if len(hidden) != 1 || hidden[0].Name != "api" || hidden[0].Drafts != 2 {
		t.Fatal(hidden)
	}
	must(t, admin.ChangeSpace(ctx, "restore", "api", ""))
	hits, e := api.Search(ctx, SearchOptions{Query: "登录"})
	must(t, e)
	if len(hits) != 1 || hits[0].ID != first.ID {
		t.Fatal(hits)
	}
}
func TestBackupAndLinks(t *testing.T) {
	ctx := t.Context()
	home := t.TempDir()
	admin := library(t, home)
	a := library(t, home, "web")
	b := library(t, home, "api")
	n := publish(t, a, Proposal{Content: "前端鉴权", Tags: []string{"auth"}})
	ref := "[[" + n.ID + "]]"
	publish(t, b, Proposal{Content: "后端 " + ref})
	publish(t, b, Proposal{Content: "令牌", Tags: []string{"auth"}})
	publish(t, admin, Proposal{Scope: "personal", Content: "private " + ref})
	r, e := a.Links(ctx, n.ID, "")
	must(t, e)
	if len(r.Backlinks) != 0 {
		t.Fatal(r)
	}
	dir := t.TempDir()
	backup := filepath.Join(dir, "backup")
	dst := filepath.Join(dir, "copy")
	must(t, admin.Backup(ctx, backup))
	if _, e = os.Stat(filepath.Join(backup, "index.sqlite")); !os.IsNotExist(e) {
		t.Fatal(e)
	}
	if e = Restore(ctx, backup, home); e == nil {
		t.Fatal("overwrite")
	}
	must(t, Restore(ctx, backup, dst))
	db := library(t, dst, "web", "api")
	r, e = db.Links(ctx, n.ID, "")
	must(t, e)
	if len(r.Backlinks) != 1 || len(r.Related) != 1 || r.Backlinks[0].Content != "" {
		t.Fatal(r)
	}
	r, e = db.Links(ctx, r.Backlinks[0].ID, "")
	must(t, e)
	if len(r.Outgoing) != 1 || r.Outgoing[0].ID != n.ID {
		t.Fatal(r)
	}
	hits, e := db.Search(ctx, SearchOptions{Query: "鉴权"})
	must(t, e)
	if len(hits) != 1 || hits[0].ID != n.ID {
		t.Fatal(hits)
	}
	hits, e = library(t, dst).Search(ctx, SearchOptions{Scope: "personal", Query: "private"})
	must(t, e)
	if len(hits) != 1 {
		t.Fatal(hits)
	}
	export := filepath.Join(dir, "out")
	count, e := a.Export(ctx, "", export)
	must(t, e)
	data, e := os.ReadFile(filepath.Join(export, n.ID+".md"))
	must(t, e)
	if count != 1 || string(data) != n.Content {
		t.Fatal(count, string(data))
	}
	must(t, os.Symlink(home, filepath.Join(backup, "notes", "link")))
	if e = Restore(ctx, backup, filepath.Join(dir, "unsafe")); e == nil {
		t.Fatal("symlink followed")
	}
}
func TestClaimLegacy(t *testing.T) {
	ctx := t.Context()
	home := t.TempDir()
	db := library(t, home, "legacy")
	publish(t, db, Proposal{Content: "existing"})
	must(t, os.Remove(filepath.Join(home, "spaces.json")))
	admin := library(t, home)
	must(t, admin.ChangeSpace(ctx, "claim", "legacy", ""))
	rows, e := admin.Inventory(ctx, false, false)
	must(t, e)
	if len(rows) != 2 || rows[1].Name != "legacy" || rows[1].Notes != 1 {
		t.Fatal(rows)
	}
}

func TestRepairAndIsolation(t *testing.T) {
	ctx := t.Context()
	home := t.TempDir()
	db := library(t, home, "repair")
	untouched := library(t, home, "unrelated")
	other := publish(t, untouched, Proposal{Content: "another scope"})
	n := publish(t, db, Proposal{Content: "reviewed body"})
	_, e := db.db.ExecContext(ctx, "INSERT INTO docs SELECT * FROM docs WHERE owner=?", n.owner)
	must(t, e)
	must(t, db.Index(ctx, "", false))
	checkRows := func(want int) {
		var got int
		must(t, db.db.QueryRow("SELECT count(*) FROM docs WHERE owner=?", n.owner).Scan(&got))
		if got != want {
			t.Fatalf("rows %d want %d", got, want)
		}
	}
	checkRows(1)
	must(t, db.Move(ctx, n.ID, "", n.Revision, false))
	checkRows(0)
	must(t, db.Move(ctx, n.ID, "", n.Revision, true))
	checkRows(1)
	path := db.path("notes", n.owner, n.ID)
	raw, e := os.ReadFile(path)
	must(t, e)
	must(t, os.WriteFile(path, append(raw, '!'), 0600))
	must(t, db.Index(ctx, "", false))
	checkRows(0)
	must(t, os.WriteFile(path, raw, 0600))
	must(t, db.Index(ctx, "", true))
	checkRows(1)
	h, e := untouched.Search(ctx, SearchOptions{Query: "another"})
	must(t, e)
	if len(h) != 1 || h[0].ID != other.ID {
		t.Fatal(h)
	}
}

func TestRecoveryWithoutIndex(t *testing.T) {
	ctx := t.Context()
	home := t.TempDir()
	s, e := Open(ctx, Options{Home: home}, true)
	must(t, e)
	must(t, s.UpdateConfig(ctx, "review.mode", "manual"))
	n := publish(t, s, Proposal{Scope: "global", Content: "SQLite recovery"})
	must(t, s.Close())
	must(t, os.WriteFile(filepath.Join(home, "index.sqlite"), []byte("broken index file"), 0600))
	root := t.TempDir()
	backup := filepath.Join(root, "backup")
	must(t, BackupLibrary(ctx, Options{Home: home}, backup))
	restored := filepath.Join(root, "restored")
	must(t, Restore(ctx, backup, restored))
	db := library(t, restored)
	must(t, db.CheckIndex(ctx))
	hits, e := db.Search(ctx, SearchOptions{Query: "recovery"})
	must(t, e)
	if len(hits) != 1 || hits[0].ID != n.ID {
		t.Fatal(hits)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	failed := filepath.Join(root, "failed")
	if !errors.Is(Restore(cancelled, backup, failed), context.Canceled) {
		t.Fatal("ignored cancellation")
	}
	must(t, os.WriteFile(filepath.Join(backup, "notes", "global", n.ID+".md"), []byte("changed"), 0600))
	if !errors.Is(Restore(ctx, backup, failed), ErrConflict) {
		t.Fatal("accepted modified note")
	}
	if _, e = os.Stat(failed); !os.IsNotExist(e) {
		t.Fatal("incomplete restore left behind")
	}
}
