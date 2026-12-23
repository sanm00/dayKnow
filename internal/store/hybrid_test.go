package store

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestHybridPrivacy(t *testing.T) {
	ctx := t.Context()
	s, e := Open(ctx, Options{Home: t.TempDir()}, true)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	check(s.UpdateConfig(ctx, "review.mode", "manual"))
	s.Config.Remote.Enabled = true
	s.Config.Remote.BaseURL = "https://test.invalid/v1"
	s.Config.Remote.KeyEnv = "DK_TEST_KEY"
	t.Setenv("DK_TEST_KEY", "synthetic")
	old := http.DefaultTransport
	defer func() { http.DefaultTransport = old }()
	calls := 0
	status := 200
	http.DefaultTransport = transport(func(r *http.Request) (*http.Response, error) {
		calls++
		b, _ := io.ReadAll(r.Body)
		if strings.Contains(string(b), "private") || r.URL.Host != "test.invalid" {
			t.Fatal("unauthorized content")
		}
		data := `{"data":[{"embedding":[1,2]}]}`
		if r.URL.Path == "/v1/rerank" {
			data = `{"results":[{"index":1,"relevance_score":1},{"index":0,"relevance_score":0}]}`
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(data))}, nil
	})
	var notes []Note
	for _, text := range []string{"写锁 private", "写锁 public", "db"} {
		n, e := s.Propose(ctx, Proposal{Scope: "global", Content: text})
		check(e)
		check(s.Approve(ctx, n))
		notes = append(notes, n)
	}
	o := SearchOptions{Query: "写锁"}
	_, e = s.Embed(ctx, "")
	check(e)
	_, e = s.Hybrid(ctx, o, true)
	check(e)
	if calls != 0 {
		t.Fatal(calls)
	}
	for _, n := range notes[1:] {
		check(s.Authorize(ctx, n, "embed", false))
		check(s.Authorize(ctx, n, "rerank", false))
	}
	for i := 0; i < 2; i++ {
		_, e = s.Embed(ctx, "")
		check(e)
	}
	if calls != 2 {
		t.Fatal(calls)
	}
	result, e := s.Hybrid(ctx, o, true)
	check(e)
	if result.Mode != "reranked" || len(result.Items) != 3 {
		t.Fatal(result)
	}
	brief, e := s.BuildContext(ctx, ContextOptions{Task: "写锁", Hybrid: true, Rerank: true, Files: []string{"private"}})
	check(e)
	if brief.Mode != "reranked" || len(brief.Sources) != 3 || brief.Sources[0].Revision == "" {
		t.Fatal(brief)
	}
	s.Config.Agent.Retrieval = "rerank"
	before := calls
	_, e = s.BuildContext(ctx, ContextOptions{Task: "写锁"})
	check(e)
	if calls != before {
		t.Fatal("preference alone sent a query")
	}
	brief, e = s.BuildContext(ctx, ContextOptions{Task: "写锁", UsePolicy: true})
	check(e)
	if brief.Mode != "reranked" || calls != before+2 {
		t.Fatal(brief, calls)
	}
	status = 429
	brief, e = s.BuildContext(ctx, ContextOptions{Task: "写锁", Hybrid: true})
	check(e)
	if brief.Mode != "keyword" || len(brief.Warnings) != 1 || len(brief.Sources) != 2 {
		t.Fatal(brief)
	}
	result, e = s.Hybrid(ctx, o, false)
	check(e)
	if result.Mode != "keyword" || len(result.Items) != 2 || len(result.Warnings) == 0 {
		t.Fatal(result)
	}
	calls = 0
	s.Config.Remote.Embedding = "different"
	_, e = s.Hybrid(ctx, o, false)
	check(e)
	if calls != 0 {
		t.Fatal("cross-model leak")
	}
}

// Synthetic embeddings make nearest-neighbor, RRF and reranking checks
// reproducible offline, without provider credentials or real notes.
func TestChineseRanking(t *testing.T) {
	ctx := t.Context()
	db := library(t, t.TempDir(), "demo")
	db.Config.Remote.Enabled = true
	db.Config.Remote.KeyEnv = "DK_TEST_KEY"
	db.Config.Remote.BaseURL = "https://test.invalid/v1"
	t.Setenv("DK_TEST_KEY", "synthetic")
	prev := http.DefaultTransport
	defer func() { http.DefaultTransport = prev }()
	http.DefaultTransport = transport(func(r *http.Request) (*http.Response, error) {
		body, err := io.ReadAll(r.Body)
		must(t, err)
		out := `{"data":[{"embedding":[1,0]}]}`
		if r.URL.Path == "/v1/rerank" {
			out = `{"results":[{"index":1,"relevance_score":1},{"index":0,"relevance_score":0}]}`
		} else if strings.Contains(string(body), "sqlite") {
			out = `{"data":[{"embedding":[0,1]}]}`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(out))}, nil
	})
	exact := publish(t, db, Proposal{Content: "数据库写锁 sqlite"})
	semantic := publish(t, db, Proposal{Content: "并发事务串行提交"})
	for _, n := range []Note{exact, semantic} {
		must(t, db.Authorize(ctx, n, "embed", false))
		must(t, db.Authorize(ctx, n, "rerank", false))
	}
	count, e := db.Embed(ctx, "")
	must(t, e)
	if count != 2 {
		t.Fatal(count)
	}
	opts := SearchOptions{Query: "写锁"}
	hits, e := db.Search(ctx, opts)
	must(t, e)
	if len(hits) != 1 || hits[0].ID != exact.ID {
		t.Fatal(hits)
	}
	for _, tc := range []struct {
		q        string
		rerank   bool
		mode, id string
	}{
		{"事务隔离级别", false, "hybrid", semantic.ID},
		{"写锁", false, "hybrid", exact.ID},
		{"写锁", true, "reranked", semantic.ID},
	} {
		result, e := db.Hybrid(ctx, SearchOptions{Query: tc.q, Limit: 1}, tc.rerank)
		must(t, e)
		if result.Mode != tc.mode || len(result.Items) != 1 || result.Items[0].ID != tc.id {
			t.Fatal(tc, result)
		}
	}
}
