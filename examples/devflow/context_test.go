package devflow

import (
	"strings"
	"testing"

	"github.com/sanm00/dayKnow/internal/store"
)

func TestSpaceReferences(t *testing.T) {
	ctx := t.Context()
	home := t.TempDir()
	for _, name := range []string{"api", "web", "hidden"} {
		db, e := store.Open(ctx, store.Options{Home: home, Spaces: []string{name}}, true)
		if e != nil {
			t.Fatal(e)
		}
		n, e := db.Propose(ctx, store.Proposal{Content: "鉴权 " + name})
		if e != nil {
			t.Fatal(e)
		}
		if e = db.Approve(ctx, n); e != nil {
			t.Fatal(e)
		}
		db.Close()
	}
	r, e := SpaceReferences(ctx, home, []string{"web", "api"}, false, "鉴权", nil)
	if e != nil || !strings.Contains(r.Markdown, "space=web") || !strings.Contains(r.Markdown, "space=api") || strings.Contains(r.Markdown, "hidden") {
		t.Fatal(r, e)
	}
}

func TestReopenApprovedReferences(t *testing.T) {
	ctx := t.Context()
	home := t.TempDir()
	db, e := store.Open(ctx, store.Options{Home: home, Spaces: []string{"api"}}, true)
	if e != nil {
		t.Fatal(e)
	}
	n, e := db.Propose(ctx, store.Proposal{Content: "# Memory\nSQLite 写锁"})
	if e != nil {
		t.Fatal(e)
	}
	if e = db.Approve(ctx, n); e != nil {
		t.Fatal(e)
	}
	db.Close()
	brief, e := ApprovedReferences(ctx, home, []string{"api"}, "SQLite", nil, true)
	if e != nil || brief.Mode != "keyword" || len(brief.Warnings) != 1 || len(brief.Sources) != 1 || brief.Sources[0].ID != n.ID {
		t.Fatal(brief, e)
	}
}

func TestPolicyReferences(t *testing.T) {
	ctx := t.Context()
	home := t.TempDir()
	spaces := []string{"api"}
	db, err := store.Open(ctx, store.Options{Home: home, Spaces: spaces}, true)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	n, err := db.Propose(ctx, store.Proposal{Content: "SQLite transactions"})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Approve(ctx, n); err != nil {
		t.Fatal(err)
	}
	call := func(h, r bool) error {
		brief, e := PolicyReferences(ctx, home, spaces, "SQLite", nil, h, r)
		if e == nil && (brief.Mode != "keyword" || len(brief.Sources) != 1 || brief.Sources[0].ID != n.ID || brief.Sources[0].Revision == "") {
			t.Fatal(brief)
		}
		return e
	}
	if err = call(false, false); err != nil {
		t.Fatal(err)
	}
	if err = db.UpdateConfig(ctx, "agent.retrieval", "rerank"); err != nil {
		t.Fatal(err)
	}
	if call(false, false) == nil || call(true, false) == nil {
		t.Fatal("missing outbound permission")
	}
	if err = call(true, true); err != nil {
		t.Fatal(err)
	}
}
