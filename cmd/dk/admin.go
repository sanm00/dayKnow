package main

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/sanm00/dayKnow/internal/store"
)

func (c *cli) initialized(s *store.Store) error {
	if c.json {
		return c.print("知识库已初始化")
	}
	home := s.Home()
	fmt.Printf("知识库已初始化\n目录  %q\n配置  %q\n索引  %q\nFTS5 已启用 · 远程配置启用 %t\n", home, filepath.Join(home, "config.yaml"), filepath.Join(home, "index.sqlite"), s.Config.Remote.Enabled)
	fmt.Println("下一步  dk doctor · dk status · dk import ./docs -space web --dry-run")
	return nil
}

func (c *cli) settings(ctx context.Context, s *store.Store, args []string) error {
	if len(args) == 2 {
		if e := s.UpdateConfig(ctx, args[0], args[1]); e != nil {
			return e
		}
	}
	if e := s.Config.Validate(); e != nil {
		return fmt.Errorf("%w: %v", store.ErrInvalid, e)
	}
	values := s.Config.Values()
	if len(args) > 0 {
		v, ok := values[args[0]]
		if !ok {
			return store.ErrInvalid
		}
		return c.print(v)
	}
	if c.json {
		return c.print(values)
	}
	for _, k := range slices.Sorted(maps.Keys(values)) {
		fmt.Printf("%-25s %v\n", k, values[k])
	}
	return nil
}

func (c *cli) status(ctx context.Context, s *store.Store) error {
	r, e := s.Summary(ctx, len(c.spaces) == 0 && !c.global)
	if e != nil {
		return e
	}
	cfg := s.Config.Remote
	if c.json {
		return c.print(object{"home": s.Home(), "totals": r, "remote_enabled": cfg.Enabled, "embedding": cfg.Embedding, "rerank": cfg.Rerank})
	}
	fmt.Printf("DayKnow  %q\n空间 %d · 已发布 %d · 草稿 %d · 全文索引 %d\n授权分块 %d · 向量就绪 %d · 待处理 %d\n远程启用 %t · Embedding %q · Rerank %q\n", s.Home(), r.Spaces, r.Notes, r.Drafts, r.Indexed, r.Chunks, r.Embedded, r.Pending, cfg.Enabled, cfg.Embedding, cfg.Rerank)
	return nil
}

func (c *cli) doctor(ctx context.Context, s *store.Store) error {
	if e := s.Config.Validate(); e != nil {
		return fmt.Errorf("%w: 检查 config.yaml: %v", store.ErrInvalid, e)
	}
	if e := s.CheckIndex(ctx); e != nil {
		return e
	}
	cfg := s.Config.Remote
	if cfg.Enabled && os.Getenv(cfg.KeyEnv) == "" {
		return fmt.Errorf("请设置环境变量 %s 或执行 dk config remote.enabled false", cfg.KeyEnv)
	}
	if c.probe {
		return c.diagnose(ctx, s)
	}
	if !c.json {
		fmt.Println("配置、SQLite 完整性、FTS5 和笔记一致性检查通过。未连接远程服务。")
	}
	return c.print(s.Diagnostics(ctx))
}
