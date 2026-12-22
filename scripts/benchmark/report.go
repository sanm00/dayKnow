package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/sanm00/dayKnow/internal/config"
)

func libraryDir(o options) (string, func(), error) {
	if !o.keep {
		d, e := os.MkdirTemp("", "dk-benchmark-*")
		return d, func() { os.RemoveAll(d) }, e
	}
	base := o.dir
	if base == "" {
		base = ".benchmark"
	}
	raw, e := os.ReadFile(fixturePath)
	if e != nil {
		return "", nil, e
	}
	cfg := o.remote
	if !cfg.Enabled {
		cfg = config.Default().Remote
	}
	key := fmt.Sprintf("%x", sha256.Sum256(fmt.Appendf(raw, "\x00%#v/%t/%t", cfg, o.live, o.rerank)))
	dir := filepath.Join(base, key)
	marker := filepath.Join(dir, ".fixture")
	if o.reuse {
		b, err := os.ReadFile(marker)
		if err != nil || string(b) != key {
			return "", nil, errors.New("no matching retained library; run --keep with the same models and modes first")
		}
	} else {
		if err := os.MkdirAll(base, 0700); err != nil {
			return "", nil, err
		}
		if err := os.Mkdir(dir, 0700); err != nil {
			return "", nil, fmt.Errorf("create benchmark library (use --reuse for existing data): %w", err)
		}
		if err := os.WriteFile(marker, []byte(key), 0600); err != nil {
			return "", nil, err
		}
	}
	return dir, func() {}, nil
}

func top(m score, k int) float64 {
	n := 0
	for _, rank := range m.Ranks {
		if rank > 0 && rank <= k {
			n++
		}
	}
	return float64(n) / float64(m.Valid)
}

type delta struct {
	Recall, MRR, Top1, P95ms float64
	Improved, Worse          []int
	PreviousP95ms            float64
}

func (r report) checkRegression(quality bool, maxP95 int) error {
	var failures []string
	for name, d := range r.Delta {
		if quality && (d.Recall < 0 || d.MRR < 0 || d.Top1 < 0) {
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
