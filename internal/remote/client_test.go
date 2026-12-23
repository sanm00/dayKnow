package remote

import (
	"context"
	"errors"
	"github.com/sanm00/dayKnow/internal/config"
	"io"
	"math"
	"net/http"
	"strings"
	"testing"
)

func TestCosineRejectsNonFinite(t *testing.T) {
	for _, x := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		if _, ok := Cosine([]float64{x}, []float64{1}); ok {
			t.Fatal(x)
		}
	}
}

type mock func(*http.Request) (*http.Response, error)

func (f mock) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestBatchProtocol(t *testing.T) {
	cfg := config.Default().Remote
	cfg.Enabled = true
	cfg.KeyEnv = "TEST_EMBED"
	cfg.BaseURL = "https://example.invalid/v1"
	t.Setenv(cfg.KeyEnv, "synthetic")
	status := 200
	body := ""
	c := Client{Config: cfg, Transport: mock(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/v1/rerank" {
			body = `{"results":[{"index":0,"relevance_score":0.9},{"index":1,"relevance_score":0.1}]}`
		}
		return &http.Response{StatusCode: status, Header: http.Header{"Retry-After": {"3"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	run := func() ([][]float64, int, error) { return c.Batch(context.Background(), []string{"x", "y"}) }
	body = `{"data":[{"index":1,"embedding":[2]},{"index":0,"embedding":[1]}],"usage":{"total_tokens":13}}`
	v, n, e := run()
	if e != nil || n != 13 || v[0][0] != 1 || v[1][0] != 2 {
		t.Fatal(v, n, e)
	}
	for _, bad := range []string{
		`{"index":0,"embedding":[2]}`, `{"index":2,"embedding":[1]}`, `{"embedding":[1]}`, `{"index":1,"embedding":[1,2]}`, `{"index":1,"embedding":[0]}`,
	} {
		body = `{"data":[{"index":0,"embedding":[1]},` + bad + `]}`
		if _, _, e = run(); e == nil {
			t.Fatal(bad)
		}
	}
	status = 429
	_, _, e = run()
	var tmp *Transient
	if !errors.As(e, &tmp) || tmp.After.Seconds() != 3 {
		t.Fatal(e)
	}
	status = 200
	body = `{"data":[{"embedding":[1,2]}]}`
	if d, e := c.Probe(t.Context()); e != nil || d != 2 {
		t.Fatal(d, e)
	}
}
