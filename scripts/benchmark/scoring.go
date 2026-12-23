package main

import (
	"math"
	"slices"
	"strings"

	"github.com/sanm00/dayKnow/internal/store"
)

type observation struct {
	Rank                                                               int
	Top                                                                string
	Hits                                                               []string
	Recall1, Recall3, Recall5, Recall10, Precision5, NDCG10, Section10 float64
}
type documentRow struct {
	ID                 int
	Topic, Kind, Query string
	Keyword, Guided    observation
	Cited              []string
	Tokens             int
	Truncated          bool
	Evidence           float64
}

func observe(q documentCase, hits []store.Hit, paths map[string]string) observation {
	var o observation
	found, located := map[int]bool{}, map[int]bool{}
	var ideal float64
	for i := range q.needs {
		ideal += 1 / math.Log2(float64(i+2))
	}
	for i, h := range hits {
		path := paths[h.ID]
		o.Hits = append(o.Hits, path)
		if i == 0 {
			o.Top = path
		}
		for j, group := range q.needs {
			for _, t := range group {
				if path != t.path {
					continue
				}
				if excerpt := strings.Trim(h.Snippet, "… \t\n"); excerpt != "" && strings.Contains(t.section, excerpt) {
					located[j] = true
				}
				if found[j] {
					continue
				}
				found[j] = true
				if o.Rank == 0 {
					o.Rank = i + 1
				}
				if i < 1 {
					o.Recall1++
				}
				if i < 3 {
					o.Recall3++
				}
				if i < 5 {
					o.Recall5++
					o.Precision5 += 0.2
				}
				o.NDCG10 += 1 / math.Log2(float64(i+2)) / ideal
			}
		}
	}
	if n := float64(len(q.needs)); n > 0 {
		o.Recall1 /= n
		o.Recall3 /= n
		o.Recall5 /= n
		o.Recall10 = float64(len(found)) / n
		o.Section10 = float64(len(located)) / n
	}
	return o
}

// Score only the text actually returned under a verified citation, never
// the full note, another citation's text or a truncated heading.
func evidence(q documentCase, parts map[string]string) float64 {
	if len(q.needs) == 0 {
		return 0
	}
	count := 0
	for _, group := range q.needs {
		for _, t := range group {
			if strings.Contains(parts[t.path], t.marker) {
				count++
				break
			}
		}
	}
	return float64(count) / float64(len(q.needs))
}

type measurements struct {
	Recall1, Recall3, Recall5, Recall10, Precision5, NDCG10, Section10, Top1, Top3, MRR10 float64
	FalsePositives                                                                        int
	FPR, P50ms, P95ms, P99ms                                                              float64
}

func (m *measurements) record(o observation, negative bool) {
	if negative {
		if len(o.Hits) > 0 {
			m.FalsePositives++
		}
		return
	}
	m.Recall1 += o.Recall1
	m.Recall3 += o.Recall3
	m.Recall5 += o.Recall5
	m.Recall10 += o.Recall10
	m.Precision5 += o.Precision5
	m.NDCG10 += o.NDCG10
	m.Section10 += o.Section10
	if o.Rank > 0 {
		m.MRR10 += 1 / float64(o.Rank)
		if o.Rank == 1 {
			m.Top1++
		}
		if o.Rank <= 3 {
			m.Top3++
		}
	}
}
func (m *measurements) finish(pos, neg int, times []float64) {
	for _, v := range []*float64{&m.Recall1, &m.Recall3, &m.Recall5, &m.Recall10, &m.Precision5, &m.NDCG10, &m.Section10, &m.Top1, &m.Top3, &m.MRR10} {
		*v /= float64(pos)
	}
	m.FPR = float64(m.FalsePositives) / float64(neg)
	m.P50ms, m.P95ms, m.P99ms = percentiles(times)
}

type documentReport struct {
	Suite, Split, CorpusSHA256, LabelsSHA256 string
	Documents, Positive, Negative            int
	Keyword, Guided                          measurements
	Context                                  struct {
		Coverage, MeanTokens, P95ms          float64
		Truncated, Citations, FalsePositives int
	}
	OpenAndFirstSearchMS float64
	BlockedRequests      int64
	Failures             []string
	Passed               bool
	Cases                []documentRow
}

func (r *documentReport) grade(suite documentSuite) {
	r.Failures = nil
	m := r.Guided
	first, maxFalsePositive := .85, .15
	if suite.smart {
		first, maxFalsePositive = .90, .10
	}
	for _, c := range []struct {
		name string
		ok   bool
	}{
		{"Recall@10", m.Recall10 >= .95}, {"Top1", m.Top1 >= first}, {"Top3", m.Top3 >= .80}, {"MRR@10", m.MRR10 >= .75},
		{"Section@10", m.Section10 >= .90}, {"ContextEvidence", r.Context.Coverage >= .85}, {"FalsePositiveRate", m.FPR <= maxFalsePositive},
		{"ContextFalsePositiveRate", float64(r.Context.FalsePositives)/float64(r.Negative) <= maxFalsePositive}, {"Outbound", r.BlockedRequests == 0},
	} {
		if !c.ok {
			r.Failures = append(r.Failures, c.name)
		}
	}
	r.Passed = len(r.Failures) == 0
}

func percentiles(times []float64) (float64, float64, float64) {
	slices.Sort(times)
	at := func(p float64) float64 { return times[int(math.Ceil(p*float64(len(times))))-1] }
	return at(.5), at(.95), at(.99)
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
