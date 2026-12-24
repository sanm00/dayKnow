package dayknow_test

import (
	"errors"
	"sync"
	"testing"

	dk "github.com/sanm00/dayKnow"
	"github.com/sanm00/dayKnow/internal/store"
)

func TestHubViews(t *testing.T) {
	ctx, home := t.Context(), t.TempDir()
	admin, err := store.Open(ctx, dk.Options{Home: home}, true)
	check(t, err)
	defer admin.Close()
	hub, err := dk.OpenHub(ctx, home)
	check(t, err)
	defer hub.Close()
	all, err := hub.View(ctx, "")
	check(t, err)
	_, err = all.Propose(ctx, dk.Proposal{Scope: "global", Content: "merged"})
	if !errors.Is(err, dk.ErrInvalid) {
		t.Fatalf("merged write: %v", err)
	}
	check(t, all.Close())
	private, err := admin.Propose(ctx, dk.Proposal{Scope: "personal", Content: "synthetic canary"})
	check(t, err)
	if private.Status != "published" {
		t.Fatal(private.Status)
	}
	if _, err := all.Get(ctx, private.ID); !errors.Is(err, dk.ErrNotFound) {
		t.Fatal(err)
	}
	for _, name := range []string{"default", "global", "space=default", "common", "测试"} {
		check(t, admin.ChangeSpace(ctx, "create", name, ""))
	}
	spaces, err := hub.Spaces(ctx)
	check(t, err)
	if len(spaces) != 6 {
		t.Fatal(spaces)
	}
	seen := map[string]bool{}
	for _, sp := range spaces {
		if seen[sp.Space] {
			t.Fatal("ambiguous", spaces)
		}
		seen[sp.Space] = true
		one, err := hub.View(ctx, sp.Space)
		check(t, err)
		scope := "project"
		if sp.Space == "default" {
			scope = "global"
		}
		n, err := one.ProposeTask(ctx, dk.Proposal{Scope: scope, Task: "same", Content: "# Same\nSynthetic"})
		check(t, err)
		if n.Status != "published" || n.Location() != sp.Source || n.Action != "created" {
			t.Fatal(n, sp)
		}
	}
	for _, bad := range []string{"missing", "personal", "global", ".", "../common", " common", "*"} {
		if _, err = hub.View(ctx, bad); !errors.Is(err, dk.ErrInvalid) {
			t.Fatal(bad, err)
		}
	}
	old, err := hub.View(ctx, "common")
	check(t, err)
	check(t, admin.ChangeSpace(ctx, "rename", "common", "new"))
	check(t, admin.ChangeSpace(ctx, "create", "common", ""))
	_, err = old.Propose(ctx, dk.Proposal{Content: "stale"})
	if !errors.Is(err, dk.ErrConflict) {
		t.Fatal("stale write", err)
	}
	renamed, err := hub.View(ctx, "new")
	check(t, err)
	check(t, admin.ChangeSpace(ctx, "rm", "new", ""))
	if _, err := renamed.Propose(ctx, dk.Proposal{Content: "archived"}); !errors.Is(err, dk.ErrConflict) {
		t.Fatal("archived write", err)
	}
	_, err = renamed.List(ctx)
	if !errors.Is(err, dk.ErrConflict) {
		t.Fatal("stale read", err)
	}
	if _, err = hub.View(ctx, "new"); !errors.Is(err, dk.ErrInvalid) {
		t.Fatal("archive visible", err)
	}
	check(t, admin.ChangeSpace(ctx, "restore", "new", ""))
	fresh, err := hub.View(ctx, "")
	check(t, err)
	notes, err := fresh.List(ctx)
	check(t, err)
	if len(notes) != 6 {
		t.Fatal(len(notes))
	}
}

func TestHubConcurrentClients(t *testing.T) {
	ctx, home := t.Context(), t.TempDir()
	admin, err := store.Open(ctx, dk.Options{Home: home}, true)
	check(t, err)
	defer admin.Close()
	a, err := dk.OpenHub(ctx, home)
	check(t, err)
	defer a.Close()
	b, err := dk.OpenHub(ctx, home)
	check(t, err)
	defer b.Close()
	check(t, admin.ChangeSpace(ctx, "create", "team", ""))
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			h := []*dk.Hub{a, b}[i%2]
			view, err := h.View(ctx, "team")
			if err != nil {
				t.Error(err)
				return
			}
			n, err := view.ProposeTask(ctx, dk.Proposal{Content: "# Shared\nFixture", Task: "same"})
			if err != nil || n.Space != "team" {
				t.Error(n, err)
			}
		})
	}
	wg.Wait()
	view, err := b.View(ctx, "")
	check(t, err)
	rows, err := view.List(ctx)
	check(t, err)
	if len(rows) != 1 {
		t.Fatal(rows)
	}
}

func TestHubSpaceManagement(t *testing.T) {
	ctx, home := t.Context(), t.TempDir()
	check(t, dk.Init(ctx, dk.Options{Home: home}))
	a, err := dk.OpenHub(ctx, home)
	check(t, err)
	defer a.Close()
	b, err := dk.OpenHub(ctx, home)
	check(t, err)
	defer b.Close()
	for _, action := range []string{"rm", "delete", "claim", "authorize", "approve"} {
		if _, err = a.ChangeSpace(ctx, action, "demo", "", ""); !errors.Is(err, dk.ErrInvalid) {
			t.Fatal(action, err)
		}
	}
	// Independent clients race on a single name. Only one creation commits.
	results := make(chan error, 8)
	for i := range cap(results) {
		go func() {
			_, err := []*dk.Hub{a, b}[i%2].ChangeSpace(ctx, "create", "测试", "", "")
			results <- err
		}()
	}
	winners := 0
	for range cap(results) {
		err := <-results
		if err == nil {
			winners++
		} else if !errors.Is(err, dk.ErrConflict) {
			t.Fatal(err)
		}
	}
	if winners != 1 {
		t.Fatal(winners)
	}
	spaces, err := a.Spaces(ctx)
	check(t, err)
	if len(spaces) != 2 || spaces[0].Space != "测试" || spaces[0].Revision == "" {
		t.Fatal(spaces)
	}
	old := spaces[0]
	moved, err := a.ChangeSpace(ctx, "rename", old.Space, old.Revision, "next")
	check(t, err)
	fresh, err := b.ChangeSpace(ctx, "create", old.Space, "", "")
	check(t, err)
	if old.Revision == fresh.Revision {
		t.Fatal("identity reused")
	}
	if _, err = a.ChangeSpace(ctx, "archive", old.Space, old.Revision, ""); !errors.Is(err, dk.ErrConflict) {
		t.Fatal(err)
	}
	if _, err = a.ChangeSpace(ctx, "rename", "next", moved.Revision, old.Space); !errors.Is(err, dk.ErrConflict) {
		t.Fatal(err)
	}
	hidden, err := a.ChangeSpace(ctx, "archive", "next", moved.Revision, "")
	check(t, err)
	list, err := b.ArchivedSpaces(ctx)
	check(t, err)
	if len(list) != 1 || list[0] != hidden.HubSpace || !hidden.Archived {
		t.Fatal(list)
	}
	_, err = b.ChangeSpace(ctx, "restore", "next", hidden.Revision, "")
	check(t, err)
	if _, err = a.ChangeSpace(ctx, "archive", "next", moved.Revision, ""); !errors.Is(err, dk.ErrConflict) {
		t.Fatal(err)
	}
}
