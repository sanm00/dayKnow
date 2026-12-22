package store

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestQueryCacheReopenAndConsent(t *testing.T) {
	ctx := WithQueryCache(t.Context())
	home := t.TempDir()
	s := library(t, home, "test")
	calls := 0
	fakeEmbedding(t, s, func() int { calls++; return 200 })
	must(t, s.AuthorizeSpace(ctx, false))
	n := publish(t, s, Proposal{Content: "example"})
	_, e := s.Embed(ctx, "")
	must(t, e)
	o := SearchOptions{Query: "example"}
	r, e := s.Auto(ctx, o)
	must(t, e)
	if r.Mode != "hybrid" || calls != 2 {
		t.Fatal(r, calls)
	}
	reopened := library(t, home, "test")
	reopened.Config = s.Config
	_, e = reopened.Auto(ctx, o)
	must(t, e)
	v, e := reopened.QueryStats(ctx)
	must(t, e)
	if v.Hits != 1 || v.Misses != 1 || v.Entries != 1 || calls != 2 {
		t.Fatal(v, calls)
	}
	_, e = s.db.Exec("UPDATE query_vectors SET expires=0")
	must(t, e)
	_, e = s.Auto(ctx, o)
	must(t, e)
	if calls != 3 {
		t.Fatal(calls)
	}
	model := s.Config.Remote.Embedding
	s.Config.Remote.Embedding = "different"
	_, e = s.embedQuery(ctx, o.Query, 2)
	must(t, e)
	if calls != 4 {
		t.Fatal("cross-model hit")
	}
	s.Config.Remote.Embedding = model
	must(t, s.Authorize(ctx, n, "embed", true))
	r, e = s.Auto(ctx, o)
	must(t, e)
	if calls != 4 || r.Mode != "keyword" {
		t.Fatal(r, calls)
	}
	v, e = s.QueryStats(ctx)
	must(t, e)
	if v.Hits != 1 {
		t.Fatal(v)
	}
	must(t, s.ClearQueries(ctx))
	v, e = s.QueryStats(ctx)
	must(t, e)
	if v != (CacheStats{}) {
		t.Fatal(v)
	}
}
func TestAutoRerank(t *testing.T) {
	ctx := t.Context()
	s := library(t, t.TempDir(), "test")
	fakeEmbedding(t, s, func() int { return 200 })
	must(t, s.AuthorizeSpace(ctx, false))
	must(t, s.SetSpaceGrant(ctx, "rerank", false))
	publish(t, s, Proposal{Content: "alpha"})
	publish(t, s, Proposal{Content: "beta"})
	_, e := s.Embed(ctx, "")
	must(t, e)
	ranks := 0
	http.DefaultTransport = transport(func(r *http.Request) (*http.Response, error) {
		body := `{"data":[{"embedding":[1,2]}]}`
		if strings.HasSuffix(r.URL.Path, "/rerank") {
			ranks++
			body = `{"results":[{"index":0,"relevance_score":1},{"index":1,"relevance_score":0}]}`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	r, e := s.Auto(ctx, SearchOptions{Query: "unrelated"})
	must(t, e)
	if ranks != 1 || r.Mode != "reranked" {
		t.Fatal(r, ranks)
	}
	r, e = s.Auto(ctx, SearchOptions{Query: r.Items[0].Title})
	must(t, e)
	if ranks != 1 || r.Mode != "hybrid" {
		t.Fatal(r, ranks)
	}
	must(t, s.SetSpaceGrant(ctx, "rerank", true))
	_, e = s.Auto(ctx, SearchOptions{Query: "unrelated"})
	must(t, e)
	if ranks != 1 {
		t.Fatal("reranked after revocation")
	}
	ms, e := s.MeanRequestMS(ctx, "/rerank")
	must(t, e)
	if ms == nil || *ms <= 0 {
		t.Fatal(ms)
	}
}
