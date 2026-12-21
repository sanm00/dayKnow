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
	status = 429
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
