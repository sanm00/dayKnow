package store

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestSmartRouting(t *testing.T) {
	ctx := t.Context()
	home := t.TempDir()
	s := library(t, home, "fixture")
	fakeEmbedding(t, s, func() int { return 200 })
	must(t, s.AuthorizeSpace(ctx, false))
	must(t, s.SetSpaceGrant(ctx, "rerank", false))
	publish(t, s, Proposal{Content: "# Alpha\nfirst sample"})
	publish(t, s, Proposal{Content: "# Beta\nsecond sample"})
	n, err := s.Embed(ctx, "")
	must(t, err)
	if n != 2 {
		t.Fatal(n)
	}
	var embeddings, reranks int
	status, vector := 200, "[1,2]"
	http.DefaultTransport = transport(func(r *http.Request) (*http.Response, error) {
		var body string
		switch r.URL.Path {
		case "/v1/embeddings":
			embeddings++
			body = `{"data":[{"embedding":` + vector + `}]}`
		case "/v1/rerank":
			reranks++
			body = `{"results":[{"index":0,"relevance_score":1},{"index":1,"relevance_score":0}]}`
		default:
			t.Fatal(r.URL.Path)
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	both := SmartPolicy{AllowHybrid: true, AllowRerank: true}
	run := func(ctx context.Context, db *Store, q string, p SmartPolicy) Results {
		t.Helper()
		a, b := embeddings, reranks
		r, err := db.Smart(ctx, SearchOptions{Query: q, Limit: 1}, p)
		must(t, err)
		if r.Decision == nil || r.Decision.EmbeddingRequests != embeddings-a || r.Decision.RerankRequests != reranks-b || len(r.Items) > 1 {
			t.Fatalf("%+v %+v", r, r.Decision)
		}
		return r
	}
	const miss = "unrelated"
	for q, reason := range map[string]string{"Alpha": "local_evidence", "--workers": "literal", "api_key=synthetic": "sensitive", "测试密码": "sensitive"} {
		r := run(ctx, s, q, both)
		raw, err := json.Marshal(r.Decision)
		must(t, err)
		if r.Decision.Reason != reason || strings.Contains(string(raw), q) {
			t.Fatal(string(raw))
		}
	}
	if r := run(ctx, s, miss, SmartPolicy{}); r.Decision.Reason != "local_only" {
		t.Fatal(r)
	}
	s.Config.Remote.Enabled = false
	if r := run(ctx, s, miss, both); r.Decision.Reason != "remote_disabled" {
		t.Fatal(r)
	}
	s.Config.Remote.Enabled = true
	mixed, err := Open(ctx, Options{Home: home, Spaces: []string{"fixture"}, IncludePersonal: true}, true)
	must(t, err)
	defer mixed.Close()
	mixed.Config = s.Config
	if r := run(ctx, mixed, miss, both); r.Decision.Reason != "personal_scope" {
		t.Fatal(r)
	}
	r, err := s.Smart(ctx, SearchOptions{Query: miss, Filter: NoteFilter{Task: "other"}}, both)
	must(t, err)
	if len(r.Items) != 0 || embeddings+reranks != 0 {
		t.Fatal(r, embeddings, reranks)
	}
	cache := WithQueryCache(ctx)
	r = run(cache, s, miss, SmartPolicy{AllowHybrid: true})
	if r.Mode != "hybrid" || embeddings != 1 || reranks != 0 || r.Decision.CacheHit {
		t.Fatal(r)
	}
	r = run(cache, s, miss, both)
	if !r.Decision.CacheHit || r.Mode != "reranked" || embeddings != 1 || reranks != 1 {
		t.Fatal(r, r.Decision)
	}
	s.Config.Search.Smart.AutoRerank = false
	if r = run(cache, s, miss, both); r.Mode != "hybrid" || reranks != 1 {
		t.Fatal(r)
	}
	s.Config.Search.Smart.AutoRerank = true
	must(t, s.SetSpaceGrant(ctx, "rerank", true))
	if r = run(cache, s, miss, both); r.Decision.Rerank != "insufficient_grants" || reranks != 1 {
		t.Fatal(r)
	}
	vector = "[-1,-2]"
	if r = run(ctx, s, miss, both); r.Decision.Reason != "weak_vectors" || len(r.Items) > 0 {
		t.Fatal(r)
	}
	status = 429
	r = run(ctx, s, "compare alpha and beta", both)
	if r.Mode != "keyword" || len(r.Items) != 1 || len(r.Warnings) != 1 || r.Warnings[0] != "vector_unavailable" || r.Decision.EmbeddingRequests != 1 {
		t.Fatal(r, r.Decision)
	}
	must(t, s.AuthorizeSpace(ctx, true))
	if r = run(cache, s, miss, both); r.Decision.CacheHit || r.Decision.EmbeddingRequests != 0 || len(r.Items) != 0 {
		t.Fatal(r)
	}
}

func TestSmartValidation(t *testing.T) {
	s := library(t, t.TempDir(), "fixture")
	ctx := t.Context()
	p := SmartPolicy{AllowRerank: true}
	if _, e := s.Smart(ctx, SearchOptions{Query: "one"}, p); !errors.Is(e, ErrInvalid) {
		t.Fatal(e)
	}
	if _, e := s.BuildContext(ctx, ContextOptions{Task: "one", UsePolicy: true, Smart: &SmartPolicy{}}); !errors.Is(e, ErrInvalid) {
		t.Fatal(e)
	}
	s.Config.Agent.Retrieval = "smart"
	if r, e := s.BuildContext(ctx, ContextOptions{UsePolicy: true}); e != nil || r.Mode != "keyword" || r.Decision != nil {
		t.Fatal(r, e)
	}
	ctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, e := s.Smart(ctx, SearchOptions{Query: "one"}, SmartPolicy{}); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
}
