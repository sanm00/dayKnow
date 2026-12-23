package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/sanm00/dayKnow/internal/remote"
)

// Count provider-reported usage without logging request or response data.
type usage struct {
	Requests, ResponsesWithUsage, ReportedTokens int
	Endpoints                                    map[string]*calls
}
type calls struct {
	UsageFields                                                map[string]map[string]int
	Requests, ResponsesWithUsage, ReportedTokens, Zero, Failed int
	ElapsedMs                                                  float64
	Fields                                                     map[string]int
}
type meter struct {
	next   http.RoundTripper
	mu     sync.Mutex
	totals *usage
}

func (m *meter) RoundTrip(req *http.Request) (*http.Response, error) {
	start := time.Now()
	var shape map[string]string
	tokens, field := 0, "failed"
	defer func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.totals.Endpoints == nil {
			m.totals.Endpoints = map[string]*calls{}
		}
		endpoint := "embeddings"
		if strings.HasSuffix(req.URL.Path, "/rerank") {
			endpoint = "rerank"
		}
		c := m.totals.Endpoints[endpoint]
		if c == nil {
			c = &calls{Fields: map[string]int{}}
			m.totals.Endpoints[endpoint] = c
		}
		c.Requests++
		m.totals.Requests++
		c.ElapsedMs += float64(time.Since(start)) / 1e6
		c.Fields[field]++
		if c.UsageFields == nil {
			c.UsageFields = map[string]map[string]int{}
		}
		for name, kind := range shape {
			if c.UsageFields[name] == nil {
				if len(c.UsageFields) >= 64 {
					continue
				}
				c.UsageFields[name] = map[string]int{}
			}
			c.UsageFields[name][kind]++
		}
		switch field {
		case "failed":
			c.Failed++
		case "missing", "unknown", "invalid":
		default:
			c.ResponsesWithUsage++
			m.totals.ResponsesWithUsage++
			c.ReportedTokens += tokens
			m.totals.ReportedTokens += tokens
			if tokens == 0 {
				c.Zero++
			}
		}
	}()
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
	var body struct{ Usage json.RawMessage }
	if json.Unmarshal(raw, &body) == nil {
		tokens, field = remote.Tokens(body.Usage)
		shape = usageShape(body.Usage)
	}
	return resp, nil
}

// Inspect only usage metadata. Do not retain payloads, strings or field values.
var fieldName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,47}$`)

func usageShape(raw json.RawMessage) map[string]string {
	fields := map[string]string{}
	var walk func(string, json.RawMessage, int)
	walk = func(prefix string, data json.RawMessage, depth int) {
		var obj map[string]json.RawMessage
		if depth > 2 || json.Unmarshal(data, &obj) != nil {
			return
		}
		for k, v := range obj {
			if len(fields) >= 48 {
				return
			}
			if !fieldName.MatchString(k) {
				continue
			}
			path := prefix + k
			switch v[0] {
			case '{':
				fields[path] = "object"
				walk(path+".", v, depth+1)
			case '[':
				fields[path] = "array"
			case '"':
				fields[path] = "string"
			case 'n':
				fields[path] = "null"
			case 't', 'f':
				fields[path] = "boolean"
			default:
				fields[path] = "integer"
				if bytes.ContainsAny(v, ".eE") {
					fields[path] = "decimal"
				} else if strings.TrimSpace(string(v)) == "0" {
					fields[path] = "integer_zero"
				}
			}
		}
	}
	walk("", raw, 0)
	return fields
}
