package main

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sanm00/dayKnow/internal/store"
)

type fake struct{}

func (fake) RoundTrip(req *http.Request) (*http.Response, error) {
	var data struct {
		Input     any
		Documents []string
	}
	if err := json.NewDecoder(req.Body).Decode(&data); err != nil {
		return nil, err
	}
	var rows []any
	key := "data"
	if strings.HasSuffix(req.URL.Path, "/embeddings") {
		count := 1
		if a, ok := data.Input.([]any); ok {
			count = len(a)
		}
		for i := 0; i < count; i++ {
			rows = append(rows, map[string]any{"index": i, "embedding": []int{1, 2}})
		}
	} else {
		key = "results"
		for i := range data.Documents {
			rows = append(rows, map[string]any{"index": i, "relevance_score": 1})
		}
	}
	usage := map[string]int{"total_tokens": 3}
	if key == "results" {
		usage = map[string]int{"totalTokens": 3, "promptTokens": 2}
	}
	raw, _ := json.Marshal(map[string]any{key: rows, "usage": usage})
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(raw)))}, nil
}
func TestSynthetic(t *testing.T) {
	t.Chdir("../..")
	t.Setenv("MOARK_API_KEY", "fake")
	old := http.DefaultTransport
	http.DefaultTransport = fake{}
	defer func() { http.DefaultTransport = old }()
	r, e := run(t.Context(), options{k: 10, live: true, rerank: true})
	if e != nil || !r.Passed || len(r.Modes) != 5 || r.Usage.Requests != 101 || r.Usage.ReportedTokens != 303 || r.Usage.Endpoints["rerank"].Fields["totalTokens"] != 25 || r.Batch.Ready != 24 || r.Modes["keyword"].Recall < 17.0/24 {
		t.Fatalf("%+v %+v %v", r, r.Usage, e)
	}
}
func TestRealLibrary(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	s, e := store.Open(ctx, store.Options{Home: dir}, true)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if err := s.UpdateConfig(ctx, "review.mode", "manual"); err != nil {
		t.Fatal(err)
	}
	n, e := s.Propose(ctx, store.Proposal{Scope: "global", Content: "# SQLite\nSQLite testing"})
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Approve(ctx, n); e != nil {
		t.Fatal(e)
	}
	file := filepath.Join(dir, "labels.tsv")
	if e = os.WriteFile(file, []byte("query\tids\nSQLite\t"+n.ID+"\n"), 0600); e != nil {
		t.Fatal(e)
	}
	opt := options{k: 5, global: true, home: dir, cases: file}
	r, e := run(ctx, opt)
	if e != nil || !r.Passed || r.Modes["keyword"].MRR != 1 || r.Usage != nil {
		t.Fatal(r, e)
	}
	m, e := measure(ctx, s, []question{{"SQLite", []string{n.ID}}}, "hybrid", 5)
	if e != nil || m.Degraded != 1 || m.Valid != 0 || m.Ranks[0] != -1 {
		t.Fatal(m, e)
	}
	opt.live = true
	if _, e = run(ctx, opt); e == nil {
		t.Fatal("remote disabled")
	}
}

type checkedTransport struct {
	t     *testing.T
	calls map[string]int
}

func (c checkedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	host := req.URL.Hostname()
	if req.URL.Path != "/v1/embeddings" || req.Header.Get("Authorization") != "Bearer "+host {
		c.t.Error("unexpected request or wrong key")
	}
	c.calls[host]++
	return fake{}.RoundTrip(req)
}
func TestProfiles(t *testing.T) {
	t.Chdir("../..")
	f := filepath.Join(t.TempDir(), "providers.yaml")
	data := `a: {base_url: https://a.example/v1, api_key_env: A_KEY, embedding: model-a}
b: {base_url: https://b.example/v1, api_key_env: B_KEY, embedding: model-b}
`
	if e := os.WriteFile(f, []byte(data), 0600); e != nil {
		t.Fatal(e)
	}
	t.Setenv("A_KEY", "a.example")
	t.Setenv("B_KEY", "b.example")
	tr := checkedTransport{t, map[string]int{}}
	prev := http.DefaultTransport
	http.DefaultTransport = tr
	defer func() { http.DefaultTransport = prev }()
	o := options{k: 10, file: f, names: "a,b", live: true, batch: 8}
	r, e := compare(t.Context(), o)
	if e != nil || !r.Comparable || r.Providers["a"].CachedChunks != 24 || tr.calls["a.example"] != 52 || tr.calls["b.example"] != 52 {
		t.Fatal(e, r, tr.calls)
	}
	o.rerank = true
	if _, e = profiles(o); e == nil {
		t.Fatal("missing reranker")
	}
	o.rerank = false
	o.names = "a,a"
	if _, e = profiles(o); e == nil {
		t.Fatal("duplicate provider")
	}
}

