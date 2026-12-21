package store

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sanm00/dayKnow/internal/remote"
	"github.com/sanm00/dayKnow/internal/search"
)

// This fixed dictionary models protocol and ranking behavior, not a learned
// model. Neither the scorer nor the HTTP mock consumes relevance labels.
var dictionary = []string{
	"sqlite database 数据库", "锁 lock deadlock", "backup 备份 snapshot 快照",
	"restore recover 恢复", "token 令牌", "api", "oauth", "login 登录",
	"git", "branch 分支", "worktree 工作树", "http 请求", "429 限流 rate 速率",
	"timeout 超时", "cache 缓存", "index 索引", "search 检索", "文件 file",
	"secret 密钥 key", "向量 vector", "credential 凭证", "commit 提交", "rebase", "全文 fts5",
}

func features(text string) []float64 {
	text = strings.ToLower(text)
	v := []float64{0.01}
	for _, group := range dictionary {
		x := 0.
		for _, word := range strings.Fields(group) {
			if strings.Contains(text, word) {
				x = 1
				break
			}
		}
		v = append(v, x)
	}
	return v
}

func qualityTransport(req *http.Request) (*http.Response, error) {
	var in struct {
		Input, Query string
		Documents    []string
	}
	if e := json.NewDecoder(req.Body).Decode(&in); e != nil {
		return nil, e
	}
	var body any
	switch req.URL.Path {
	case "/v1/embeddings":
		body = map[string]any{"data": []any{map[string]any{"embedding": features(in.Input)}}}
	case "/v1/rerank":
		var rows []map[string]any
		for i, d := range in.Documents {
			score, _ := remote.Cosine(features(in.Query), features(d))
			for _, token := range strings.Fields(strings.ToLower(search.Terms(in.Query, false))) {
				if strings.Contains(strings.ToLower(d), token) {
					score += 0.25
				}
			}
			rows = append(rows, map[string]any{"index": i, "relevance_score": score})
		}
		body = map[string]any{"results": rows}
	default:
		return nil, fmt.Errorf("unexpected request")
	}
	raw, e := json.Marshal(body)
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(raw)))}, e
}

func TestRetrievalQuality(t *testing.T) {
	if os.Getenv("DK_QUALITY") != "1" {
		t.Skip("set DK_QUALITY=1 for the synthetic evaluation")
	}
	ctx := t.Context()
	s := library(t, t.TempDir(), "quality")
	fakeEmbedding(t, s, func() int { return 200 })
	http.DefaultTransport = transport(qualityTransport)
	file, e := os.Open("testdata/retrieval.tsv")
	must(t, e)
	defer file.Close()
	reader := csv.NewReader(file)
	reader.Comma = '\t'
	rows, e := reader.ReadAll()
	must(t, e)
	rows = rows[1:]
	must(t, s.AuthorizeSpace(ctx, false))
	for _, row := range rows {
		// Stable IDs make tied scores deterministic between runs.
		n, e := s.saveDraft(s.keys[0], Note{ID: strings.Repeat("0", 30) + row[0], Proposal: Proposal{Title: row[1], Content: row[1], Scope: "project"}}, false)
		must(t, e)
		must(t, s.Approve(ctx, n))
		must(t, s.Authorize(ctx, n, "rerank", false))
	}
	count, e := s.Embed(ctx, "")
	must(t, e)
	if count != len(rows) {
		t.Fatal(count)
	}
	for _, mode := range []string{"keyword", "vector", "hybrid", "reranked"} {
		var elapsed []time.Duration
		var rr float64
		found := 0
		for range 3 {
			for _, row := range rows {
				o := SearchOptions{Query: row[2], Limit: 10}
				var hits []Hit
				start := time.Now()
				switch mode {
				case "keyword":
					hits, e = s.Search(ctx, o)
					must(t, e)
				case "vector":
					notes, e := s.List(ctx, "", false)
					must(t, e)
					for _, v := range ranked(s.vectorCandidates(ctx, notes, o.Query)) {
						hits = append(hits, v.hit)
					}
				default:
					r, e := s.Hybrid(ctx, o, mode == "reranked")
					must(t, e)
					if r.Mode != mode {
						t.Fatal(r.Mode, r.Warnings)
					}
					hits = r.Items
				}
				elapsed = append(elapsed, time.Since(start))
				for i, h := range hits[:min(10, len(hits))] {
					if h.ID == strings.Repeat("0", 30)+row[0] {
						found++
						rr += 1 / float64(i+1)
						break
					}
				}
			}
		}
		slices.Sort(elapsed)
		n := len(elapsed)
		t.Logf("%s Recall@10=%.4f MRR@10=%.4f P95=%v n=%d", mode, float64(found)/float64(n), rr/float64(n), elapsed[(95*n+99)/100-1], n)
		minRecall, minMRR := .95, .80
		switch mode {
		case "keyword":
			minRecall, minMRR = .60, .60
		case "hybrid":
			minMRR = .90
		}
		if float64(found)/float64(n) < minRecall || rr/float64(n) < minMRR {
			t.Errorf("%s below fixture thresholds (Recall@10 %.2f, MRR@10 %.2f)", mode, minRecall, minMRR)
		}
	}
}
