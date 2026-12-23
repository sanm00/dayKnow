// Package fixture provides an in-process model for offline tests and benchmarks.
package fixture

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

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

type Model struct{}

func (Model) RoundTrip(req *http.Request) (*http.Response, error) {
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
