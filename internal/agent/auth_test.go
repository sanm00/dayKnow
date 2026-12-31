package agent

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/server"
	dk "github.com/sanm00/dayKnow"
	"github.com/sanm00/dayKnow/internal/store"
)

type embeddingTransport func(*http.Request) (*http.Response, error)

func (f embeddingTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// Exercise the actual MCP handler with a synthetic, authorized library. The
// client stays open while an independent local administrator rotates the key.
func TestMCPFileCredential(t *testing.T) {
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	home := t.TempDir()
	opts := store.Options{Home: home, Spaces: []string{"example"}}
	db, err := store.Open(ctx, opts, true)
	must(err)
	defer db.Close()
	t.Setenv("DK_MCP_FIXTURE_KEY", "")
	for field, value := range map[string]string{"remote.enabled": "true", "remote.base_url": "https://embed.invalid/v1", "remote.api_key_env": "DK_MCP_FIXTURE_KEY", "index.embedding.async": "false"} {
		must(db.UpdateConfig(ctx, field, value))
	}
	old := http.DefaultTransport
	defer func() { http.DefaultTransport = old }()
	want := "fixture-hidden-one"
	calls := 0
	http.DefaultTransport = embeddingTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.String() != "https://embed.invalid/v1/embeddings" || r.Header.Get("Authorization") != "Bearer "+want {
			t.Error("incorrect endpoint or key")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"data":[{"embedding":[1,2]}]}`))}, nil
	})
	must(db.SaveKey(ctx, want))
	must(db.AuthorizeSpace(ctx, false))
	_, err = db.Propose(ctx, store.Proposal{Content: "# Fixture\nlocal example"})
	must(err)
	if calls != 1 {
		t.Fatal("missing fixture embedding")
	}
	client, err := dk.Open(ctx, dk.Options{Home: home, Spaces: []string{"example"}})
	must(err)
	defer client.Close()
	s := session{Permissions: Permissions{AllowHybrid: true, ReadOnly: true}, fixed: client, srv: server.NewMCPServer("test", dk.Version)}
	s.registerTools()
	search := func(hybrid bool, expected int) {
		t.Helper()
		var req request
		req.Params.Arguments = map[string]any{"query": "example", "hybrid": hybrid}
		result, err := s.srv.GetTool("search_knowledge").Handler(ctx, req)
		must(err)
		b, err := json.Marshal(result)
		must(err)
		if result.IsError || strings.Contains(string(b), "fixture-hidden") || calls != expected {
			t.Fatalf("unexpected MCP result or outbound count %d", calls)
		}
	}
	search(false, 1)
	search(true, 2)
	want = "fixture-hidden-two"
	must(db.SaveKey(ctx, want))
	search(true, 3)
	must(db.Logout(ctx))
	search(true, 3)
}
