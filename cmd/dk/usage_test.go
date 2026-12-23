package main

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/sanm00/dayKnow/internal/remote"
	"github.com/sanm00/dayKnow/internal/store"
)

type usageTransport struct{ usage string }

func (m usageTransport) RoundTrip(*http.Request) (*http.Response, error) {
	body := `{"data":[{"embedding":[1,2]}],"usage":` + m.usage + `}`
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
}

// Exercise the full simulated response -> observer -> SQLite -> CLI path.
func TestUsageDiagnostics(t *testing.T) {
	ctx := t.Context()
	home := t.TempDir()
	t.Setenv("DAYKNOW_HOME", home)
	s, err := store.Open(ctx, store.Options{Home: home}, true)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	cfg := s.Config.Remote
	cfg.Enabled, cfg.KeyEnv, cfg.BaseURL = true, "DK_USAGE_TEST_KEY", "https://test.invalid/v1"
	t.Setenv(cfg.KeyEnv, "synthetic")
	for _, tc := range []struct {
		usage, want                string
		requests, reported, tokens int
	}{
		{"", "no_requests", 0, 0, 0},
		{"null", "unknown", 1, 0, 0},
		{`{"total_tokens":0,"prompt_tokens":22}`, "reported_zero", 2, 1, 0},
		{`{"totalTokens":17}`, "reported", 3, 2, 17},
		{`{"input_tokens":4}`, "reported", 4, 3, 21},
	} {
		if tc.usage != "" {
			c := remote.Client{Config: cfg, Transport: usageTransport{tc.usage}}
			if _, err := c.Embed(s.TrackUsage(ctx), "synthetic"); err != nil {
				t.Fatal(err)
			}
		}
		var response struct {
			Data map[string]struct {
				Status   string `json:"token_status"`
				Requests int    `json:"requests"`
				Reported int    `json:"responses_with_tokens"`
				Tokens   int    `json:"reported_tokens"`
			}
		}
		out, err := os.CreateTemp(t.TempDir(), "stats")
		if err != nil {
			t.Fatal(err)
		}
		cli := (&cli{}).root()
		cli.SetArgs([]string{"stats", "--usage", "--json"})
		func() {
			stdout := os.Stdout
			os.Stdout = out
			defer func() { os.Stdout = stdout }()
			err = cli.ExecuteContext(ctx)
		}()
		if err != nil {
			t.Fatal(err)
		}
		if _, err = out.Seek(0, 0); err != nil {
			t.Fatal(err)
		}
		err = json.NewDecoder(out).Decode(&response)
		out.Close()
		if err != nil {
			t.Fatal(err)
		}
		got := response.Data["/embeddings"]
		t.Logf("%+v", got)
		if got.Status != tc.want || got.Requests != tc.requests || got.Reported != tc.reported || got.Tokens != tc.tokens {
			t.Fatal(tc, got)
		}
	}
}
