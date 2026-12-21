// Package remote implements the optional HTTPS embedding and reranking protocols.
package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/sanm00/dayKnow/internal/config"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"
)

type Client struct {
	Config    config.Remote
	Transport http.RoundTripper
}

var ErrUnavailable = errors.New("remote unavailable or invalid response")

func (c Client) post(ctx context.Context, path string, input, out any) error {
	cfg := c.Config
	u, e := url.Parse(cfg.BaseURL)
	if !cfg.Enabled || e != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return ErrUnavailable
	}
	key := os.Getenv(cfg.KeyEnv)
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
	resp, e := h.Do(req)
	if e != nil {
		return ErrUnavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(out) != nil {
		return ErrUnavailable
	}
	return nil
}
func (c Client) Embed(ctx context.Context, input string) ([]float64, error) {
	var out struct {
		Data []struct{ Embedding []float64 }
	}
	e := c.post(ctx, "/embeddings", map[string]any{"model": c.Config.Embedding, "input": input}, &out)
	if e != nil || len(out.Data) != 1 {
		return nil, ErrUnavailable
	}
	v := out.Data[0].Embedding
	if _, ok := Cosine(v, v); !ok {
		return nil, ErrUnavailable
	}
	return v, nil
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
	if aa == 0 || bb == 0 || math.IsInf(aa*bb, 0) || aa*bb == 0 {
		return 0, false
	}
	return ab / math.Sqrt(aa*bb), true
}
func (c Client) Rank(ctx context.Context, q string, docs []string) ([]int, error) {
	var out struct {
		Results []struct {
			Index *int
			Score *float64 `json:"relevance_score"`
		}
	}
	e := c.post(ctx, "/rerank", map[string]any{"model": c.Config.Rerank, "query": q, "documents": docs, "top_n": len(docs)}, &out)
	if e != nil || len(out.Results) != len(docs) {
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
