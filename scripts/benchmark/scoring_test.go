package main

import (
	"testing"

	"github.com/sanm00/dayKnow/internal/store"
)

func TestProjectEvidence(t *testing.T) {
	q := documentCase{needs: [][]target{
		{{"a", "red", "## A\nred"}, {"b", "blue", "## B\nblue"}},
		{{"c", "green", "## C\ngreen"}},
	}}
	paths := map[string]string{"1": "a", "2": "b", "3": "c"}
	h := func(id, text string) store.Hit { return store.Hit{Note: store.Note{ID: id}, Snippet: text} }
	o := observe(q, []store.Hit{h("1", "wrong section"), h("2", "…blue…"), h("3", "other")}, paths)
	if o.Rank != 1 || o.Recall1 != .5 || o.Recall3 != 1 || o.Recall10 != 1 || o.Precision5 != .4 || o.Section10 != .5 || o.NDCG10 >= 1 {
		t.Fatal(o)
	}
	if v := evidence(q, map[string]string{"a": "red green", "b": "blue", "c": "gree"}); v != .5 {
		t.Fatal(v)
	}
	if v := evidence(q, map[string]string{"b": "blue", "c": "green"}); v != 1 {
		t.Fatal(v)
	}
}

func TestMarkdownSections(t *testing.T) {
	if parts := sections("# One\n```sh\n# comment\n```\n## Two\nend"); len(parts) != 2 {
		t.Fatal(parts)
	}
}

func TestDocumentGates(t *testing.T) {
	for _, smart := range []bool{false, true} {
		s := documents(smart)
		first, fp := .85, 3
		if smart {
			first, fp = .90, 2
		}
		r := documentReport{Negative: 20, Guided: measurements{Recall10: .95, Top1: first, Top3: .8, MRR10: .75, Section10: .90, FPR: float64(fp) / 20}}
		r.Context.Coverage, r.Context.FalsePositives = .85, fp
		r.grade(s)
		if !r.Passed {
			t.Fatal(smart, r.Failures)
		}
		r.Guided = measurements{Recall10: .94, Top1: first - .01, Top3: .79, MRR10: .74, Section10: .89, FPR: float64(fp+1) / 20}
		r.Context.Coverage = .84
		r.Context.FalsePositives++
		r.BlockedRequests = 1
		r.grade(s)
		if r.Passed || len(r.Failures) != 9 {
			t.Fatal(smart, r.Failures)
		}
	}
}
