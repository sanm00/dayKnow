package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/sanm00/dayKnow/internal/store"
	"golang.org/x/term"
)

func (c *cli) spacesCommand(ctx context.Context, s *store.Store, args []string, stats bool) error {
	if stats && len(c.spaces) == 1 {
		r, e := s.EmbeddingProgress(ctx)
		if e != nil {
			return e
		}
		if c.json {
			return c.print(r)
		}
		fmt.Printf("空间 %q · 模型 %q · 服务启用 %t · 空间授权 %t\n已发布 %d 篇 · 排除 %d 篇 · 待审后向量化 %d 篇\n向量就绪 %d/%d 块 · 待处理 %d 块\n", r.Name, r.Model, r.Enabled, r.Authorized, r.Published, r.Excluded, r.Queued, r.Ready, r.Total, r.Pending)
		return nil
	}
	if len(c.spaces) > 0 || c.global || c.personal {
		return store.ErrInvalid
	}
	if len(args) == 1 {
		if c.archived {
			return store.ErrInvalid
		}
		db, e := store.Open(ctx, store.Options{Home: c.home, Spaces: args}, false)
		if e != nil {
			return e
		}
		defer db.Close()
		i, e := db.Details(ctx)
		if e != nil {
			return e
		}
		if c.json {
			return c.print(i)
		}
		return table([]store.SpaceInfo{i})
	}
	if len(args) > 1 {
		op, name := args[0], args[1]
		if c.archived || (op == "rename") != (len(args) == 3) {
			return store.ErrInvalid
		}
		next := ""
		if op == "rename" {
			next = args[2]
		}
		if op == "rm" {
			if c.json || !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd())) {
				return fmt.Errorf("%w: 请在交互终端确认归档", store.ErrInvalid)
			}
			fmt.Printf("归档命名空间 %q（可恢复），输入完整名称确认 > ", name)
			line, e := bufio.NewReader(os.Stdin).ReadString('\n')
			if e != nil {
				return e
			}
			if strings.TrimSpace(line) != name {
				return fmt.Errorf("已取消")
			}
		}
		if e := s.ChangeSpace(ctx, op, name, next); e != nil {
			return e
		}
		if c.json {
			return c.print(object{"action": op, "space": name, "new_name": next})
		}
		fmt.Printf("%s %q %s\n", safe(op), name, safe(next))
		return nil
	}
	rows, e := s.Inventory(ctx, c.archived, false)
	if e != nil {
		return e
	}
	if stats {
		total := store.SpaceInfo{Name: "TOTAL", Kind: "total"}
		for _, i := range rows {
			total.Notes += i.Notes
			total.Drafts += i.Drafts
			total.Trash += i.Trash
			total.Vectors += i.Vectors
		}
		if c.json {
			return c.print(object{"spaces": len(rows) - 1, "totals": total, "items": rows})
		}
		rows = append(rows, total)
	}
	if c.json {
		return c.print(rows)
	}
	return table(rows)
}
func table(rows []store.SpaceInfo) error {
	w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "SPACE\tKIND\tNOTES\tDRAFTS\tTRASH\tVECTORS")
	for _, i := range rows {
		fmt.Fprintf(w, "%s\t%s\t%d\t%d\t%d\t%d\n", safe(i.Name), i.Kind, i.Notes, i.Drafts, i.Trash, i.Vectors)
	}
	return w.Flush()
}

func reviewBatch(ctx context.Context, s *store.Store, notes []store.Note) error {
	if !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd())) {
		return store.ErrInvalid
	}
	failed := 0
	in := bufio.NewReader(os.Stdin)
	for i, n := range notes {
		if n.Reason != "" {
			continue
		}
		fmt.Printf("\n[%d/%d] %s %s\n", i+1, len(notes), safe(n.Location()), n.ID)
		if e := review(ctx, s, n, in); e != nil {
			if errors.Is(e, store.ErrPublishedEmbedding) {
				fmt.Fprintln(os.Stderr, e)
				failed++
				continue
			}
			if errors.Is(e, errStopReview) {
				break
			}
			return e
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d 篇笔记发布成功但向量化失败，请在同一空间重试 dk index --embed", failed)
	}
	return nil
}
