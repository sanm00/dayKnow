// Package remote implements the optional HTTPS embedding and reranking protocols.
package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/sanm00/dayKnow/internal/config"
	"github.com/sanm00/dayKnow/internal/credentials"
)

type Client struct {
	Config    config.Remote
	Home      string
	Transport http.RoundTripper
}

var ErrUnavailable = errors.New("remote unavailable or invalid response")

type usageKey struct{}
type Observer func(path string, tokens int, reported bool, elapsed time.Duration)

func Observe(ctx context.Context, fn Observer) context.Context {
	return context.WithValue(ctx, usageKey{}, fn)
}

func (c Client) post(ctx context.Context, path string, input, out any, usage *json.RawMessage) error {
	cfg := c.Config
	u, e := url.Parse(cfg.BaseURL)
	if !cfg.Enabled || e != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return ErrUnavailable
	}
	key := credentials.Lookup(c.Home, cfg)
	if key == "" {
		return ErrUnavailable
	}
	body, e := json.Marshal(input)
	if e != nil {
		return e
	}
	req, e := http.NewRequestWithContext(ctx, "POST", strings.TrimRight(cfg.BaseURL, "/")+path, bytes.NewReader(body))
	if e != nil {
		return ErrUnavailable
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	h := http.Client{Transport: c.Transport, Timeout: time.Duration(cfg.Timeout) * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	start := time.Now()
	if observe, _ := ctx.Value(usageKey{}).(Observer); observe != nil {
		defer func() {
			n, key := Tokens(*usage)
			observe(path, n, key != "missing" && key != "invalid" && key != "unknown", time.Since(start))
		}()
	}
	resp, e := h.Do(req)
	if e != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return &Transient{}
	}
	defer resp.Body.Close()
	if resp.StatusCode == 408 || resp.StatusCode == 429 || resp.StatusCode >= 500 {
		var delay time.Duration
		header := resp.Header.Get("Retry-After")
		if n, err := strconv.ParseUint(header, 10, 32); err == nil {
			delay = time.Duration(n) * time.Second
		} else if t, err := http.ParseTime(header); err == nil {
			delay = time.Until(t)
		}
		return &Transient{Status: resp.StatusCode, After: delay}
	}
	if resp.StatusCode != 200 {
		return fmt.Errorf("%w (HTTP %d)", ErrUnavailable, resp.StatusCode)
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(out) != nil {
		return ErrUnavailable
	}
	return nil
}

// Transient never includes credentials, the response body or request text.
type Transient struct {
	Status int
	After  time.Duration
}

func (e *Transient) Error() string {
	if e.Status == 0 {
		return "remote transport failure"
	}
	return fmt.Sprintf("remote HTTP %d", e.Status)
}
func (e *Transient) Unwrap() error { return ErrUnavailable }

func (c Client) Embed(ctx context.Context, input string) ([]float64, error) {
	v, _, err := c.Batch(ctx, []string{input})
	if err != nil {
		return nil, err
	}
	return v[0], nil
}

// Batch validates the provider's indices before associating vectors with notes.
func (c Client) Batch(ctx context.Context, input []string) ([][]float64, int, error) {
	if len(input) == 0 {
		return nil, 0, ErrUnavailable
	}
	var payload any = input
	if len(input) == 1 {
		payload = input[0]
	}
	var out struct {
		Data []struct {
			Index     *int
			Embedding []float64
		}
		Usage json.RawMessage
	}
	if e := c.post(ctx, "/embeddings", map[string]any{"model": c.Config.Embedding, "input": payload}, &out, &out.Usage); e != nil {
		return nil, 0, e
	}
	if len(out.Data) != len(input) {
		return nil, 0, ErrUnavailable
	}
	result := make([][]float64, len(input))
	for _, row := range out.Data {
		i := 0
		if row.Index != nil {
			i = *row.Index
		} else if len(input) > 1 {
			return nil, 0, ErrUnavailable
		}
		if i < 0 || i >= len(input) || result[i] != nil || len(row.Embedding) != len(out.Data[0].Embedding) {
			return nil, 0, ErrUnavailable
		}
		if _, ok := Cosine(row.Embedding, row.Embedding); !ok {
			return nil, 0, ErrUnavailable
		}
		result[i] = row.Embedding
	}
	tokens, _ := Tokens(out.Usage)
	return result, tokens, nil
}

// Probe never accepts user data. Both requests contain fixed test strings.
func (c Client) Probe(ctx context.Context) (int, error) {
	if !c.Config.Enabled {
		return 0, errors.New("remote.enabled is false")
	}
	if credentials.Lookup(c.Home, c.Config) == "" {
		return 0, errors.New("remote API key is missing")
	}
	v, e := c.Embed(ctx, "DayKnow connectivity test")
	if e != nil {
		return 0, fmt.Errorf("embedding: %w", e)
	}
	_, e = c.Rank(ctx, "test", []string{"DayKnow test", "example"})
	if e != nil {
		return len(v), fmt.Errorf("rerank: %w", e)
	}
	return len(v), nil
}

func Cosine(a, b []float64) (float64, bool) {
	if len(a) != len(b) {
		return 0, false
	}
	var aa, bb, ab float64
	for i, x := range a {
		aa += x * x
		bb += b[i] * b[i]
		ab += x * b[i]
	}
	if math.IsNaN(aa*bb) || math.IsInf(aa*bb, 0) || aa*bb == 0 {
		return 0, false
	}
	return ab / math.Sqrt(aa*bb), true
}
func (c Client) Rank(ctx context.Context, q string, docs []string) ([]int, error) {
	var out struct {
		Usage   json.RawMessage
		Results []struct {
			Index *int
			Score *float64 `json:"relevance_score"`
		}
	}
	e := c.post(ctx, "/rerank", map[string]any{"model": c.Config.Rerank, "query": q, "documents": docs, "top_n": len(docs)}, &out, &out.Usage)
	if e != nil {
		return nil, e
	}
	if len(out.Results) != len(docs) {
		return nil, ErrUnavailable
	}
	seen := map[int]bool{}
	for _, r := range out.Results {
		if r.Index == nil || r.Score == nil || *r.Index < 0 || *r.Index >= len(docs) || seen[*r.Index] {
			return nil, ErrUnavailable
		}
		seen[*r.Index] = true
	}
	sort.SliceStable(out.Results, func(i, j int) bool { return *out.Results[i].Score > *out.Results[j].Score })
	var order []int
	for _, r := range out.Results {
		order = append(order, *r.Index)
	}
	return order, nil
}
