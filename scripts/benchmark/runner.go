package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/sanm00/dayKnow/internal/config"
	"github.com/sanm00/dayKnow/internal/remote"
	"github.com/sanm00/dayKnow/internal/store"
)

func run(ctx context.Context, o options) (report, error) {
	r := report{K: o.k, Modes: map[string]score{}, Dataset: "synthetic"}
	if err := o.validateSynthetic(); err != nil {
		return r, err
	}
	opt := store.Options{Home: o.home}
	synthetic := o.cases == ""
	if synthetic {
		// Fail before creating a retained library if no credentials are available.
		if o.live {
			key := config.Default().Remote.KeyEnv
			if o.remote.Enabled {
				key = o.remote.KeyEnv
			}
			if os.Getenv(key) == "" {
				return r, errors.New("missing API key")
			}
		}
		dir, cleanup, e := libraryDir(o)
		if e != nil {
			return r, e
		}
		defer cleanup()
		if o.keep {
			r.DataDir = dir
		}
		opt = store.Options{Home: dir, Spaces: []string{"evaluation"}}
		o.cases = fixturePath
	} else {
		r.Dataset = "real"
		if o.space != "" {
			opt.Spaces = []string{o.space}
		}
	}
	s, e := store.Open(ctx, opt, synthetic)
	if e != nil {
		return r, e
	}
	defer s.Close()
	if synthetic {
		s.Config.Remote = config.Default().Remote
		s.Config.Remote.Enabled = o.live
		s.Config.Remote.Timeout = 30
	}
	if o.batch == 0 {
		o.batch = 8
	}
	if o.remote.Enabled {
		if !s.Config.Remote.Enabled {
			return r, errors.New("enable remote access in the library first")
		}
		s.Config.Remote = o.remote
	}
	cfg := s.Config.Remote
	if o.live {
		if !cfg.Enabled || (!o.remote.Enabled && (strings.TrimRight(cfg.BaseURL, "/") != "https://api.moark.com/v1" || cfg.KeyEnv != "MOARK_API_KEY")) || os.Getenv(cfg.KeyEnv) == "" {
			return r, errors.New("remote disabled, missing API key or non-Moark endpoint without explicit profile")
		}
		r.Embedding = cfg.Embedding
		r.Reranker = cfg.Rerank
	}
	var qs []question
	if o.manuals {
		r.Dataset = "manuals"
		if !synthetic || o.live || o.keep || o.extended {
			return r, errors.New("--docs is offline and isolated")
		}
		qs, e = manualCases(ctx, s)
	} else {
		qs, e = load(ctx, s, o, synthetic)
	}
	if e != nil {
		return r, e
	}
	if o.synthetic {
		r.Dataset = "v7"
		qs, e = extend(qs)
		if e != nil {
			return r, e
		}
		qs, e = addSynthetic(ctx, s, qs, o.size)
		if e != nil {
			return r, e
		}
		start := time.Now()
		if e = s.Index(ctx, "", true); e != nil {
			return r, e
		}
		r.RebuildMS = float64(time.Since(start)) / 1e6
	}
	notes, e := s.List(ctx, "", false)
	if e != nil {
		return r, e
	}
	if o.synthetic && len(notes) != o.size || synthetic && !o.manuals && !o.synthetic && len(notes) != len(qs) {
		return r, errors.New("unexpected synthetic notes")
	}
	if o.extended {
		qs, e = extend(qs)
		if e != nil {
			return r, e
		}
	}
	r.Notes = len(notes)
	r.Questions = len(qs)
	known := map[string]bool{}
	for _, n := range notes {
		known[n.ID] = true
	}
	for i, q := range qs {
		for _, id := range q.ids {
			if !known[id] {
				return r, fmt.Errorf("case %d has an unknown or unpublished ID", i+1)
			}
		}
	}
	r.Baseline = baseline(qs, notes, o, synthetic)
	modes := []string{"keyword", "guided"}
	if o.live {
		r.Usage = &usage{}
		previous := http.DefaultTransport
		http.DefaultTransport = &meter{next: previous, totals: r.Usage}
		defer func() { http.DefaultTransport = previous }()
		client := remote.Client{Config: cfg}
		if o.rerank {
			r.Dimensions, e = client.Probe(ctx)
		} else {
			var v []float64
			v, e = client.Embed(ctx, "DayKnow connectivity test")
			r.Dimensions = len(v)
			r.Reranker = ""
		}
		if e != nil {
			return r, e
		}
		if synthetic {
			batch, err := s.EmbedWithOptions(ctx, "", store.EmbedOptions{Workers: 1, BatchSize: o.batch, Rate: 2, Retries: 2})
			r.Batch = &batch
			if err != nil {
				return r, err
			}
			if batch.Ready != len(notes) {
				return r, errors.New("incomplete fixture index")
			}
		}
		r.Coverage, r.CachedChunks = s.EvaluationCoverage(ctx, notes, r.Dimensions, o.rerank)
		modes = append(modes, "vector", "hybrid")
		if o.rerank {
			modes = append(modes, "reranked")
		}
	}
	r.ReuseQuery = o.reuseQuery
	ctx, meter := store.MeasureQueries(ctx, o.reuseQuery)
	failed := false
	for _, mode := range modes {
		hits, calls, ms := meter.Stats()
		var before, after runtime.MemStats
		if o.synthetic {
			runtime.ReadMemStats(&before)
		}
		m, err := measure(ctx, s, qs, mode, o.k)
		if err == nil && o.synthetic {
			runtime.ReadMemStats(&after)
			err = evaluateSynthetic(ctx, s, mode, o.k, &m, after.TotalAlloc-before.TotalAlloc)
		}
		if err != nil {
			return r, err
		}
		h, n, d := meter.Stats()
		m.QueryCacheHits, m.QueryRequests, m.QueryNetworkMs = h-hits, n-calls, d-ms
		r.Modes[mode] = m
		if m.Degraded > 0 || m.MRR == 0 {
			failed = true
		}
	}
	if failed {
		return r, errors.New("degraded mode or no hits in a requested mode; inspect Ranks, Warnings, index and grants")
	}
	if o.synthetic {
		if err := r.checkSynthetic(); err != nil {
			return r, err
		}
	}
	r.Passed = true
	return r, nil
}

