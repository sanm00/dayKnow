package store

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestResumeAndThrottle(t *testing.T) {
	ctx := t.Context()
	s := library(t, t.TempDir(), "a")
	var calls, active, peak atomic.Int32
	fakeEmbedding(t, s, func() int { return 200 })
	must(t, s.AuthorizeSpace(ctx, false))
	for i := range 6 {
		publish(t, s, Proposal{Content: fmt.Sprintf("example %d", i)})
	}
	overlap := make(chan struct{})
	http.DefaultTransport = transport(func(r *http.Request) (*http.Response, error) {
		num := calls.Add(1)
		status := 200
		if num == 2 {
			status = 400
		}
		if num == 3 {
			status = 429
		}
		b, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(b), `"input":[`) {
			t.Error("expected batch")
		}
		a := active.Add(1)
		for old := peak.Load(); old < a; old = peak.Load() {
			if peak.CompareAndSwap(old, a) {
				break
			}
		}
		switch num {
		case 3:
			select {
			case <-overlap:
			case <-time.After(3 * time.Second):
				t.Error("second worker missing")
			}
		case 4:
			close(overlap)
		}
		active.Add(-1)
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(`{"data":[{"index":1,"embedding":[1]},{"index":0,"embedding":[2]}],"usage":{"total_tokens":5}}`))}, nil
	})
	o := EmbedOptions{Workers: 1, BatchSize: 2, Rate: 100, Retries: 1}
	r, e := s.EmbedWithOptions(ctx, "", o)
	if e == nil || r.Ready != 2 || r.Failed != 4 || r.Retries != 0 || r.Requests != 2 {
		t.Fatal(r, e)
	}
	o.Workers = 2
	start := time.Now()
	last := 0
	o.Progress = func(r EmbedReport) {
		if r.Ready < last {
			t.Error(r)
		}
		last = r.Ready
	}
	r, e = s.EmbedWithOptions(ctx, "", o)
	must(t, e)
	if time.Since(start) < 250*time.Millisecond || last != 6 || r.Cached != 2 || r.Ready != 6 || r.Retries != 1 || r.Tokens != 10 || peak.Load() != 2 {
		t.Fatal(r, peak.Load())
	}
	r, e = s.EmbedWithOptions(ctx, "", o)
	must(t, e)
	if r.Requests != 0 || r.Cached != 6 || calls.Load() != 5 {
		t.Fatal(r)
	}
}
func TestRevokedDuringRetry(t *testing.T) {
	ctx := t.Context()
	s := library(t, t.TempDir(), "a")
	var calls atomic.Int32
	fakeEmbedding(t, s, func() int {
		calls.Add(1)
		if e := s.AuthorizeSpace(ctx, true); e != nil {
			t.Error(e)
		}
		return 503
	})
	must(t, s.AuthorizeSpace(ctx, false))
	publish(t, s, Proposal{Content: "example"})
	r, e := s.EmbedWithOptions(ctx, "", EmbedOptions{Workers: 1, BatchSize: 1, Rate: 10, Retries: 2})
	if !errors.Is(e, ErrConflict) || calls.Load() != 1 || r.Ready != 0 {
		t.Fatal(r, e)
	}
	c, cancel := context.WithCancel(ctx)
	cancel()
	if e = (&limiter{next: time.Now().Add(time.Hour)}).wait(c); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
}
