package store

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Persist the fake endpoint just as a CLI user would, so the worker's
// fresh config check sees the same destination as the publication.
func automaticStore(t *testing.T, respond func() int) *Store {
	t.Helper()
	s := policyLibrary(t)
	fakeEmbedding(t, s, respond)
	for k, v := range map[string]string{"remote.enabled": "true", "remote.base_url": s.Config.Remote.BaseURL, "remote.api_key_env": s.Config.Remote.KeyEnv} {
		must(t, s.UpdateConfig(t.Context(), k, v))
	}
	t.Cleanup(s.background.wait.Wait)
	return s
}

func TestAutomaticPublication(t *testing.T) {
	ctx := t.Context()
	var calls atomic.Int32
	s := automaticStore(t, func() int { calls.Add(1); return 200 })
	submit := func(p Proposal) Note {
		n, e := s.ProposeAgent(ctx, p)
		must(t, e)
		s.background.wait.Wait()
		return n
	}
	submit(Proposal{Content: "before grant"})
	must(t, s.AuthorizeSpace(ctx, false))
	a := submit(Proposal{Content: "# Original\nfirst"})
	submit(a.Proposal)
	if calls.Load() != 1 {
		t.Fatal(calls.Load())
	}
	p := a.Proposal
	p.Content += "\n## New section\nsecond"
	b, e := s.ReviseAgent(ctx, a.ID, a.Revision, p)
	must(t, e)
	s.background.wait.Wait()
	if b.Status != "published" || calls.Load() != 2 {
		t.Fatal(b, calls.Load())
	}
	// The fake service only returns one embedding per request. A second
	// chunk on the retry would fail schema validation.
	progress, e := s.EmbeddingProgress(ctx)
	must(t, e)
	if progress.Ready != 2 || progress.Pending != 1 {
		t.Fatal(progress)
	}
	must(t, s.Authorize(ctx, b, "embed", true))
	p.Content += " change"
	_, e = s.ReviseAgent(ctx, b.ID, b.Revision, p)
	must(t, e)
	must(t, s.UpdateConfig(ctx, "review.mode", "manual"))
	draft := submit(Proposal{Content: "manual review"})
	if calls.Load() != 2 {
		t.Fatal(calls.Load())
	}
	must(t, s.Approve(ctx, draft))
	s.background.wait.Wait()
	if calls.Load() != 3 {
		t.Fatal(calls.Load())
	}
	must(t, s.UpdateConfig(ctx, "review.mode", "auto"))
	submit(Proposal{Content: "due", ReviewAfter: "2000-01-01"})
	submit(Proposal{Content: "flag", Tags: []string{"critical"}})
	must(t, s.UpdateConfig(ctx, "index.embedding.mode", "auto"))
	submit(Proposal{Content: "authorized", Tags: []string{"critical"}})
	if calls.Load() != 4 {
		t.Fatal(calls.Load())
	}
	submit(Proposal{Content: "password: synthetic"})
	if calls.Load() != 5 {
		t.Fatal("missing redacted automatic embedding")
	}
	submit(Proposal{Content: "protected", Tags: []string{"local-only"}})
	must(t, s.UpdateConfig(ctx, "index.embedding.mode", "manual"))
	submit(Proposal{Content: "explicit only"})
	if calls.Load() != 5 {
		t.Fatal(calls.Load())
	}
	must(t, s.CheckIndex(ctx))
}

