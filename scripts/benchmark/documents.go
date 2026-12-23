package main

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"time"

	dk "github.com/sanm00/dayKnow"
	"github.com/sanm00/dayKnow/internal/store"
)

// The fixed manifest and labels are shared by both document retrieval modes.
//
//go:embed testdata/documents.txt
var documentFiles string

//go:embed testdata/documents.tsv
var documentLabels string

//go:embed testdata/verification.tsv
var verificationLabels string

type documentSuite struct {
	files, labels string
	dev, accept   int
	smart         bool
}

func documents(smart bool) documentSuite {
	return documentSuite{files: documentFiles, labels: documentLabels, dev: 66, accept: 100, smart: smart}
}

func (s documentSuite) version() string {
	if s.smart {
		return "v10"
	}
	return "v9"
}

type target struct{ path, marker, section string }
type documentCase struct {
	id                 int
	topic, kind, query string
	needs              [][]target // AND of groups, OR of alternative sources within each group
}

func sections(body string) []string {
	var parts []string
	start := 0
	fence := ""
	for offset, line := 0, ""; offset < len(body); {
		line, _, _ = strings.Cut(body[offset:], "\n")
		t := strings.TrimSpace(line)
		if fence != "" {
			if strings.HasPrefix(t, fence) {
				fence = ""
			}
		} else if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			fence = t[:3]
		} else if strings.HasPrefix(line, "#") && strings.HasPrefix(strings.TrimLeft(line, "#"), " ") {
			if offset > start {
				parts = append(parts, body[start:offset])
			}
			start = offset
		}
		offset += len(line) + 1
	}
	return append(parts, body[start:])
}

func (suite documentSuite) readCases(split string, docs map[string]string) ([]documentCase, error) {
	var qs []documentCase
	topics, queries := map[string]bool{}, map[string]bool{}
	for i, line := range strings.Split(strings.TrimSpace(suite.labels), "\n")[1:] {
		f := strings.Split(line, "\t")
		if len(f) != 6 || topics[f[1]] || f[0] != "dev" && f[0] != "accept" {
			return nil, fmt.Errorf("bad case row %d", i+2)
		}
		topics[f[1]] = true
		var needs [][]target
		if (f[5] == "-") != (f[2] == "negative") || f[1] == "" {
			return nil, fmt.Errorf("invalid case kind at row %d", i+2)
		}
		if f[5] != "-" {
			for group := range strings.SplitSeq(f[5], ";") {
				var alts []target
				for a := range strings.SplitSeq(group, "|") {
					path, marker, _ := strings.Cut(a, ":")
					var section string
					for _, part := range sections(docs[path]) {
						if strings.Contains(part, marker) {
							section = part
							break
						}
					}
					if marker == "" || section == "" {
						return nil, fmt.Errorf("missing evidence for %s in %s", f[1], path)
					}
					alts = append(alts, target{path, marker, section})
				}
				needs = append(needs, alts)
			}
		}
		for j, q := range f[3:5] {
			if queries[q] || q == "" {
				return nil, fmt.Errorf("duplicate or empty query at row %d", i+2)
			}
			queries[q] = true
			if f[0] == split {
				qs = append(qs, documentCase{i*2 + j + 1, f[1], f[2], q, needs})
			}
		}
	}
	want := map[string]int{"dev": suite.dev, "accept": suite.accept}[split]
	if want == 0 || len(qs) != want || len(queries) != suite.dev+suite.accept {
		return nil, fmt.Errorf("expected %d dev and %d accept cases", suite.dev, suite.accept)
	}
	return qs, nil
}

type denyRequests struct{ count atomic.Int64 }

func (d *denyRequests) RoundTrip(*http.Request) (*http.Response, error) {
	d.count.Add(1)
	return nil, errors.New("offline benchmark rejects HTTP")
}

