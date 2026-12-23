package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/sanm00/dayKnow/internal/store"
)

type score struct {
	V7                                     *syntheticScore `json:",omitempty"`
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
	RebuildMS           float64 `json:",omitempty"`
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

type delta struct {
	FalsePositiveRate        float64 `json:",omitempty"`
	Recall, MRR, Top1, P95ms float64
	Improved, Worse          []int
	PreviousP95ms            float64
}

func (r report) checkRegression(quality bool, maxP95 int) error {
	var failures []string
	for name, d := range r.Delta {
		if quality && (d.Recall < 0 || d.MRR < 0 || d.Top1 < 0 || d.FalsePositiveRate > 0) {
			failures = append(failures, name+" quality")
		}
		if maxP95 >= 0 && (d.PreviousP95ms <= 0 || d.P95ms > d.PreviousP95ms*float64(maxP95)/100) {
			failures = append(failures, name+" P95")
		}
	}
	if len(failures) == 0 {
		return nil
	}
	slices.Sort(failures)
	return fmt.Errorf("regression check failed: %s", strings.Join(failures, ", "))
}

func (r *report) compare(path string) error {
	b, e := os.ReadFile(path)
	if e != nil {
		return e
	}
	var old report
	bad := errors.New("incompatible report: check baseline, coverage, query reuse, modes and valid cases")
	if json.Unmarshal(b, &old) != nil || old.ReuseQuery != r.ReuseQuery || !old.Passed || r.Baseline == "" || old.Baseline != r.Baseline || old.Coverage != r.Coverage || old.K != r.K || old.Questions != r.Questions || old.Dataset != r.Dataset || len(old.Modes) == 0 {
		return bad
	}
	for name := range old.Modes {
		if _, ok := r.Modes[name]; !ok {
			return bad
		}
	}
	d := map[string]delta{}
	for name, m := range r.Modes {
		p, ok := old.Modes[name]
		if !ok && name == "guided" {
			continue
		}
		if !ok || p.Valid != r.Questions || p.Degraded != 0 || len(p.Ranks) != p.Valid || m.Valid != p.Valid || len(m.Ranks) != p.Valid {
			return bad
		}
		change := delta{Recall: m.Recall - p.Recall, MRR: m.MRR - p.MRR, Top1: m.Top1 - top(p, 1), P95ms: m.P95ms - p.P95ms, PreviousP95ms: p.P95ms}
		if r.Dataset == "v7" {
			if m.V7 == nil || p.V7 == nil || m.V7.NegativeCases != p.V7.NegativeCases {
				return bad
			}
			change.FalsePositiveRate = m.V7.FalsePositiveRate - p.V7.FalsePositiveRate
		}
		for i, rank := range m.Ranks {
			oldRank := p.Ranks[i]
			if oldRank < 0 || oldRank > r.K || rank < 0 || rank > r.K {
				return bad
			}
			if oldRank == 0 {
				oldRank = r.K + 1
			}
			if rank == 0 {
				rank = r.K + 1
			}
			if rank < oldRank {
				change.Improved = append(change.Improved, i+1)
			}
			if rank > oldRank {
				change.Worse = append(change.Worse, i+1)
			}
		}
		d[name] = change
	}
	r.Delta = d
	return nil
}

func checkOutput(path string) error {
	if path == "" {
		return nil
	}
	if !strings.HasSuffix(path, ".json") && !strings.HasSuffix(path, ".md") {
		return errors.New("--output requires .json or .md")
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		return errors.New("choose a new report path")
	}
	return nil
}
func saveReport(path string, v any) error {
	raw, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		return e
	}
	if strings.HasSuffix(path, ".md") {
		r := v.(report)
		var b strings.Builder
		fmt.Fprintf(&b, "# DayKnow · K=%d · Passed=%t · ReuseQuery=%t\n\n|Mode|Valid|Degraded|Recall|MRR|Top1|Top3|Top5|Mean ms|P50|P95|P99|\n|---|---|---|---|---|---|---|---|---|---|---|---|\n", r.K, r.Passed, r.ReuseQuery)
		var names []string
		for n := range r.Modes {
			names = append(names, n)
		}
		slices.Sort(names)
		for _, n := range names {
			m := r.Modes[n]
			fmt.Fprintf(&b, "|%s|%d|%d|%.4f|%.4f|%.4f|%.4f|%.4f|%.2f|%.2f|%.2f|%.2f|\n", n, m.Valid, m.Degraded, m.Recall, m.MRR, m.Top1, m.Top3, m.Top5, m.MeanMs, m.P50ms, m.P95ms, m.P99ms)
		}
		if r.Dataset == "v7" {
			fmt.Fprintf(&b, "\n%d notes · rebuild %.2f ms\n\n|Mode|Group|Found|First|Total|\n|---|---|---:|---:|---:|\n", r.Notes, r.RebuildMS)
			for _, name := range names {
				v := r.Modes[name].V7
				for _, group := range append([]string{"legacy"}, syntheticGroups...) {
					g := v.Groups[group]
					fmt.Fprintf(&b, "|%s|%s|%d|%d|%d|\n", name, group, g.Found, g.First, g.Count)
				}
			}
			for _, name := range names {
				v := r.Modes[name].V7
				fmt.Fprintf(&b, "\n%s · false positives %d/%d · allocated %d bytes/query\n", name, len(v.FalsePositives), v.NegativeCases, v.AllocBytesPerQuery)
			}
		}
		if len(r.Delta) > 0 {
			if _, ok := r.Delta["guided"]; !ok {
				fmt.Fprintln(&b, "\nGuided has no historical score. Deltas cover shared modes only.")
			}
			fmt.Fprintln(&b, "\n|Mode|Δ Recall|Δ MRR|Δ Top1|Δ P95 ms|Improved|Worse|\n|---|---:|---:|---:|---:|---:|---:|")
			for _, name := range names {
				d, ok := r.Delta[name]
				if !ok {
					continue
				}
				fmt.Fprintf(&b, "|%s|%+.4f|%+.4f|%+.4f|%+.2f|%d|%d|\n", name, d.Recall, d.MRR, d.Top1, d.P95ms, len(d.Improved), len(d.Worse))
			}
		}
		fmt.Fprintf(&b, "\n```json\n%s\n```\n", raw)
		raw = []byte(b.String())
	}
	f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	_, e = f.Write(raw)
	return errors.Join(e, f.Close())
}
