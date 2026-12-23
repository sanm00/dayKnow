package main

import (
	"context"
	"fmt"
	"github.com/sanm00/dayKnow/internal/store"
)

type syncError struct{ reports []store.SyncResult }

func (e *syncError) Error() string {
	return "部分来源同步失败，请检查文件和待审草稿"
}
func (c *cli) syncFiles(ctx context.Context) error {
	reports, e := store.SyncFiles(ctx, c.options(), c.dryRun)
	if e != nil {
		return e
	}
	failed := false
	for _, r := range reports {
		if r.Failed > 0 {
			failed = true
		}
		if !c.json {
			fmt.Printf("%s · 新增 %d · 修订 %d · 缺失 %d · 失败 %d · 预览 %t\n", safe(r.Location), r.Created, r.Revised, r.Missing, r.Failed, r.DryRun)
			for _, i := range r.Items {
				if i.Action != "unchanged" || i.ReviewInfo != nil && i.ReviewRequired {
					fmt.Printf("  %s %q %s %s\n", i.Action, i.Path, i.ID, c.importDetail(i))
				}
			}
		}
	}
	if failed {
		return &syncError{reports}
	}
	if c.json {
		return c.print(reports)
	}
	if len(reports) == 0 {
		fmt.Println("无同步计划，请先 dk import PATH --sync")
	}
	return nil
}
func (c *cli) duplicates(ctx context.Context, s *store.Store) error {
	groups, e := s.Duplicates(ctx)
	if e != nil {
		return e
	}
	if c.json {
		return c.print(groups)
	}
	fmt.Printf("重复正文 %d 组\n", len(groups))
	for i, g := range groups {
		for _, n := range g {
			fmt.Printf("%d  %s  %s  %s  %s\n", i+1, safe(n.Location), n.ID, safe(n.Title), safe(n.Source))
		}
	}
	return nil
}