func retrieve(ctx context.Context, s *store.Store, mode string, o store.SearchOptions) (store.Results, error) {
	var r store.Results
	var err error
	r.Mode = mode
	switch mode {
	case "smart":
		return s.Smart(ctx, o, store.SmartPolicy{AllowHybrid: true, AllowRerank: true})
	case "auto":
		return s.Auto(ctx, o)
	case "guided":
		r.Items, _, _, err = s.Guided(ctx, o, s.Config.Search.Typo)
	case "keyword":
		r.Items, err = s.Search(ctx, o)
	case "vector":
		return s.VectorSearch(ctx, o)
	default:
		return s.Hybrid(ctx, o, mode == "reranked")
	}
	return r, err
}

func measure(ctx context.Context, s *store.Store, qs []question, mode string, k int) (score, error) {
	m := score{Warnings: map[string]int{}}
	var times []float64
	for i, q := range qs {
		o := store.SearchOptions{Query: q.query, Limit: k}
		start := time.Now()
		res, err := retrieve(ctx, s, mode, o)
		ms := float64(time.Since(start)) / 1e6
		if err != nil {
			return m, fmt.Errorf("%s case %d: %w", mode, i+1, err)
		}
		if (mode != "auto" && mode != "smart" && res.Mode != mode) || len(res.Warnings) > 0 {
			for _, w := range res.Warnings {
				m.Warnings[w]++
			}
			m.Degraded++
			m.Ranks = append(m.Ranks, -1)
			continue
		}
		m.Valid++
		times = append(times, ms)
		rank, hits := 0, 0
		for j, h := range res.Items {
			if h.ExampleFor == "" && slices.Contains(q.ids, h.ID) {
				hits++
				if rank == 0 {
					rank = j + 1
					m.MRR += 1 / float64(rank)
				}
			}
		}
		m.Recall += float64(hits) / float64(len(q.ids))
		m.Ranks = append(m.Ranks, rank)
	}
	if m.Valid > 0 {
		m.P50ms, m.P95ms, m.P99ms = percentiles(times)
		for _, v := range times {
			m.MeanMs += v / float64(m.Valid)
		}
		m.Top1, m.Top3, m.Top5 = top(m, 1), top(m, 3), top(m, 5)
		m.MRR /= float64(m.Valid)
		m.Recall /= float64(m.Valid)
	}
	return m, nil
}
