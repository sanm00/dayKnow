package main

import (
	"github.com/sanm00/dayKnow/internal/store"
	"testing"
)

func TestLocalSuggestions(t *testing.T) {
	ctx := t.Context()
	db, e := store.Open(ctx, store.Options{Home: t.TempDir()}, true)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	if err := db.UpdateConfig(ctx, "review.mode", "manual"); err != nil {
		t.Fatal(err)
	}
	for scope, body := range map[string]string{"global": "# DayKnow", "personal": "# Private"} {
		n, e := db.Propose(ctx, store.Proposal{Scope: scope, Content: body})
		if e != nil {
			t.Fatal(e)
		}
		if e = db.Approve(ctx, n); e != nil {
			t.Fatal(e)
		}
	}
	for query, want := range map[string]string{"如何使用daykown": "DayKnow", "DayKnow": "", "privtae": "", "\"daykown\"": ""} {
		if _, got, _, err := db.Guided(ctx, store.SearchOptions{Query: query}, true); got != want || err != nil {
			t.Fatalf("%s: %s", query, got)
		}
	}
}
func TestChapter(t *testing.T) {
	section, text := excerpt("# Guide\n## Setup\n\nRun dk init.\n## More\n", "## Setup", 40)
	if section != "Guide › Setup" || text != "Run dk init." {
		t.Fatal(section, text)
	}
}

func TestParagraphAndEvidence(t *testing.T) {
	section, text := excerpt("# Guide\n## Setup\n[A](#a) · [B](#b)\n\nInitialize first.\nThen import.\n\nNext paragraph.", "## Setup", 80)
	if section != "Guide › Setup" || text != "Initialize first. Then import." {
		t.Fatal(section, text)
	}
	fields := evidence(store.Note{Proposal: store.Proposal{Content: "no overlap"}}, section, "setup")
	if len(fields) != 1 || fields[0] != "section" {
		t.Fatal(fields)
	}
}

func TestReviewCommand(t *testing.T) {
	c := cli{}
	for _, tc := range []struct {
		note store.Note
		want string
	}{
		{store.Note{ID: "1234567890", Proposal: store.Proposal{Scope: "global"}}, "dk review 1234567890 --default"},
		{store.Note{ID: "1234567890", Proposal: store.Proposal{Scope: "personal"}, Status: "rejected"}, "dk edit --draft 1234567890 --personal"},
		{store.Note{ID: "1234567890", Space: "dev's $(cmd)"}, "dk review 1234567890 --space 'dev'\\''s $(cmd)'"},
	} {
		if got := c.reviewCommand(tc.note); got != tc.want {
			t.Errorf("%q, want %q", got, tc.want)
		}
	}
}
