package store

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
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
		{Content: "sample retained C\n" + strings.Repeat("filler ", 500) + "\nPASSWORD: synthetic"},
		{Content: "sample retained D 密码是 SyntheticMarker", Title: "user@example.invalid"},
	} {
		n := publish(t, s, p)
		must(t, s.Authorize(ctx, n, "embed", false))
		must(t, s.Authorize(ctx, n, "rerank", false))
	}
	publish(t, s, Proposal{Content: "sample public A"})
	publish(t, s, Proposal{Content: "sample public B"})
	var calls int
	var maskedEmbed, maskedRank bool
	http.DefaultTransport = transport(func(req *http.Request) (*http.Response, error) {
		calls++
		b, _ := io.ReadAll(req.Body)
		if strings.Contains(string(b), "hidden") || strings.Contains(strings.ToLower(string(b)), "synthetic") || strings.Contains(string(b), "example.invalid") {
			t.Error("sensitive data reached transport")
		}
		out := `{"data":[{"embedding":[1,2]}]}`
		if req.URL.Path == "/v1/rerank" {
			maskedRank = strings.Contains(string(b), "[PASSWORD]") && strings.Contains(string(b), "retained")
			out = `{"results":[{"index":0,"relevance_score":1},{"index":1,"relevance_score":0},{"index":2,"relevance_score":0},{"index":3,"relevance_score":0}]}`
		} else if strings.Contains(string(b), "[PASSWORD]") {
			maskedEmbed = true
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(out))}, nil
	})
	count, e := s.Embed(ctx, "")
	must(t, e)
	if count < 4 || calls != count || !maskedEmbed {
		t.Fatal(count, calls)
	}
	stats, e := s.EmbeddingProgress(ctx)
	must(t, e)
	if stats.Excluded != 2 || stats.Ready != count {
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
		if brief.Mode != "keyword" || calls != count {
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
	if result.Mode != "reranked" || len(result.Items) != 6 || calls != count+2 || !maskedRank {
		t.Fatal(result, calls)
	}
}

func TestProtectedImportSkipsOnlyTaggedEmbedding(t *testing.T) {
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
	if r.Embedding.Excluded != 1 || r.Embedding.Queued != 1 {
		t.Fatal(r.Embedding)
	}
	for _, item := range r.Items {
		n, e := s.Draft(ctx, item.ID, "")
		must(t, e)
		must(t, s.Approve(ctx, n))
	}
	progress, e := s.EmbeddingProgress(ctx)
	must(t, e)
	if calls != 1 || progress.Excluded != 1 || progress.Total != 1 {
		t.Fatal(calls, progress)
	}
}

func TestPrivacySmartPublicationAndRevocation(t *testing.T) {
	ctx := t.Context()
	s := automaticStore(t, func() int { return 200 })
	must(t, s.UpdateConfig(ctx, "index.embedding.async", "false"))
	var calls int
	http.DefaultTransport = transport(func(req *http.Request) (*http.Response, error) {
		body, e := io.ReadAll(req.Body)
		if e != nil || strings.Contains(string(body), "NeverSent") || !strings.Contains(string(body), "[PASSWORD]") {
			t.Error("unmasked automatic request")
		}
		calls++
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"data":[{"embedding":[1,2]}]}`))}, nil
	})
	submit := func(title string) Note {
		n, e := s.Propose(ctx, Proposal{Title: title, Content: title + " password=NeverSent"})
		must(t, e)
		if n.Status != "draft" || n.ReviewReason != "sensitive" {
			t.Fatal(n)
		}
		return n
	}
	a := submit("before")
	must(t, s.Approve(ctx, a))
	if calls != 0 {
		t.Fatal("sent without a grant")
	}
	must(t, s.AuthorizeSpace(ctx, false))
	n := submit("after")
	if calls != 0 || !s.WillEmbed(n) {
		t.Fatal("incorrect pending preview")
	}
	must(t, s.Approve(ctx, n))
	if calls != 1 {
		t.Fatal(calls)
	}
	must(t, s.AuthorizeSpace(ctx, true))
	must(t, s.Approve(ctx, submit("revoked")))
	if calls != 1 {
		t.Fatal("sent after grant revocation")
	}
}

// Inspect decoded payloads so JSON escaping cannot hide leaked substrings.
// Each case must reach both endpoints with its exact expected masked text.
func TestPrivacyAcceptanceTransport(t *testing.T) {
	data, e := os.ReadFile("../privacy/testdata/acceptance.json")
	must(t, e)
	var cases []struct{ ID, Input, Expected string }
	must(t, json.Unmarshal(data, &cases))
	ctx := t.Context()
	s := library(t, t.TempDir(), "fixture")
	fakeEmbedding(t, s, func() int { return 200 })
	must(t, s.AuthorizeSpace(ctx, false))
	must(t, s.SetSpaceGrant(ctx, "rerank", false))
	var want, embedded, rankedDocs []string
	const query = "PrivacyCorpus"
	for _, c := range cases {
		header := query + " " + c.ID + "\n"
		publish(t, s, Proposal{Content: header + c.Input})
		want = append(want, header+c.Expected)
	}
	http.DefaultTransport = transport(func(req *http.Request) (*http.Response, error) {
		var payload struct {
			Input, Query string
			Documents    []string
		}
		if e := json.NewDecoder(req.Body).Decode(&payload); e != nil {
			return nil, e
		}
		out := []byte(`{"data":[{"embedding":[1,2]}]}`)
		switch req.URL.Path {
		case "/v1/embeddings":
			if payload.Input != query {
				embedded = append(embedded, payload.Input)
			}
		case "/v1/rerank":
			if payload.Query != query {
				t.Error("unexpected query")
			}
			rankedDocs = append(rankedDocs, payload.Documents...)
			var results []map[string]int
			for i := range payload.Documents {
				results = append(results, map[string]int{"index": i, "relevance_score": 1})
			}
			out, _ = json.Marshal(map[string]any{"results": results})
		default:
			return nil, fmt.Errorf("unexpected endpoint %q", req.URL.Path)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(out)))}, nil
	})
	_, e = s.EmbedWithOptions(ctx, "", EmbedOptions{Workers: 1, BatchSize: 1, Rate: 100})
	must(t, e)
	r, e := s.AgentView().Hybrid(ctx, SearchOptions{Query: query, Limit: len(want), RerankCandidates: len(want)}, true)
	must(t, e)
	if r.Mode != "reranked" || len(r.Items) != len(want) {
		t.Fatal(r.Mode, len(r.Items), r.Warnings)
	}
	slices.Sort(want)
	for name, got := range map[string][]string{"embedding": embedded, "rerank": rankedDocs} {
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("%s failed exact payload check, got %d documents, want %d", name, len(got), len(want))
		}
	}
}