func (suite documentSuite) run(ctx context.Context, split string) (documentReport, error) {
	// The verification fixture has its own labels and numbering.
	r := documentReport{Suite: suite.version(), Split: split}
	if split == "verify" {
		suite.labels, suite.dev, suite.accept = verificationLabels, 0, 50
		split = "accept"
	}
	r.LabelsSHA256 = fmt.Sprintf("%x", sha256.Sum256([]byte(suite.labels)))
	// This command runs alone in the benchmark process.
	block := new(denyRequests)
	old := http.DefaultTransport
	http.DefaultTransport = block
	defer func() { http.DefaultTransport = old }()
	home, e := os.MkdirTemp("", "dk-"+suite.version()+"-*")
	if e != nil {
		return r, e
	}
	defer os.RemoveAll(home)
	opt := store.Options{Home: home, Spaces: []string{"project-test"}}
	s, e := store.Open(ctx, opt, true)
	if e != nil {
		return r, e
	}
	defer s.Close()
	docs, paths := map[string]string{}, map[string]string{}
	hash := sha256.New()
	root, e := os.OpenRoot(".")
	if e != nil {
		return r, e
	}
	defer root.Close()
	for path := range strings.FieldsSeq(suite.files) {
		if !strings.HasSuffix(path, ".md") {
			return r, fmt.Errorf("expected Markdown document: %s", path)
		}
		info, e := root.Lstat(path)
		if e != nil || !info.Mode().IsRegular() || docs[path] != "" {
			return r, fmt.Errorf("invalid corpus file %s", path)
		}
		raw, e := root.ReadFile(path)
		if e != nil {
			return r, e
		}
		if len(raw) == 0 {
			return r, fmt.Errorf("empty document: %s", path)
		}
		fmt.Fprintf(hash, "%s %x\n", path, sha256.Sum256(raw))
		docs[path] = string(raw)
		first, _, _ := strings.Cut(docs[path], "\n")
		title := strings.TrimPrefix(first, "# ")
		id := fmt.Sprintf("%.16x", sha256.Sum256([]byte(path)))
		n, e := s.EvaluationDocument(id, title, docs[path])
		if e != nil {
			return r, e
		}
		if e = s.Approve(ctx, n); e != nil {
			return r, e
		}
		paths[id] = path
	}
	r.Documents = len(docs)
	r.CorpusSHA256 = fmt.Sprintf("%x", hash.Sum(nil))
	qs, e := suite.readCases(split, docs)
	if e != nil {
		return r, e
	}
	if e = s.CheckIndex(ctx); e != nil {
		return r, e
	}
	start := time.Now()
	c, e := dk.Open(ctx, opt)
	if e != nil {
		return r, e
	}
	defer c.Close()
	local := c.LocalSearch
	var policy *dk.SmartPolicy
	if suite.smart {
		policy = &dk.SmartPolicy{AllowHybrid: true, AllowRerank: true}
		local = func(ctx context.Context, o dk.SearchOptions) ([]dk.Hit, error) {
			res, err := c.Smart(ctx, o, *policy)
			return res.Items, err
		}
	}
	if _, e = local(ctx, dk.SearchOptions{Query: qs[0].query, Limit: 10}); e != nil {
		return r, e
	}
	r.OpenAndFirstSearchMS = float64(time.Since(start)) / 1e6
	var kt, gt, ct []float64
	for _, q := range qs {
		row := documentRow{ID: q.id, Topic: q.topic, Kind: q.kind, Query: q.query}
		negative := len(q.needs) == 0
		if negative {
			r.Negative++
		} else {
			r.Positive++
		}
		o := dk.SearchOptions{Query: q.query, Limit: 10}
		start = time.Now()
		k, e := c.Search(ctx, o)
		if e != nil {
			return r, e
		}
		kt = append(kt, float64(time.Since(start))/1e6)
		start = time.Now()
		g, e := local(ctx, o)
		if e != nil {
			return r, e
		}
		gt = append(gt, float64(time.Since(start))/1e6)
		row.Keyword = observe(q, k, paths)
		row.Guided = observe(q, g, paths)
		r.Keyword.record(row.Keyword, negative)
		r.Guided.record(row.Guided, negative)
		start = time.Now()
		brief, e := c.BuildContext(ctx, dk.ContextOptions{Smart: policy, Task: q.query, Limit: 5, Tokens: 400, Budget: 1500})
		if e != nil {
			return r, e
		}
		ct = append(ct, float64(time.Since(start))/1e6)
		row.Tokens, row.Truncated = brief.EstimatedTokens, brief.Truncated
		r.Context.MeanTokens += float64(row.Tokens)
		if row.Truncated {
			r.Context.Truncated++
		}
		parts := map[string]string{}
		rest, last := brief.Markdown, ""
		for _, ref := range brief.Sources {
			note, err := c.VerifyCitation(ctx, ref)
			if err != nil {
				return r, err
			}
			before, after, ok := strings.Cut(rest, "## "+note.Title+" ["+ref.ID+"]\n")
			if !ok || paths[ref.ID] == "" {
				return r, errors.New("unattributed citation")
			}
			if last != "" {
				parts[last] = before
			}
			last = paths[ref.ID]
			rest = after
			row.Cited = append(row.Cited, last)
			r.Context.Citations++
		}
		if last != "" {
			parts[last] = rest
		}
		if negative && len(row.Cited) > 0 {
			r.Context.FalsePositives++
		}
		row.Evidence = evidence(q, parts)
		r.Context.Coverage += row.Evidence
		r.Cases = append(r.Cases, row)
	}
	if r.Positive == 0 || r.Negative == 0 {
		return r, errors.New("empty score denominator")
	}
	r.Keyword.finish(r.Positive, r.Negative, kt)
	r.Guided.finish(r.Positive, r.Negative, gt)
	_, r.Context.P95ms, _ = percentiles(ct)
	r.Context.MeanTokens /= float64(len(qs))
	r.Context.Coverage /= float64(r.Positive)
	r.BlockedRequests = block.count.Load()
	r.grade(suite)
	return r, nil
}
