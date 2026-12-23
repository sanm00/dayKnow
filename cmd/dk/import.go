package main

import (
	"fmt"

	"github.com/sanm00/dayKnow/internal/store"
	"github.com/spf13/cobra"
)

type importFailure struct{ report store.ImportReport }

func (e *importFailure) Error() string {
	if r := e.report.Embedding; r != nil && r.Failed > 0 {
		return fmt.Sprintf("%d 个文件导入失败，%d 篇向量化失败，请在同一空间重试 dk index --embed", e.report.Failed, r.Failed)
	}
	return fmt.Sprintf("%d 个文件导入失败", e.report.Failed)
}

func (c *cli) importCommand() *cobra.Command {
	var opt store.ImportOptions
	var recursive, dedup bool
	cmd := &cobra.Command{
		Use:     "import [PATH...]",
		Short:   "按审核策略批量导入 Markdown 文件或目录",
		Example: "  dk import ./docs --default --dry-run\n  dk import ./docs -space dayknow --tags guide --json",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) == 0 && !opt.Sync {
				return fmt.Errorf("%w: missing import path", store.ErrInvalid)
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				for _, f := range []string{"type", "tags", "dedup", "recursive", "include", "exclude"} {
					if cmd.Flags().Changed(f) {
						return fmt.Errorf("%w: 更换同步选项时请提供路径", store.ErrInvalid)
					}
				}
			}
			opt.Scope = c.scope
			opt.Shallow = !recursive
			opt.AllowDuplicates = !dedup
			r, e := store.ImportFiles(cmd.Context(), c.options(), args, opt)
			if e != nil {
				return e
			}
			if !c.json {
				if r.DryRun {
					fmt.Println("预览（不写入）")
				}
				pending := false
				for _, item := range r.Items {
					if item.Status == "draft" {
						pending = true
					}
					fmt.Printf("%-10s %q %s %s\n", item.Action, item.Path, item.ID, c.importDetail(item))
				}
				fmt.Printf("范围 %s · 新增 %d · 修订 %d · 跳过 %d · 失败 %d\n", c.selection(), r.Created, r.Revised, r.Skipped, r.Failed)
				if pending {
					fmt.Println("仍有待审草稿。请在同一空间运行 dk review --batch 逐篇处理。")
				}
			}
			if v := r.Embedding; !c.json && v != nil {
				fmt.Printf("待发布后向量化 %d 篇 · 已就绪 %d 块 · 排除 %d 篇 · 失败 %d 篇\n", v.Queued, v.Ready, v.Excluded, v.Failed)
			}
			if r.Failed > 0 || r.Embedding != nil && r.Embedding.Failed > 0 {
				return &importFailure{r}
			}
			if c.json {
				return c.print(r)
			}
			return nil
		},
	}
	f := cmd.Flags()

	f.StringVar(&opt.Include, "include", "", "仅导入匹配的文件名")
	f.StringVar(&opt.Exclude, "exclude", "", "跳过匹配的文件名")
	f.StringVar(&opt.Type, "type", "", "覆盖知识类型")
	f.StringSliceVar(&opt.Tags, "tags", nil, "合并标签，逗号分隔")
	f.BoolVar(&opt.Embed, "embed", false, "处理已授权空间的向量，草稿等待审核发布")
	f.BoolVar(&opt.Sync, "sync", false, "保存本次来源和选项，省略路径时增量同步上次来源")
	f.BoolVar(&opt.DryRun, "dry-run", false, "预览导入，不写入")
	f.BoolVar(&recursive, "recursive", true, "递归扫描子目录")
	f.BoolVar(&dedup, "dedup", true, "在目标范围内按完整文件内容去重")
	return cmd
}

func (c *cli) importDetail(item store.ImportItem) string {
	if item.Error != "" {
		return safe(item.Error)
	}
	return c.receiptLabel(item.Status, item.ReviewInfo)
}
