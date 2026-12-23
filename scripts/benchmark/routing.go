package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"

	"github.com/sanm00/dayKnow/internal/fixture"
	"github.com/sanm00/dayKnow/internal/store"
)

type routingScore struct {
	score
	Embeddings, Reranks int64
}

type routingReport struct {
	Dataset                             string
	Questions                           int
	Modes                               map[string]routingScore
	EmbeddingReduction, RerankReduction float64
	Documents, Positive, Negative       int
	CorpusSHA256, LabelsSHA256          string
	Smart                               measurements
	ContextCoverage                     float64
	ContextFalsePositives               int
	BlockedRequests                     int64
	Failures                            []string
	Passed                              bool
}

// Run only in the standalone benchmark. Replace the transport before enabling
// the synthetic client's endpoints. The real document phase always denies HTTP.
func simulatedRoutes(ctx context.Context) (routingReport, error) {
	r := routingReport{Dataset: "v10-offline", Modes: map[string]routingScore{}}
	old := http.DefaultTransport
	http.DefaultTransport = fixture.Model{}
	defer func() { http.DefaultTransport = old }()
	home, err := os.MkdirTemp("", "dk-routing-*")
	if err != nil {
		return r, err
	}
	defer os.RemoveAll(home)
	s, err := store.Open(ctx, store.Options{Home: home, Spaces: []string{"synthetic"}}, true)
	if err != nil {
		return r, err
	}
	defer s.Close()
	cfg := &s.Config.Remote
	cfg.BaseURL, cfg.Enabled, cfg.KeyEnv = "https://model.invalid/v1", true, "DK_SYNTHETIC_V10_KEY"
	prev, ok := os.LookupEnv(cfg.KeyEnv)
	if err = os.Setenv(cfg.KeyEnv, "fixture"); err != nil {
		return r, err
	}
	defer func() {
		if ok {
			os.Setenv(cfg.KeyEnv, prev)
		} else {
			os.Unsetenv(cfg.KeyEnv)
		}
	}()
	qs, err := load(ctx, s, options{cases: fixturePath, live: true, rerank: true}, true)
	if err != nil {
		return r, err
	}
	embedded, err := s.EmbedWithOptions(ctx, "", store.EmbedOptions{Workers: 1, BatchSize: 1, Rate: 100})
	if err != nil {
		return r, err
	}
	if embedded.Ready != len(qs) {
		return r, errors.New("incomplete fixture vectors")
	}
	qs, err = extend(qs)
	if err != nil {
		return r, err
	}
	r.Questions = len(qs)
	for _, mode := range []string{"guided", "vector", "hybrid", "reranked", "auto", "smart"} {
		before, err := s.Usage(ctx)
		if err != nil {
			return r, err
		}
		m, err := measure(ctx, s, qs, mode, 10)
		if err != nil {
			return r, err
		}
		if m.Valid != len(qs) {
			return r, fmt.Errorf("incomplete %s evaluation: %v", mode, m.Warnings)
		}
		after, err := s.Usage(ctx)
		if err != nil {
			return r, err
		}
		r.Modes[mode] = routingScore{m, after["/embeddings"].Requests - before["/embeddings"].Requests, after["/rerank"].Requests - before["/rerank"].Requests}
	}
	smart := r.Modes["smart"]
	embed, rank := r.Modes["hybrid"].Embeddings, r.Modes["reranked"].Reranks
	if embed != int64(len(qs)) || rank != int64(len(qs)) {
		return r, errors.New("unexpected mock request baseline")
	}
	r.EmbeddingReduction = 1 - float64(smart.Embeddings)/float64(embed)
	r.RerankReduction = 1 - float64(smart.Reranks)/float64(rank)
	return r, nil
}

// Combine simulated request counts and the Smart acceptance run. The
// latter is also part of the document matrix and must only be run once.
func evaluateRouting(ctx context.Context, v documentReport) (routingReport, error) {
	r, err := simulatedRoutes(ctx)
	if err != nil {
		return r, err
	}
	r.Positive, r.Negative = v.Positive, v.Negative
	r.Documents, r.CorpusSHA256, r.LabelsSHA256 = v.Documents, v.CorpusSHA256, v.LabelsSHA256
	r.Smart, r.ContextCoverage, r.ContextFalsePositives, r.BlockedRequests = v.Guided, v.Context.Coverage, v.Context.FalsePositives, v.BlockedRequests
	r.Failures = append(r.Failures, v.Failures...)
	if r.EmbeddingReduction < .60 {
		r.Failures = append(r.Failures, "EmbeddingReduction")
	}
	if r.RerankReduction < .70 {
		r.Failures = append(r.Failures, "RerankReduction")
	}
	if r.Modes["smart"].Recall < .95 {
		r.Failures = append(r.Failures, "SyntheticRecall")
	}
	r.Passed = len(r.Failures) == 0
	return r, nil
}
