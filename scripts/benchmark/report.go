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

type delta struct{ Recall, MRR, Top1, P95ms float64 }

func (r *report) compare(path string) error {
	b, e := os.ReadFile(path)
	if e != nil {
		return e
	}
	var old report
	bad := errors.New("incompatible report: check baseline, coverage, query reuse, modes and valid cases")
	if json.Unmarshal(b, &old) != nil || old.ReuseQuery != r.ReuseQuery || !old.Passed || r.Baseline == "" || old.Baseline != r.Baseline || old.Coverage != r.Coverage || old.K != r.K || old.Questions != r.Questions || len(old.Modes) != len(r.Modes) {
		return bad
	}
	d := map[string]delta{}
	for name, m := range r.Modes {
		p, ok := old.Modes[name]
		if !ok || p.Valid != r.Questions || p.Degraded != 0 || len(p.Ranks) != p.Valid || m.Valid != p.Valid {
			return bad
		}
		d[name] = delta{m.Recall - p.Recall, m.MRR - p.MRR, m.Top1 - top(p, 1), m.P95ms - p.P95ms}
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
