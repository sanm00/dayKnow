package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/sanm00/dayKnow/internal/store"
)

func manualCases(ctx context.Context, s *store.Store) ([]question, error) {
	paths, e := filepath.Glob("docs/*.md")
	if e != nil {
		return nil, e
	}
	ids := map[string]string{}
	for _, path := range append(paths, "README.md", "README.en.md") {
		info, e := os.Lstat(path)
		if e != nil || !info.Mode().IsRegular() {
			return nil, fmt.Errorf("invalid manual %q", path)
		}
		raw, e := os.ReadFile(path)
		if e != nil {
			return nil, e
		}
		body := string(raw)
		title, _, _ := strings.Cut(body, "\n")
		id := fmt.Sprintf("%.16x", sha256.Sum256([]byte(path)))
		n, e := s.EvaluationDocument(id, strings.TrimSpace(strings.TrimLeft(title, "#")), body)
		if e != nil {
			return nil, e
		}
		if e = s.Approve(ctx, n); e != nil {
			return nil, e
		}
		ids[filepath.Base(path)] = id
	}
	var qs []question
	for _, pair := range [][2]string{
		{"如何使用daykown", "README.md"}, {"DayKnow 怎么安装", "README.md"}, {"怎么把已有文档导入知识库", "README.md"}, {"如何配置远程模型", "README.md"},
		{"怎样给空间授权自动向量化", "remote.md"}, {"如何配置 Agent 检索偏好", "agents.md"}, {"怎么用 Homebrew 安装", "distribution.md"}, {"如何跨平台打包", "distribution.md"},
		{"如何给 DevFlow 任务授权", "api.md"}, {"查询缓存与用量诊断", "benchmark.md"}, {"Go SDK 批量向量化", "api.md"}, {"如何查看 dk doctor 命令", "cli.md"},
	} {
		qs = append(qs, question{pair[0], []string{ids[pair[1]]}})
	}
	return qs, nil
}
