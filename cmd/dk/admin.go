package main

import (
	"context"
	"fmt"
	"maps"
	"path/filepath"
	"slices"

	"github.com/sanm00/dayKnow/internal/store"
)

func (c *cli) initialized(s *store.Store) error {
	if c.json {
		return c.print("知识库已初始化")
	}
	home := s.Home()
	fmt.Println("审核策略", s.Config.Review.Mode)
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
	r, e := s.Summary(ctx, false)
	if e != nil {
		return e
	}
	project, err := s.Project(ctx, ".")
	if err != nil {
		return err
	}
	cfg := s.Config.Remote
	if c.json {
		return c.print(object{"project": project, "home": s.Home(), "totals": r, "review_mode": s.Config.Review.Mode, "embedding_mode": s.Config.Index.Embedding.Mode, "remote_enabled": cfg.Enabled, "embedding": cfg.Embedding, "rerank": cfg.Rerank})
	}
	fmt.Printf("当前项目 %q · %s · 项目写入空间 %q · 通用空间 default\n", project.Name, project.Status, project.Space)
	if project.Candidate != "" {
		fmt.Printf("候选空间 %q，确认后可用 dk space bind NAME 绑定\n", project.Candidate)
	}
	fmt.Printf("范围  %s · 审核策略 %s · 向量化策略 %s\n", c.selection(), s.Config.Review.Mode, s.Config.Index.Embedding.Mode)
	fmt.Printf("DayKnow  %q\n空间 %d · 已发布 %d · 草稿 %d · 全文索引 %d\n授权分块 %d · 向量就绪 %d · 待处理 %d（其中失败 %d）\n远程启用 %t · Embedding %q · Rerank %q\n", s.Home(), r.Spaces, r.Notes, r.Drafts, r.Indexed, r.Chunks, r.Embedded, r.Pending, r.Failed, cfg.Enabled, cfg.Embedding, cfg.Rerank)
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
	auth := s.AuthStatus()
	if cfg.Enabled && auth.Source == "none" {
		return fmt.Errorf("API Key 不可用（auth.json: %s），请执行 dk auth login、设置环境变量 %s 或执行 dk config remote.enabled false", auth.File, cfg.KeyEnv)
	}
	if c.probe {
		return c.diagnose(ctx, s)
	}
	if !c.json {
		fmt.Println("DayKnow Doctor\n✓ 配置文件、SQLite、FTS5 和笔记一致性正常")
		state, key := "未启用", "未设置"
		if cfg.Enabled {
			state = "已启用"
		}
		if auth.Source != "none" {
			key = "已设置 · " + auth.Source
		}
		fmt.Printf("远程配置  %s\nAPI Key   %s\n服务连通性  未检测（dk doctor --remote 可能计费）\n", state, key)
		return nil
	}
	return c.print(s.Diagnostics(ctx))
}

func (c *cli) statistics(ctx context.Context, s *store.Store) error {
	if c.cacheStats {
		v, e := s.QueryStats(ctx)
		if e != nil {
			return e
		}
		if c.json {
			return c.print(v)
		}
		fmt.Printf("有效条目 %d · 命中 %d · 未命中 %d · 命中率 %.1f%%\n", v.Entries, v.Hits, v.Misses, v.HitRate*100)
		return nil
	}
	if c.usage {
		u, e := s.Usage(ctx)
		if e != nil {
			return e
		}
		type line struct {
			store.Usage
			Status string   `json:"token_status"`
			Mean   *float64 `json:"mean_request_ms"`
			Cost   *float64 `json:"estimated_reported_cost"`
		}
		out := map[string]line{}
		for _, path := range slices.Sorted(maps.Keys(u)) {
			v := u[path]
			mean, e := s.MeanRequestMS(ctx, path)
			if e != nil {
				return e
			}
			price := c.embedPrice
			if path == "/rerank" {
				price = c.rerankPrice
			}
			item := line{Usage: v, Mean: mean, Status: "reported"}
			switch {
			case v.Requests == 0:
				item.Status = "no_requests"
			case v.Reported == 0:
				item.Status = "unknown"
			case v.Tokens == 0:
				item.Status = "reported_zero"
			}
			if price > 0 && v.Tokens > 0 {
				cost := float64(v.Tokens) / 1e6 * price
				item.Cost = &cost
			}
			out[path] = item
			if !c.json {
				fmt.Printf("%-12s 请求 %d · 已报告 %d · 未知 %d · token ", safe(path), v.Requests, v.Reported, v.Requests-v.Reported)
				switch item.Status {
				case "no_requests":
					fmt.Print("—（暂无请求）")
				case "unknown":
					fmt.Print("未知（无有效用量字段）")
				case "reported_zero":
					fmt.Print("0（接口报零，实际用量请核对账单）")
				default:
					fmt.Print(v.Tokens)
				}
				if mean != nil {
					fmt.Printf(" · 平均 %.1f ms", *mean)
				}
				if item.Cost != nil {
					fmt.Printf(" · 已报告用量估价 %.6f", *item.Cost)
				} else if price > 0 {
					fmt.Print(" · 无正用量，费用未知")
				}
				fmt.Println()
			}
		}
		if c.json {
			return c.print(out)
		}
		return nil
	}
	if c.statsVectors {
		v, e := s.Summary(ctx, false)
		if e != nil {
			return e
		}
		if c.json {
			return c.print(v)
		}
		fmt.Printf("授权分块 %d · 向量就绪 %d · 待处理 %d（其中失败 %d）\n", v.Chunks, v.Embedded, v.Pending, v.Failed)
		return nil
	}
	notes, e := s.List(ctx, c.scope, false)
	if e != nil {
		return e
	}
	counts := map[string]int{}
	for _, n := range notes {
		if c.statsTypes {
			counts[n.Type]++
			continue
		}
		seen := map[string]bool{}
		for _, tag := range n.Tags {
			if !seen[tag] {
				counts[tag]++
				seen[tag] = true
			}
		}
	}
	if c.json {
		return c.print(counts)
	}
	for _, k := range slices.Sorted(maps.Keys(counts)) {
		fmt.Printf("%6d  %s\n", counts[k], safe(k))
	}
	return nil
}
