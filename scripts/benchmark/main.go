// Run from the repository root with go run ./scripts/benchmark.
package main

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/sanm00/dayKnow/internal/config"
	"github.com/sanm00/dayKnow/internal/remote"
	"github.com/sanm00/dayKnow/internal/store"
)

const fixturePath = "internal/store/testdata/retrieval.tsv"

type options struct {
	manuals              bool
	reuseQuery           bool
	extended             bool
	keep, reuse          bool
	dir, output, history string
	file, names          string
	remote               config.Remote
	batch                int
	home, space, cases   string
	global, live, rerank bool
	k                    int
}
type question struct {
	query string
	ids   []string
}
type score struct {
	QueryCacheHits, QueryRequests          int
	QueryNetworkMs                         float64
	Top1, Top3, Top5, MeanMs, P50ms, P99ms float64
	Valid, Degraded                        int
	Recall, MRR                            float64
	P95ms                                  float64
	// One-based case numbers and ranks. Zero means missed and -1 means unavailable.
	Ranks    []int
	Warnings map[string]int
}
type report struct {
	ReuseQuery          bool
	DataDir             string           `json:",omitempty"`
	Delta               map[string]delta `json:",omitempty"`
	Baseline, Coverage  string
	CachedChunks        int
	Usage               *usage `json:",omitempty"`
	Dataset             string
	K, Questions, Notes int
	Embedding, Reranker string
	Dimensions          int
	Batch               *store.EmbedReport `json:",omitempty"`
	Modes               map[string]score
	Passed              bool
}

