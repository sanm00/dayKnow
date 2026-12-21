package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"sync"
)

// Count provider-reported usage without logging request or response data.
type usage struct {
	Requests, ResponsesWithUsage, ReportedTokens int
}
type meter struct {
	next   http.RoundTripper
	mu     sync.Mutex
	totals *usage
}

func (m *meter) RoundTrip(req *http.Request) (*http.Response, error) {
	m.mu.Lock()
	m.totals.Requests++
	m.mu.Unlock()
	resp, err := m.next.RoundTrip(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		return resp, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	resp.Body = io.NopCloser(bytes.NewReader(raw))
	var body struct {
		Usage struct {
			Total *int `json:"total_tokens"`
		}
	}
	if json.Unmarshal(raw, &body) == nil && body.Usage.Total != nil && *body.Usage.Total >= 0 {
		m.mu.Lock()
		m.totals.ResponsesWithUsage++
		m.totals.ReportedTokens += *body.Usage.Total
		m.mu.Unlock()
	}
	return resp, nil
}