func TestRetained(t *testing.T) {
	t.Chdir("../..")
	t.Setenv("MOARK_API_KEY", "fake")
	prev := http.DefaultTransport
	http.DefaultTransport = fake{}
	defer func() { http.DefaultTransport = prev }()
	o := options{live: true, keep: true, k: 10, dir: t.TempDir()}
	r, e := run(t.Context(), o)
	if e != nil {
		t.Fatal(e)
	}
	p := filepath.Join(o.dir, "first.json")
	if e = saveReport(p, r); e != nil {
		t.Fatal(e)
	}
	if checkOutput(p) == nil {
		t.Fatal("would overwrite report")
	}
	o.reuse = true
	b, e := run(t.Context(), o)
	if e != nil || b.Batch.Requests != 0 || b.Batch.Cached != 24 || b.Usage.Endpoints["embeddings"].Requests != 49 {
		t.Fatal(e, b)
	}
	if e = b.compare(p); e != nil || b.Delta["keyword"].MRR != 0 || b.Modes["keyword"].Top1 != .625 {
		t.Fatal(e, b)
	}
	b.K = 3
	if b.compare(p) == nil {
		t.Fatal("incompatible K")
	}
	if e = saveReport(p+".md", r); e != nil {
		t.Fatal(e)
	}
}

func TestMissingKeyDoesNotReserveCache(t *testing.T) {
	t.Setenv("MOARK_API_KEY", "")
	o := options{live: true, k: 10, keep: true, dir: t.TempDir()}
	t.Chdir("../..")
	if _, e := run(t.Context(), o); e == nil {
		t.Fatal("missing credential accepted")
	}
	entries, e := os.ReadDir(o.dir)
	if e != nil || len(entries) > 0 {
		t.Fatal(entries, e)
	}
}

func TestExtended(t *testing.T) {
	t.Chdir("../..")
	r, e := run(t.Context(), options{k: 10, extended: true})
	if e != nil || r.Questions != 120 || r.Notes != 24 || r.Modes["keyword"].Valid != 120 || r.Usage != nil {
		t.Fatal(r, e)
	}
	m := r.Modes["keyword"]
	if m.Recall < 0.60 || m.MRR < 0.50 || m.Top1 < 0.45 {
		t.Fatalf("extended keyword regression: recall %.4f MRR %.4f top1 %.4f", m.Recall, m.MRR, m.Top1)
	}
}

func TestReuseQuery(t *testing.T) {
	t.Chdir("../..")
	t.Setenv("MOARK_API_KEY", "fake")
	old := http.DefaultTransport
	http.DefaultTransport = fake{}
	defer func() { http.DefaultTransport = old }()
	o := options{k: 10, live: true, rerank: true, keep: true, dir: t.TempDir()}
	a, e := run(t.Context(), o)
	if e != nil {
		t.Fatal(e)
	}
	o.reuse = true
	o.reuseQuery = true
	b, e := run(t.Context(), o)
	if e != nil {
		t.Fatal(e)
	}
	if b.Usage.Requests != 50 || b.Modes["vector"].QueryRequests != 24 || b.Modes["hybrid"].QueryCacheHits != 24 || b.Modes["reranked"].QueryCacheHits != 24 {
		t.Fatal(b.Usage, b.Modes)
	}
	for name, m := range a.Modes {
		if !slices.Equal(m.Ranks, b.Modes[name].Ranks) {
			t.Fatal(name)
		}
	}
	path := filepath.Join(o.dir, "old.json")
	if saveReport(path, a) != nil || b.compare(path) == nil {
		t.Fatal("mixed cache timings")
	}
	o.extended = true
	c, e := run(t.Context(), o)
	if e != nil || c.Usage.Requests != 242 || c.Usage.Endpoints["rerank"].Requests != 121 || c.Modes["reranked"].QueryCacheHits != 120 {
		t.Fatal(e, c.Usage)
	}
}

func TestUsageShape(t *testing.T) {
	shape := usageShape(json.RawMessage(`{"total_tokens":0,"billed_units":{"search_units":1.2},"query":"SECRET","trace":[1,2],"bad key":0}`))
	if shape["total_tokens"] != "integer_zero" || shape["billed_units.search_units"] != "decimal" || shape["query"] != "string" || shape["bad key"] != "" {
		t.Fatal(shape)
	}
}
