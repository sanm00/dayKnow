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