func main() {
	var o options
	generate := flag.String("generate-cases", "", "write a new private TSV of published titles and IDs for manual review")
	check := flag.Bool("check-regression", false, "fail if Recall, MRR or Top1 drops versus --compare")
	maxP95 := flag.Int("max-p95-increase", -1, "maximum P95 increase in percent versus --compare (-1 disables)")
	flag.StringVar(&o.home, "home", os.Getenv("DAYKNOW_HOME"), "DayKnow home (defaults to ~/.dayknow)")
	flag.StringVar(&o.space, "space", "", "one real space")
	flag.BoolVar(&o.global, "default", false, "real default library")
	flag.StringVar(&o.cases, "cases", "", "real labels TSV with query and ids columns")
	flag.BoolVar(&o.live, "live", false, "allow provider calls for queries and synthetic fixtures (may incur charges)")
	flag.BoolVar(&o.rerank, "rerank", false, "also send existing rerank-authorized candidate snippets to Moark")
	flag.IntVar(&o.k, "k", 10, "top K (1-100)")
	flag.StringVar(&o.file, "providers", "", "trusted YAML profiles")
	flag.StringVar(&o.names, "provider", "", "comma-separated profile names")
	flag.IntVar(&o.batch, "batch-size", 8, "synthetic chunks per request (1-64)")
	flag.BoolVar(&o.keep, "keep", false, "retain synthetic library in .benchmark")
	flag.BoolVar(&o.reuse, "reuse", false, "reuse a retained synthetic library")
	flag.StringVar(&o.dir, "data-dir", "", "parent for retained synthetic runs")
	flag.StringVar(&o.output, "output", "", "new JSON or Markdown report (.json or .md)")
	flag.StringVar(&o.history, "compare", "", "compare against a previous single-run JSON report")
	flag.BoolVar(&o.extended, "extended", false, "include 96 bilingual paraphrases in synthetic evaluation")
	flag.BoolVar(&o.reuseQuery, "reuse-query", false, "reuse query embeddings within a live run (changes timing)")
	flag.BoolVar(&o.manuals, "docs", false, "offline bilingual DayKnow manual evaluation in a temporary library")
	flag.Parse()
	if *generate != "" {
		valid := flag.NArg() == 0 && o.global != (o.space != "")
		flag.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "generate-cases", "home", "space", "default":
			default:
				valid = false
			}
		})
		if !valid {
			fmt.Fprintln(os.Stderr, "--generate-cases accepts only --home and exactly one of --space or --default")
			os.Exit(2)
		}
		if err := generateCases(context.Background(), o, *generate); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if *maxP95 < -1 || ((*check || *maxP95 >= 0) && o.history == "") {
		fmt.Fprintln(os.Stderr, "regression checks require --compare and a nonnegative percentage or -1")
		os.Exit(2)
	}
	o.keep = o.keep || o.dir != "" || o.reuse
	if o.manuals && (o.cases != "" || o.keep || o.live || o.extended) || o.reuseQuery && !o.live || (o.keep || o.extended) && o.cases != "" || o.file != "" && (o.history != "" || strings.HasSuffix(o.output, ".md")) {
		flag.Usage()
		os.Exit(2)
	}
	sidecar := ""
	if strings.HasSuffix(o.output, ".json") && o.history != "" {
		sidecar = strings.TrimSuffix(o.output, ".json") + ".md"
		if err := checkOutput(sidecar); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
	}
	if err := checkOutput(o.output); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if o.batch < 1 || o.batch > 64 || (o.file == "") != (o.names == "") || o.file != "" && !o.live || flag.NArg() != 0 || o.k < 1 || o.k > 100 || o.rerank && !o.live || o.global && o.space != "" || (o.cases != "") != (o.global || o.space != "") {
		flag.Usage()
		os.Exit(2)
	}
	var r any
	var e error
	if o.file != "" {
		r, e = compare(context.Background(), o)
	} else {
		var single report
		single, e = run(context.Background(), o)
		if e == nil && o.history != "" {
			e = single.compare(o.history)
			if e == nil {
				e = single.checkRegression(*check, *maxP95)
			}
			if e != nil {
				single.Passed = false
			}
		}
		r = single
	}
	if o.output != "" {
		e = errors.Join(e, saveReport(o.output, r))
		if sidecar != "" {
			e = errors.Join(e, saveReport(sidecar, r))
		}
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(r); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
func run(ctx context.Context, o options) (report, error) {
	r := report{K: o.k, Modes: map[string]score{}, Dataset: "synthetic"}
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
	notes, e := s.List(ctx, "", false)
	if e != nil {
		return r, e
	}
	if synthetic && !o.manuals && len(notes) != len(qs) {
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
		m, err := measure(ctx, s, qs, mode, o.k)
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
	r.Passed = true
	return r, nil
}

func load(ctx context.Context, s *store.Store, o options, synthetic bool) ([]question, error) {
	f, e := os.Open(o.cases)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	rd := csv.NewReader(f)
	rd.Comma = '\t'
	rows, e := rd.ReadAll()
	if e != nil {
		return nil, e
	}
	header := []string{"query", "ids"}
	if synthetic {
		header = []string{"id", "body", "query"}
	}
	if len(rows) < 2 || !slices.Equal(rows[0], header) {
		return nil, errors.New("missing TSV cases or invalid header")
	}
	var qs []question
	for i, row := range rows[1:] {
		if synthetic {
			id := strings.Repeat("0", 30) + row[0]
			if o.reuse {
				n, err := s.Get(ctx, id, "project")
				if err != nil || n.Content != row[1] || n.Title != row[1] {
					return nil, errors.New("retained data does not match fixture")
				}
				qs = append(qs, question{row[2], []string{id}})
				continue
			}
			n, err := s.EvaluationDraft(id, row[1])
			if err != nil {
				return nil, err
			}
			if err = s.Approve(ctx, n); err != nil {
				return nil, err
			}
			if o.live {
				if err = s.Authorize(ctx, n, "embed", false); err != nil {
					return nil, err
				}
				if o.rerank {
					if err = s.Authorize(ctx, n, "rerank", false); err != nil {
						return nil, err
					}
				}
			}
			qs = append(qs, question{row[2], []string{n.ID}})
		} else {
			q := question{query: strings.TrimSpace(row[0])}
			for _, id := range strings.Split(row[1], ",") {
				id = strings.TrimSpace(id)
				if id == "" || q.query == "" || slices.Contains(q.ids, id) {
					return nil, fmt.Errorf("invalid case %d", i+1)
				}
				q.ids = append(q.ids, id)
			}
			qs = append(qs, q)
		}
	}
	return qs, nil
}

func measure(ctx context.Context, s *store.Store, qs []question, mode string, k int) (score, error) {
	m := score{Warnings: map[string]int{}}
	var times []float64
	for i, q := range qs {
		o := store.SearchOptions{Query: q.query, Limit: k}
		var res store.Results
		var err error
		start := time.Now()
		switch mode {
		case "guided":
			res.Mode = mode
			res.Items, _, _, err = s.Guided(ctx, o, s.Config.Search.Typo)
		case "keyword":
			res.Mode = mode
			res.Items, err = s.Search(ctx, o)
		case "vector":
			res, err = s.VectorSearch(ctx, o)
		default:
			res, err = s.Hybrid(ctx, o, mode == "reranked")
		}
		ms := float64(time.Since(start)) / 1e6
		if err != nil {
			return m, fmt.Errorf("%s case %d: %w", mode, i+1, err)
		}
		if res.Mode != mode || len(res.Warnings) > 0 {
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
			if slices.Contains(q.ids, h.ID) {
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
		slices.Sort(times)
		percentile := func(p float64) float64 { return times[int(math.Ceil(p*float64(m.Valid)))-1] }
		m.P50ms, m.P95ms, m.P99ms = percentile(.5), percentile(.95), percentile(.99)
		for _, v := range times {
			m.MeanMs += v / float64(m.Valid)
		}
		m.Top1, m.Top3, m.Top5 = top(m, 1), top(m, 3), top(m, 5)
		m.MRR /= float64(m.Valid)
		m.Recall /= float64(m.Valid)
	}
	return m, nil
}
