package main

import (
	"encoding/csv"
	"os"
	"path/filepath"
	"testing"

	"github.com/sanm00/dayKnow/internal/store"
)

// Exercise a real Markdown corpus without touching a user's library or network.
func TestProjectDocs(t *testing.T) {
	t.Chdir("../..")
	ctx := t.Context()
	o := options{home: t.TempDir(), space: "dayknow", k: 10}
	db, err := store.Open(ctx, store.Options{Home: o.home, Spaces: []string{o.space}}, true)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.UpdateConfig(ctx, "review.mode", "manual"); err != nil {
		t.Fatal(err)
	}
	paths, err := filepath.Glob("docs/*.md")
	if err != nil {
		t.Fatal(err)
	}
	queries := map[string]string{
		"agents.md":       "如何让 Agent 使用 MCP 检索项目知识",
		"baseline.md":     "Moark 实测基线",
		"benchmark.md":    "如何使用 benchmark.sh 做真实库评测",
		"remote.md":       "如何授权远程向量化",
		"distribution.md": "macOS 安装与校验",
		"cli.md":          "dk import 命令参数",
		"evaluation.md":   "一万篇短笔记的检索性能",
		"api.md":          "Go SDK 集成契约",
	}
	labels := map[string]string{}
	for _, path := range paths {
		raw, e := os.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		n, e := db.Propose(ctx, store.Proposal{Content: string(raw)})
		if e != nil {
			t.Fatal(path, e)
		}
		if e = db.Approve(ctx, n); e != nil {
			t.Fatal(e)
		}
		if q := queries[filepath.Base(path)]; q != "" {
			labels[n.ID] = q
		}
	}
	o.cases = filepath.Join(t.TempDir(), "seeds.tsv")
	if err = generateCases(ctx, o, o.cases); err != nil {
		t.Fatal(err)
	}
	seeds, err := load(ctx, db, o, false)
	if err != nil || len(seeds) != len(paths) {
		t.Fatal(err, len(seeds))
	}
	rows := [][]string{{"query", "ids"}}
	for _, q := range seeds {
		id := q.ids[0]
		if prompt := labels[id]; prompt != "" {
			rows = append(rows, []string{prompt, id})
		}
	}
	if len(rows) != 1+len(queries) {
		t.Fatal("missing expected documents")
	}
	o.cases = filepath.Join(t.TempDir(), "reviewed.tsv")
	f, err := os.Create(o.cases)
	if err != nil {
		t.Fatal(err)
	}
	w := csv.NewWriter(f)
	w.Comma = '\t'
	if err = w.WriteAll(rows); err != nil {
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	r, err := run(ctx, o)
	if err != nil || !r.Passed || r.Dataset != "real" || r.Usage != nil {
		t.Fatal(r, err)
	}
	m := r.Modes["keyword"]
	t.Logf("%d notes, %d queries, recall %.4f, MRR %.4f", r.Notes, r.Questions, m.Recall, m.MRR)
	if m.Recall < 0.75 || m.MRR < 0.5 {
		t.Errorf("project docs keyword regression")
	}
	for i, rank := range m.Ranks {
		t.Log(rank, rows[i+1][0])
	}
}

func TestManualReport(t *testing.T) {
	t.Chdir("../..")
	o := options{manuals: true, k: 5}
	a, e := run(t.Context(), o)
	if e != nil || a.Modes["guided"].MRR < 0.9 || a.Questions != 12 || a.Usage != nil {
		t.Fatal(a, e)
	}
	delete(a.Modes, "guided")
	path := filepath.Join(t.TempDir(), "prior.json")
	if e = saveReport(path, a); e != nil {
		t.Fatal(e)
	}
	b, e := run(t.Context(), o)
	if e != nil || b.compare(path) != nil || len(b.Delta) != 1 {
		t.Fatal(b, e)
	}
}
