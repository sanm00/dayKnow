package store

import (
	"encoding/json"
	"github.com/sanm00/dayKnow/internal/remote"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFailedOnlyAndUsage(t *testing.T) {
	ctx := t.Context()
	s := library(t, t.TempDir(), "a")
	fakeEmbedding(t, s, func() int { return 400 })
	must(t, s.AuthorizeSpace(ctx, false))
	publish(t, s, Proposal{Content: "first"})
	publish(t, s, Proposal{Content: "second"})
	opt := EmbedOptions{Workers: 1, BatchSize: 1, Rate: 100}
	if r, e := s.EmbedWithOptions(ctx, "", opt); e == nil || r.Requests != 1 {
		t.Fatal(r, e)
	}
	opt.FailedOnly = true
	http.DefaultTransport = transport(func(r *http.Request) (*http.Response, error) {
		body := `{"data":[{"embedding":[1,2]}],"usage":{"total_tokens":0}}`
		if r.URL.Path == "/v1/rerank" {
			body = `{"results":[{"index":0,"relevance_score":1}],"usage":{"totalTokens":19}}`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	for _, want := range []int{1, 0} {
		r, e := s.EmbedWithOptions(ctx, "", opt)
		if e != nil || r.Total != want || r.Requests != want {
			t.Fatal(r, e)
		}
	}
	_, e := (remote.Client{Config: s.Config.Remote}).Rank(s.TrackUsage(ctx), "test", []string{"synthetic"})
	must(t, e)
	u, e := s.Usage(ctx)
	must(t, e)
	if u["/embeddings"] != (Usage{2, 1, 0}) || u["/rerank"] != (Usage{1, 1, 19}) {
		t.Fatal(u)
	}
}
func TestGuideAndFilteredExport(t *testing.T) {
	ctx := t.Context()
	s := library(t, t.TempDir(), "a")
	publish(t, s, Proposal{Title: "DayKnow metrics", Content: "## Query cache and usage diagnostics\nDayKnow", Pinned: true})
	publish(t, s, Proposal{Title: "DayKnow", Task: "T1", Tags: []string{"guide"}, Content: "# DayKnow\n## 五分钟上手\nRun dk init"})
	for _, q := range []string{"如何使用daykown", "怎么用 daykno", "如何使用dayknaw", "如何使用dayknoow"} {
		h, fix, _, e := s.Guided(ctx, SearchOptions{Query: q, Limit: 1}, true)
		if e != nil || fix != "DayKnow" || len(h) != 1 || h[0].Snippet != "## 五分钟上手" {
			t.Fatal(q, h, fix, e)
		}
	}
	_, fix, _, e := s.Guided(ctx, SearchOptions{Query: "daykown", Filter: NoteFilter{Task: "other"}}, true)
	must(t, e)
	if fix != "" {
		t.Fatal(fix)
	}
	r, e := s.BuildContext(ctx, ContextOptions{Filter: NoteFilter{Task: "T1"}, Limit: 1})
	must(t, e)
	if len(r.Sources) != 1 || !strings.Contains(r.Markdown, "dk init") {
		t.Fatal(r)
	}
	dir := filepath.Join(t.TempDir(), "output")
	for _, dry := range []bool{true, false} {
		count, e := s.ExportSelected(ctx, "", dir, "json", NoteFilter{Tags: []string{"guide"}}, dry)
		must(t, e)
		if count != 1 {
			t.Fatal(count)
		}
		if _, e = os.Stat(dir); dry && !os.IsNotExist(e) {
			t.Fatal("preview wrote output")
		}
	}
	b, e := os.ReadFile(filepath.Join(dir, "notes.json"))
	must(t, e)
	var items []Note
	must(t, json.Unmarshal(b, &items))
	if len(items) != 1 || items[0].Task != "T1" {
		t.Fatal(items)
	}
}
