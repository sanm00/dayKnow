package store

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrivacyAcrossRetrievalModes(t *testing.T) {
	ctx := WithQueryCache(t.Context())
	s := library(t, t.TempDir(), "demo")
	fakeEmbedding(t, s, func() int { return 200 })
	must(t, s.AuthorizeSpace(ctx, false))
	must(t, s.SetSpaceGrant(ctx, "rerank", false))
	for _, p := range []Proposal{
		{Content: "sample hidden A", Tags: []string{"Sensitive"}},
		{Content: "sample hidden B", Tags: []string{"仅本地"}},
		{Content: "sample hidden C\n" + strings.Repeat("filler ", 500) + "\nPASSWORD: synthetic"},
		{Content: "sample hidden D", Title: "user@example.invalid"},
	} {
		n := publish(t, s, p)
		must(t, s.Authorize(ctx, n, "embed", false))
		must(t, s.Authorize(ctx, n, "rerank", false))
	}
	publish(t, s, Proposal{Content: "sample public A"})
	publish(t, s, Proposal{Content: "sample public B"})
	var calls int
	http.DefaultTransport = transport(func(req *http.Request) (*http.Response, error) {
		calls++
		b, _ := io.ReadAll(req.Body)
		if strings.Contains(string(b), "hidden") || strings.Contains(string(b), "synthetic") {
			t.Error("sensitive data reached transport")
		}
		out := `{"data":[{"embedding":[1,2]}]}`
		if req.URL.Path == "/v1/rerank" {
			out = `{"results":[{"index":0,"relevance_score":1},{"index":1,"relevance_score":0}]}`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(out))}, nil
	})
	count, e := s.Embed(ctx, "")
	must(t, e)
	if count != 2 || calls != 2 {
		t.Fatal(count, calls)
	}
	stats, e := s.EmbeddingProgress(ctx)
	must(t, e)
	if stats.Excluded != 4 || stats.Ready != 2 {
		t.Fatal(stats)
	}
	for _, o := range []SearchOptions{
		{Query: "sample password=synthetic", Limit: 10},
		{Query: "sample", Limit: 10, Filter: NoteFilter{Tags: []string{"Sensitive"}}},
	} {
		r, e := s.VectorSearch(ctx, o)
		must(t, e)
		if r.Mode != "keyword" || len(r.Warnings) != 1 {
			t.Fatal(r)
		}
		r, e = s.Hybrid(ctx, o, true)
		must(t, e)
		if r.Mode != "keyword" || len(r.Warnings) != 1 {
			t.Fatal(r)
		}
		r, e = s.Auto(ctx, o)
		must(t, e)
		if r.Mode != "keyword" || len(r.Warnings) != 1 {
			t.Fatal(r)
		}
		r, e = s.Smart(ctx, o, SmartPolicy{AllowHybrid: true, AllowRerank: true})
		must(t, e)
		if r.Mode != "keyword" || r.Decision.EmbeddingRequests != 0 {
			t.Fatal(r)
		}
		if len(o.Filter.Tags) > 0 && (len(r.Items) != 1 || r.Decision.Reason != "protected_tag") {
			t.Fatal(r)
		}
		brief, e := s.BuildContext(ctx, ContextOptions{Task: o.Query, Filter: o.Filter, Hybrid: true, Rerank: true})
		must(t, e)
		if brief.Mode != "keyword" || calls != 2 {
			t.Fatal(brief, calls)
		}
	}
	cache, e := s.QueryStats(ctx)
	must(t, e)
	if cache.Entries+cache.Misses+cache.Hits != 0 {
		t.Fatal(cache)
	}
	result, e := s.Hybrid(ctx, SearchOptions{Query: "sample"}, true)
	must(t, e)
	if result.Mode != "reranked" || len(result.Items) != 6 || calls != 4 {
		t.Fatal(result, calls)
	}
}

func TestProtectedImportSkipsPendingEmbedding(t *testing.T) {
	ctx := t.Context()
	s := library(t, t.TempDir(), "demo")
	calls := 0
	fakeEmbedding(t, s, func() int { calls++; return 200 })
	must(t, s.AuthorizeSpace(ctx, false))
	dir := t.TempDir()
	for name, body := range map[string]string{
		"tag.md":     "---\ntags: [local-only]\n---\n# hidden",
		"content.md": "# Test\napi_key=synthetic",
	} {
		must(t, os.WriteFile(filepath.Join(dir, name), []byte(body), 0600))
	}
	r, e := s.Import(ctx, []string{dir}, ImportOptions{Embed: true})
	must(t, e)
	if r.Embedding.Excluded != 2 || r.Embedding.Queued != 0 {
		t.Fatal(r.Embedding)
	}
	for _, item := range r.Items {
		n, e := s.Draft(ctx, item.ID, "")
		must(t, e)
		must(t, s.Approve(ctx, n))
	}
	progress, e := s.EmbeddingProgress(ctx)
	must(t, e)
	if calls != 0 || progress.Excluded != 2 || progress.Total != 0 {
		t.Fatal(calls, progress)
	}
}
