package store

import (
	"os"
	"path/filepath"
	"testing"
)

// Use the repository's actual bilingual manuals, never the user's library.
func TestManualRetrieval(t *testing.T) {
	ctx := t.Context()
	s := library(t, t.TempDir(), "manuals")
	paths, err := filepath.Glob("../../docs/*.md")
	must(t, err)
	sources := map[string]string{}
	for _, path := range append(paths, "../../README.md", "../../README.en.md") {
		b, e := os.ReadFile(path)
		must(t, e)
		n := publish(t, s, Proposal{Content: string(b)})
		sources[n.ID] = filepath.Base(path)
	}
	cases := [][2]string{
		{"如何使用daykown", "DayKnow"},
		{"DayKnow 怎么安装", "DayKnow"},
		{"怎么把已有文档导入知识库", "DayKnow"},
		{"如何配置远程模型", "DayKnow"},
		{"怎样给空间授权自动向量化", "远程检索与隐私"},
		{"如何配置 Agent 检索偏好", "Agent 接入指南"},
		{"怎么用 Homebrew 安装", "安装与发布"},
		{"如何跨平台打包", "安装与发布"},
		{"如何给 DevFlow 任务授权", "DayKnow 集成契约"},
		{"查询缓存与用量诊断", "多服务商基线与真实库评测"},
		{"Go SDK 批量向量化", "DayKnow 集成契约"},
		{"如何查看 dk doctor 命令", "DayKnow CLI 命令手册 · 新版规范"},
	}
	for _, guided := range []bool{false, true} {
		var mrr float64
		found := 0
		for _, c := range cases {
			o := SearchOptions{Query: c[0], Limit: 5}
			var hits []Hit
			if guided {
				hits, _, _, err = s.Guided(ctx, o, true)
			} else {
				hits, err = s.Search(ctx, o)
			}
			must(t, err)
			rank := 0
			for i, h := range hits {
				if h.Title == c[1] && (c[1] != "DayKnow" || sources[h.ID] == "README.md") {
					rank = i + 1
					found++
					mrr += 1 / float64(rank)
					break
				}
			}
			if guided && rank != 1 {
				first := ""
				if len(hits) > 0 {
					first = hits[0].Title
				}
				t.Log(c[0], rank, first)
			}
		}
		if guided && (found != len(cases) || mrr/float64(len(cases)) < 0.9) {
			t.Error("manual retrieval regression")
		}
		t.Logf("guided=%t hits@5=%d/%d MRR@5=%.3f", guided, found, len(cases), mrr/float64(len(cases)))
	}
}

func TestGuidedCopies(t *testing.T) {
	h := t.TempDir()
	for _, space := range []string{"one", "two"} {
		publish(t, library(t, h, space), Proposal{Content: "# Example\n安装步骤"})
	}
	s := library(t, h, "one", "two")
	hits, _, _, e := s.Guided(t.Context(), SearchOptions{Query: "怎么装上 Example"}, true)
	must(t, e)
	if len(hits) != 1 {
		t.Fatal(hits)
	}
	hits, e = s.Strict(t.Context(), SearchOptions{Query: "Example"})
	must(t, e)
	if len(hits) != 2 {
		t.Fatal(hits)
	}
}

func TestTroubleshooting(t *testing.T) {
	s := library(t, t.TempDir(), "api")
	publish(t, s, Proposal{Content: "# 搜索\n## 故障排查\n检查索引"})
	hits, _, query, e := s.Guided(t.Context(), SearchOptions{Query: "查不到"}, true)
	must(t, e)
	if query != "搜索" || len(hits) != 1 || hits[0].Snippet != "## 故障排查" {
		t.Fatal(hits, query)
	}
}
