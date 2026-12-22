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
