package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/sanm00/dayKnow/internal/store"
)

func TestGenerateCases(t *testing.T) {
	ctx := t.Context()
	o := options{home: t.TempDir(), space: "test", k: 10}
	db, err := store.Open(ctx, store.Options{Home: o.home, Spaces: []string{o.space}}, true)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.UpdateConfig(ctx, "review.mode", "manual"); err != nil {
		t.Fatal(err)
	}
	global, err := store.Open(ctx, store.Options{Home: o.home}, false)
	if err != nil {
		t.Fatal(err)
	}
	defer global.Close()
	for _, scope := range []string{"project", "global", "draft"} {
		p := store.Proposal{Scope: "project", Title: "SQLite guide", Content: "private text"}
		if scope != "draft" {
			p.Scope = scope
		}
		target := db
		if scope == "global" {
			target = global
		}
		n, e := target.Propose(ctx, p)
		if e != nil {
			t.Fatal(e)
		}
		if scope != "draft" {
			if e = target.Approve(ctx, n); e != nil {
				t.Fatal(e)
			}
		}
	}
	o.cases = filepath.Join(t.TempDir(), "cases.tsv")
	if err = generateCases(ctx, o, o.cases); err != nil {
		t.Fatal(err)
	}
	if generateCases(ctx, o, o.cases) == nil {
		t.Fatal("overwrote existing file")
	}
	info, err := os.Stat(o.cases)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal(err)
	}
	qs, err := load(ctx, db, o, false)
	if err != nil || len(qs) != 1 || qs[0].query != "SQLite guide" {
		t.Fatal(qs, err)
	}
	r, err := run(ctx, o)
	if err != nil || !r.Passed || r.Notes != 1 || r.Usage != nil {
		t.Fatal(err, r)
	}
}
func TestRegression(t *testing.T) {
	path := filepath.Join(t.TempDir(), "base.json")
	r := report{Baseline: "test", K: 10, Questions: 3, Passed: true, Modes: map[string]score{"keyword": {Valid: 3, Ranks: []int{1, 0, 1}, Recall: 2.0 / 3, MRR: 2.0 / 3, P95ms: 10}}}
	if err := saveReport(path, r); err != nil {
		t.Fatal(err)
	}
	r.Modes["keyword"] = score{Valid: 3, Ranks: []int{2, 1, 0}, Top1: 1.0 / 3, Recall: 2.0 / 3, MRR: .5, P95ms: 12}
	if err := r.compare(path); err != nil {
		t.Fatal(err)
	}
	d := r.Delta["keyword"]
	if !slices.Equal(d.Improved, []int{2}) || !slices.Equal(d.Worse, []int{1, 3}) {
		t.Fatal(d)
	}
	if r.checkRegression(false, -1) != nil || r.checkRegression(false, 20) != nil || r.checkRegression(false, 19) == nil || r.checkRegression(true, -1) == nil {
		t.Fatal(d)
	}
}