func TestAutomaticFailureRecovery(t *testing.T) {
	ctx := t.Context()
	calls := 0
	s := automaticStore(t, func() int {
		calls++
		if calls <= 2 {
			return 503
		}
		return 200
	})
	must(t, s.UpdateConfig(ctx, "index.embedding.async", "false"))
	must(t, s.UpdateConfig(ctx, "index.embedding.retry", "1"))
	must(t, s.AuthorizeSpace(ctx, false))
	n, e := s.Propose(ctx, Proposal{Content: "searchable"})
	must(t, e)
	v, e := s.Summary(ctx, false)
	must(t, e)
	if n.Status != "published" || calls != 2 || v.Indexed != 1 || v.Failed != 1 || v.Pending != 1 {
		t.Fatal(n, v, calls)
	}
	hits, e := s.Search(ctx, SearchOptions{Query: "searchable"})
	must(t, e)
	if len(hits) != 1 {
		t.Fatal(hits)
	}
	_, e = s.EmbedWithOptions(ctx, "", EmbedOptions{FailedOnly: true, Workers: 1, Rate: 5, BatchSize: 1})
	must(t, e)
	v, e = s.Summary(ctx, false)
	must(t, e)
	if v.Failed != 0 || v.Pending != 0 || v.Embedded != 1 || calls != 3 {
		t.Fatal(v, calls)
	}
}

func TestAutomaticQueueRechecksGrant(t *testing.T) {
	ctx := t.Context()
	started, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	s := automaticStore(t, func() int {
		if calls.Add(1) == 1 {
			close(started)
			select {
			case <-release:
			case <-time.After(5 * time.Second):
				t.Error("writer blocked")
			}
		}
		return 503
	})
	must(t, s.AuthorizeSpace(ctx, false))
	_, e := s.Propose(ctx, Proposal{Content: "first"})
	must(t, e)
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("no worker")
	}
	_, e = s.Propose(ctx, Proposal{Content: "queued"})
	must(t, e)
	must(t, s.AuthorizeSpace(ctx, true))
	must(t, s.AuthorizeSpace(ctx, false))
	close(release)
	s.background.wait.Wait()
	if calls.Load() != 1 {
		t.Fatal("revoked queue sent", calls.Load())
	}
}

func TestAutomaticImportSync(t *testing.T) {
	ctx := t.Context()
	s := automaticStore(t, func() int { return 200 })
	var calls atomic.Int32
	http.DefaultTransport = transport(func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"data":[{"embedding":[1,2]}],"usage":{"total_tokens":7}}`))}, nil
	})
	must(t, s.AuthorizeSpace(ctx, false))
	file := filepath.Join(t.TempDir(), "fixture.md")
	must(t, os.WriteFile(file, []byte("# Import\nfirst"), 0600))
	_, e := s.Import(ctx, []string{file}, ImportOptions{Sync: true})
	must(t, e)
	s.background.wait.Wait()
	must(t, os.WriteFile(file, []byte("# Import\nsecond"), 0600))
	for _, dry := range []bool{true, false, false} {
		_, e = SyncFiles(ctx, Options{Home: s.home, Spaces: []string{"policy"}}, dry)
		must(t, e)
		if dry && calls.Load() != 1 {
			t.Fatal("preview sent content")
		}
	}
	_, e = s.Import(ctx, nil, ImportOptions{Sync: true, Embed: true})
	must(t, e)
	usage, e := s.Usage(ctx)
	must(t, e)
	if calls.Load() != 2 || usage["/embeddings"].Tokens != 14 {
		t.Fatal(calls.Load(), usage)
	}
}

func TestAutomaticInFlightGrantChange(t *testing.T) {
	ctx := t.Context()
	var s *Store
	s = automaticStore(t, func() int {
		if e := s.AuthorizeSpace(ctx, true); e != nil {
			t.Error(e)
		}
		if e := s.AuthorizeSpace(ctx, false); e != nil {
			t.Error(e)
		}
		return 200
	})
	must(t, s.AuthorizeSpace(ctx, false))
	_, e := s.Propose(ctx, Proposal{Content: "synthetic result"})
	must(t, e)
	s.background.wait.Wait()
	progress, e := s.EmbeddingProgress(ctx)
	must(t, e)
	if progress.Ready != 0 || progress.Pending != 1 || progress.Failed != 0 {
		t.Fatal(progress)
	}
}
