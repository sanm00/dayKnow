package store

import (
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fakeEmbedding(t *testing.T, s *Store, respond func() int) {
	t.Helper()
	s.Config.Remote.Enabled = true
	s.Config.Remote.BaseURL = "https://embed.invalid/v1"
	s.Config.Remote.KeyEnv = "DK_FAKE_EMBED_KEY"
	t.Setenv(s.Config.Remote.KeyEnv, "synthetic")
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old })
	http.DefaultTransport = transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != "https://embed.invalid/v1/embeddings" {
			t.Fatalf("unexpected url %s", r.URL)
		}
		return &http.Response{StatusCode: respond(), Body: io.NopCloser(strings.NewReader(`{"data":[{"embedding":[1,2]}]}`))}, nil
	})
}

func TestImportEmbedAfterReview(t *testing.T) {
	ctx := t.Context()
	home := t.TempDir()
	db := library(t, home, "web")
	calls, status := 0, 200
	fakeEmbedding(t, db, func() int { calls++; return status })
	src := filepath.Join(t.TempDir(), "test.md")
	must(t, os.WriteFile(src, []byte("# example"), 0600))
	opt := ImportOptions{Embed: true, Sync: true}
	if _, e := db.Import(ctx, []string{src}, opt); !errors.Is(e, ErrInvalid) {
		t.Fatal(e)
	}
	if _, e := os.Stat(filepath.Join(home, "drafts")); !os.IsNotExist(e) {
		t.Fatal("draft before consent")
	}
	must(t, db.AuthorizeSpace(ctx, false))
	preview, e := db.Import(ctx, []string{src}, ImportOptions{Embed: true, DryRun: true})
	must(t, e)
	if preview.Embedding != nil || calls != 0 {
		t.Fatal(preview, calls)
	}
	report, e := db.Import(ctx, []string{src}, opt)
	must(t, e)
	if report.Embedding.Queued != 1 || calls != 0 {
		t.Fatal(report, calls)
	}
	n, e := db.Draft(ctx, report.Items[0].ID, "")
	must(t, e)
	progress := func() EmbeddingStats { p, e := db.EmbeddingProgress(ctx); must(t, e); return p }
	if p := progress(); p.Queued != 1 || p.Total != 0 || !p.Authorized {
		t.Fatal(p)
	}
	must(t, db.Approve(ctx, n))
	if p := progress(); p.Ready != 1 || p.Pending != 0 || p.Queued != 0 || calls != 1 {
		t.Fatal(p, calls)
	}
	r, e := db.Import(ctx, nil, opt)
	must(t, e)
	if r.Embedding.Ready != 1 || calls != 1 {
		t.Fatal(r, calls)
	}
	must(t, os.WriteFile(src, []byte("# revised"), 0600))
	r, e = db.Import(ctx, nil, opt)
	must(t, e)
	if r.Revised != 1 || calls != 1 || r.Embedding.Queued != 1 {
		t.Fatal(r, calls)
	}
	n, e = db.Draft(ctx, n.ID, "")
	must(t, e)
	status = 503
	if e = db.Approve(ctx, n); e == nil || calls != 2 {
		t.Fatal(e, calls)
	}
	if p := progress(); p.Pending != 1 || p.Ready != 0 || p.Published != 1 {
		t.Fatal(p)
	}
	status = 200
	r, e = db.Import(ctx, nil, ImportOptions{Sync: true})
	must(t, e)
	if r.Embedding != nil || calls != 2 {
		t.Fatal("sync persisted opt-in")
	}
	r, e = db.Import(ctx, nil, opt)
	must(t, e)
	if r.Embedding.Ready != 1 || calls != 3 {
		t.Fatal(r, calls)
	}
	current, e := db.Get(ctx, n.ID, "")
	must(t, e)
	if db.allowed(current, "rerank") {
		t.Fatal("rerank grant inherited")
	}
	must(t, db.Authorize(ctx, current, "embed", true))
	if p := progress(); p.Excluded != 1 || p.Total != 0 {
		t.Fatal(p)
	}
	if _, e = db.Embed(ctx, ""); e != nil || calls != 3 {
		t.Fatal(e, calls)
	}
	must(t, db.Authorize(ctx, current, "embed", false))
	must(t, db.AuthorizeSpace(ctx, true))
	if p := progress(); p.Authorized || p.Pending != 1 {
		t.Fatal(p)
	}
	if !db.allowed(current, "embed") {
		t.Fatal("independent grant lost")
	}
}

func TestSpaceGrantIsolation(t *testing.T) {
	ctx := t.Context()
	home := t.TempDir()
	db := library(t, home, "web")
	calls := 0
	fakeEmbedding(t, db, func() int { calls++; return 200 })
	for _, s := range []*Store{library(t, home), library(t, home, "web", "other")} {
		s.Config.Remote = db.Config.Remote
		if !errors.Is(s.AuthorizeSpace(ctx, false), ErrInvalid) {
			t.Fatal("ambiguous space")
		}
	}
	must(t, db.AuthorizeSpace(ctx, false))
	old := publish(t, db, Proposal{Content: "ordinary note"})
	if calls != 0 {
		t.Fatal("ordinary publish sent content")
	}
	n, e := db.Get(ctx, old.ID, "")
	must(t, e)
	if !db.allowed(n, "embed") {
		t.Fatal(n)
	}
	other := library(t, home, "other")
	other.Config.Remote = db.Config.Remote
	publish(t, other, Proposal{Content: "private"})
	_, e = other.Embed(ctx, "")
	must(t, e)
	if calls != 0 {
		t.Fatal("cross-space leak")
	}
	original := db.Config.Remote
	db.Config.Remote.Embedding = "other"
	if db.allowed(n, "embed") {
		t.Fatal("model changed")
	}
	db.Config.Remote = original
	db.Config.Remote.BaseURL = "https://other.invalid"
	if db.allowed(n, "embed") {
		t.Fatal("provider changed")
	}
	db.Config.Remote = original
	path := filepath.Join(t.TempDir(), "a.md")
	must(t, os.WriteFile(path, []byte("pending"), 0600))
	r, e := db.Import(ctx, []string{path}, ImportOptions{Embed: true})
	must(t, e)
	draft, e := db.Draft(ctx, r.Items[0].ID, "")
	must(t, e)
	must(t, db.AuthorizeSpace(ctx, true))
	must(t, db.AuthorizeSpace(ctx, false))
	must(t, db.Approve(ctx, draft))
	if calls != 0 {
		t.Fatal("stale pending request")
	}
	_, e = db.Embed(ctx, "")
	must(t, e)
	if calls != 2 {
		t.Fatal(calls)
	}
	must(t, db.AuthorizeSpace(ctx, true))
	var count int
	must(t, db.db.QueryRow("SELECT COUNT(*) FROM vectors").Scan(&count))
	if count != 0 || db.allowed(n, "embed") {
		t.Fatal(count)
	}
}
