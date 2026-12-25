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
	if stats && len(c.spaces) == 1 && !c.def && !c.personal {
		r, e := s.EmbeddingProgress(ctx)
		if e != nil {
			return e
		}
		if c.json {
			return c.print(r)
		}
		fmt.Printf("空间 %q · 模型 %q · 服务启用 %t · 向量授权 %t · 重排授权 %t\n已发布 %d 篇 · 排除 %d 篇 · 待审后向量化 %d 篇\n向量就绪 %d/%d 块 · 待处理 %d 块\n", r.Name, r.Model, r.Enabled, r.Authorized, r.RerankAuthorized, r.Published, r.Excluded, r.Queued, r.Ready, r.Total, r.Pending)
		return nil
	}
	if !stats && len(c.spaces) > 0 {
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
		action := op
		switch op {
		case "archive":
			op = "rm"
		case "unarchive":
			op = "restore"
		case "rm", "restore":
			return fmt.Errorf("%w: use dk space archive or dk space unarchive", store.ErrInvalid)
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
			return c.print(object{"action": action, "space": name, "new_name": next})
		}
		fmt.Printf("%s %q %s\n", safe(action), name, safe(next))
		return nil
	}
	var rows []store.SpaceInfo
	var e error
	if stats || c.personal {
		rows, e = s.SelectedInventory(ctx)
	} else {
		rows, e = s.Inventory(ctx, c.archived, false)
		for i := range rows {
			if rows[i].Kind == "global" {
				rows[i].Name = "default"
				rows[i].Kind = "default"
			}
		}
	}
	if e != nil {
		return e
	}
	if stats {
		total := store.SpaceInfo{Name: "TOTAL", Kind: "total"}
		count := 0
		for _, i := range rows {
			if i.Kind == "space" || i.Kind == "git" {
				count++
			}
			total.Notes += i.Notes
			total.Drafts += i.Drafts
			total.ArchivedNotes += i.ArchivedNotes
			total.Vectors += i.Vectors
		}
		if c.json {
			return c.print(object{"spaces": count, "totals": total, "items": rows})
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
	fmt.Fprintln(w, "SPACE\tKIND\tNOTES\tDRAFTS\tARCHIVED\tVECTORS")
	for _, i := range rows {
		fmt.Fprintf(w, "%s\t%s\t%d\t%d\t%d\t%d\n", safe(i.Name), i.Kind, i.Notes, i.Drafts, i.ArchivedNotes, i.Vectors)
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

func approveImports(ctx context.Context, s *store.Store, notes []store.Note) error {
	if !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd())) {
		return store.ErrInvalid
	}
	var ready []store.Note
	for _, n := range notes {
		if !s.ReviewableImport(ctx, n) {
			continue
		}
		fmt.Printf("%s · %q · %q · %s\n", n.ID, n.Location(), n.Source, safe(n.Title))
		if s.WillEmbed(n) {
			fmt.Printf("发布后将向量化至 %q，模型 %q\n", s.Config.Remote.BaseURL, s.Config.Remote.Embedding)
		}
		ready = append(ready, n)
	}
	fmt.Printf("可发布 %d 篇，跳过 %d 篇。其余草稿请逐篇审核。\n", len(ready), len(notes)-len(ready))
	if len(ready) == 0 {
		return nil
	}
	fmt.Print("仅在信任以上全部来源时输入 publish 确认发布 > ")
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil {
		return err
	}
	if strings.TrimSpace(line) != "publish" {
		return fmt.Errorf("已取消")
	}
	for _, n := range ready {
		if err = s.Approve(ctx, n); err != nil {
			return fmt.Errorf("在 %s 停止，请检查已发布状态: %w", n.ID, err)
		}
		fmt.Println("已发布", n.ID)
	}
	return nil
}
