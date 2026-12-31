package store

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sanm00/dayKnow/internal/credentials"
	"github.com/sanm00/dayKnow/internal/remote"
)

func TestCredentialLifecycle(t *testing.T) {
	ctx := t.Context()
	s := automaticStore(t, func() int { return 200 })
	cfg := s.Config.Remote
	t.Setenv(cfg.KeyEnv, "")
	c := s.RemoteClient()
	expected := "synthetic-one"
	calls := 0
	c.Transport = transport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Header.Get("Authorization") != "Bearer "+expected || r.URL.Host != "embed.invalid" {
			t.Error("unexpected credential or destination")
		}
		body := `{"data":[{"embedding":[1,2]}]}`
		if r.URL.Path == "/v1/rerank" {
			body = `{"results":[{"index":0,"relevance_score":1},{"index":1,"relevance_score":0}]}`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	probe := func(source, file string) {
		t.Helper()
		status := s.AuthStatus()
		if status.Source != source || status.File != file {
			t.Fatal(status)
		}
		before := calls
		_, err := c.Probe(ctx)
		if source == "none" {
			if err == nil || calls != before {
				t.Fatal("request without a credential")
			}
		} else if err != nil || calls != before+2 {
			t.Fatal("probe failed", err)
		}
	}
	probe("none", "missing")
	must(t, s.SaveKey(ctx, expected))
	probe("file", "ready")
	if os.Getenv(cfg.KeyEnv) != "" || credentials.Lookup("", cfg) != "" {
		t.Fatal("credential escaped its library")
	}
	other := policyLibrary(t)
	if credentials.Lookup(other.Home(), cfg) != "" {
		t.Fatal("credential shared across homes")
	}
	for _, key := range []string{"", "\n", "two lines\nsecret", "a\x00b", "secret\rvalue", strings.Repeat("a", credentials.MaxKey+1)} {
		if err := s.SaveKey(ctx, key); !errors.Is(err, ErrInvalid) || strings.Contains(err.Error(), "secret") {
			t.Fatal("unsafe input was accepted or printed")
		}
	}
	probe("file", "ready")
	// Another process rotates the key while the original client stays alive.
	writer, err := Open(ctx, Options{Home: s.Home()}, false)
	must(t, err)
	defer writer.Close()
	expected = "synthetic-env"
	t.Setenv(cfg.KeyEnv, expected)
	must(t, writer.SaveKey(ctx, "synthetic-two"))
	probe("environment", "ready")
	t.Setenv(cfg.KeyEnv, "")
	expected = "synthetic-two"
	probe("file", "ready")
	for _, url := range []string{"https://other.invalid/v1", cfg.BaseURL + "/different"} {
		c.Config.BaseURL = url
		if _, err := c.Embed(ctx, "fixture"); !errors.Is(err, remote.ErrUnavailable) {
			t.Fatal("sent credential to changed URL")
		}
	}
	c.Config = cfg
	c.Config.KeyEnv = "DK_NEW_AUTH_TEST"
	t.Setenv(c.Config.KeyEnv, "")
	if _, err := c.Embed(ctx, "fixture"); !errors.Is(err, remote.ErrUnavailable) {
		t.Fatal("sent credential for another variable")
	}
	c.Config = cfg
	must(t, writer.UpdateConfig(ctx, "remote.base_url", "https://other.invalid/v1"))
	if writer.AuthStatus().File != "mismatch" || writer.AuthStatus().Source != "none" {
		t.Fatal(writer.AuthStatus())
	}
	if err := s.SaveKey(ctx, "stale"); !errors.Is(err, ErrConflict) {
		t.Fatal("stale login")
	}
	t.Setenv(cfg.KeyEnv, "synthetic-two")
	must(t, writer.Logout(ctx))
	probe("environment", "missing")
	t.Setenv(cfg.KeyEnv, "")
	probe("none", "missing")
	must(t, writer.Logout(ctx))
}

func TestCredentialFileSafety(t *testing.T) {
	s := policyLibrary(t)
	ctx := t.Context()
	t.Setenv(s.Config.Remote.KeyEnv, "")
	path := filepath.Join(s.Home(), credentials.Filename)
	must(t, s.SaveKey(ctx, "synthetic-credential"))
	info, err := os.Stat(path)
	must(t, err)
	if info.Mode().Perm() != 0600 {
		t.Fatal(info.Mode())
	}
	blocked := func(state string) {
		t.Helper()
		if a := s.AuthStatus(); a.Source != "none" || a.File != state {
			t.Fatal(a)
		}
		if credentials.Lookup(s.Home(), s.Config.Remote) != "" || s.SaveKey(ctx, "replacement") == nil || s.Logout(ctx) == nil {
			t.Fatal("unsafe file read, replaced or removed")
		}
	}
	must(t, os.Chmod(path, 0644))
	blocked("unsafe")
	must(t, os.Chmod(path, 0600))
	other := filepath.Join(t.TempDir(), "outside")
	must(t, os.Link(path, other))
	blocked("unsafe")
	must(t, os.Remove(path))
	must(t, os.Symlink(other, path))
	blocked("unsafe")
	must(t, os.Remove(path))
	must(t, os.WriteFile(path, []byte(`{"api_key":"never-print"`), 0600))
	blocked("invalid")
	t.Setenv(s.Config.Remote.KeyEnv, "override")
	if s.AuthStatus().Source != "environment" || credentials.Lookup(s.Home(), s.Config.Remote) != "override" {
		t.Fatal("override failed")
	}
	if _, err := s.Search(ctx, SearchOptions{Query: "local"}); err != nil {
		t.Fatal("local search failed", err)
	}
}

func TestCredentialIsolation(t *testing.T) {
	s := policyLibrary(t)
	ctx := t.Context()
	t.Setenv(s.Config.Remote.KeyEnv, "")
	const key = "synthetic-isolation-credential"
	must(t, s.SaveKey(ctx, key))
	raw, err := os.ReadFile(filepath.Join(s.Home(), credentials.Filename))
	must(t, err)
	if _, err := s.Propose(ctx, Proposal{Content: string(raw)}); !errors.Is(err, ErrInvalid) {
		t.Fatal("credential added to notes")
	}
	if _, err := parseImport(raw, "renamed.md", ImportOptions{}); !errors.Is(err, ErrInvalid) {
		t.Fatal("credential imported")
	}
	b, err := json.Marshal([]any{s.Config, s.AuthStatus(), s.Diagnostics(ctx)})
	must(t, err)
	if strings.Contains(string(b), key) {
		t.Fatal("credential in metadata")
	}
	dst := filepath.Join(t.TempDir(), "backup")
	must(t, s.Backup(ctx, dst))
	if _, err := os.Stat(filepath.Join(dst, credentials.Filename)); !os.IsNotExist(err) {
		t.Fatal("credential in backup")
	}
	must(t, os.WriteFile(filepath.Join(dst, credentials.Filename), raw, 0600))
	restored := filepath.Join(t.TempDir(), "restored")
	must(t, Restore(ctx, dst, restored))
	if _, err := os.Stat(filepath.Join(restored, credentials.Filename)); !os.IsNotExist(err) {
		t.Fatal("restored credential")
	}
}

func TestFileCredentialAutomaticEmbedding(t *testing.T) {
	ctx := t.Context()
	calls := 0
	s := automaticStore(t, func() int { calls++; return 200 })
	t.Setenv(s.Config.Remote.KeyEnv, "")
	must(t, s.UpdateConfig(ctx, "index.embedding.async", "false"))
	must(t, s.SaveKey(ctx, "synthetic"))
	_, err := s.Propose(ctx, Proposal{Content: "without grant"})
	must(t, err)
	if calls != 0 {
		t.Fatal("login granted outbound permission")
	}
	must(t, s.AuthorizeSpace(ctx, false))
	_, err = s.Propose(ctx, Proposal{Content: "with grant"})
	must(t, err)
	if calls != 1 {
		t.Fatal("automatic embedding did not load credential")
	}
	if _, err := s.embedQuery(ctx, "synthetic", 2); err != nil || calls != 2 {
		t.Fatal("query embedding did not load credential", err)
	}
}
