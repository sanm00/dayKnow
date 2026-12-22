package main

import (
	"context"
	"fmt"
	"os"

	"github.com/sanm00/dayKnow/internal/remote"
	"github.com/sanm00/dayKnow/internal/store"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

func (c *cli) diagnose(ctx context.Context, s *store.Store) error {
	cfg := s.Config.Remote
	dimension, e := (remote.Client{Config: cfg}).Probe(ctx)
	if e != nil {
		return e
	}
	if c.json {
		return c.print(object{"local": s.Diagnostics(ctx), "embedding": cfg.Embedding, "dimensions": dimension, "rerank": cfg.Rerank})
	}
	fmt.Printf("%s\nEmbedding %q (%d) OK · Rerank %q OK\n", s.Diagnostics(ctx), cfg.Embedding, dimension, cfg.Rerank)
	return nil
}

func (c *cli) index(cmd *cobra.Command, s *store.Store) error {
	ctx := cmd.Context()
	if c.embedding.FailedOnly && (!c.embed || c.dryRun || c.rebuild) {
		return fmt.Errorf("%w: --failed requires --embed without --dry-run or --rebuild", store.ErrInvalid)
	}
	if !c.embed {
		for _, name := range []string{"workers", "batch-size", "rate", "retry"} {
			if cmd.Flags().Changed(name) {
				return fmt.Errorf("%w: --%s requires --embed", store.ErrInvalid, name)
			}
		}
	} else {
		if err := c.embedding.Validate(); err != nil {
			return err
		}
		if !c.dryRun && !s.Config.Remote.Enabled {
			return fmt.Errorf("%w: remote.enabled is false", store.ErrInvalid)
		}
	}
	if c.dryRun {
		summary, e := s.Summary(ctx, false)
		if e != nil {
			return e
		}
		if c.json {
			return c.print(summary)
		}
		fmt.Printf("预览 %s · 已发布 %d · 已索引 %d · 待向量化 %d 块\n", c.selection(), summary.Notes, summary.Indexed, summary.Pending)
		return nil
	}
	sources, e := s.Sources()
	if e != nil {
		return e
	}
	for _, one := range sources {
		if e = one.Index(ctx, "", c.rebuild); e != nil {
			return e
		}
	}
	if !c.embed {
		return c.print("索引已更新")
	}
	if !c.quiet && !c.json && term.IsTerminal(int(os.Stderr.Fd())) {
		c.embedding.Progress = func(r store.EmbedReport) {
			fmt.Fprintf(os.Stderr, "\r向量就绪 %d/%d · 缓存 %d · 请求 %d · 重试 %d", r.Ready, r.Total, r.Cached, r.Requests, r.Retries)
		}

	}
	var r store.EmbedReport
	for _, one := range sources {
		var part store.EmbedReport
		part, e = one.EmbedWithOptions(ctx, "", c.embedding)
		r.Total += part.Total
		r.Cached += part.Cached
		r.Ready += part.Ready
		r.Failed += part.Failed
		r.Requests += part.Requests
		r.Retries += part.Retries
		r.Tokens += part.Tokens
		if e != nil {
			break
		}
	}
	if c.embedding.Progress != nil {
		fmt.Fprintln(os.Stderr)
	}
	if e != nil {
		c.partial = &r
		return fmt.Errorf("%w (ready %d/%d, rerun to resume)", e, r.Ready, r.Total)
	}
	if c.json {
		return c.print(r)
	}
	fmt.Printf("向量就绪 %d/%d · 缓存 %d · 请求 %d · 重试 %d · 服务报告 token %d\n", r.Ready, r.Total, r.Cached, r.Requests, r.Retries, r.Tokens)
	return nil
}
