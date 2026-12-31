package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/sanm00/dayKnow/internal/store"
	"golang.org/x/term"
)

func printIssues(n store.Note) {
	if n.Applicability != "" && n.Applicability != "general" {
		commit := n.Commit
		if n.MatchedCommit != "" {
			commit = n.MatchedCommit
		}
		fmt.Printf("  知识状态 %s · 版本适用性 %s · Git %.12s\n", safe(n.Validity), safe(n.Applicability), safe(commit))
	}
	if len(n.Issues) > 0 {
		fmt.Print("  ⚠ ", strings.Join(n.Issues, ", "))
		if n.EvidenceReason != "" {
			fmt.Print(" · ", safe(n.EvidenceReason))
		}
		if len(n.Conflicts) > 0 {
			fmt.Print(" · ", strings.Join(n.Conflicts, ", "))
		}
		if n.SupersededBy != "" {
			fmt.Print(" → ", n.SupersededBy)
		}
		fmt.Println()
	}
}

func (c *cli) issues(ctx context.Context, s *store.Store) error {
	if !slices.Contains([]string{"", "due", "unknown", "changed", "missing", "source_changed", "superseded", "conflict"}, c.issueKind) {
		return store.ErrInvalid
	}
	notes, err := s.List(ctx, "", false)
	if err != nil {
		return err
	}
	out := []store.Note{}
	for _, n := range notes {
		if len(n.Issues) == 0 || c.issueKind != "" && !slices.Contains(n.Issues, c.issueKind) {
			continue
		}
		n.Content = ""
		out = append(out, n)
	}
	if len(out) == 0 && !c.json {
		fmt.Println("当前范围没有匹配的待复核项")
		return nil
	}
	return c.print(out)
}

func (c *cli) maintain(ctx context.Context, s *store.Store, action, id string, args []string) error {
	n, err := s.Get(ctx, id, c.scope)
	if err != nil {
		return err
	}
	if c.rev != "" && c.rev != n.Revision {
		return store.ErrConflict
	}
	if action == "verify" {
		err = s.Verify(ctx, n, c.date, c.reason)
	} else {
		if c.undo != (len(args) == 1) || c.undo && c.nextRevision != "" {
			return store.ErrInvalid
		}
		var next store.Note
		if !c.undo {
			next, err = s.ResolveID(ctx, args[1], false, false)
			if err != nil {
				return err
			}
			if c.nextRevision != "" && c.nextRevision != next.Revision {
				return store.ErrConflict
			}
		}
		err = s.Replace(ctx, n, next, c.undo)
		if c.undo {
			action = "unsupersede"
		}
	}
	if err != nil {
		return err
	}
	n, err = s.Get(ctx, id, c.scope)
	if err != nil {
		return err
	}
	n.Action = action
	n.Content = ""
	if !c.json {
		fmt.Printf("%s %s %s\n", action, id, safe(n.NextReview))
	}
	return c.print(n)
}

func (c *cli) deleteDocument(ctx context.Context, s *store.Store, id string) error {
	p, err := s.PreviewDelete(ctx, id)
	if err != nil {
		return err
	}
	if c.rev != "" && c.rev != p.Revision {
		return store.ErrConflict
	}
	if c.dryRun && c.json {
		return c.print(p)
	}
	if !c.dryRun && (c.json || !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd()))) {
		return fmt.Errorf("%w: permanent deletion requires an interactive terminal", store.ErrInvalid)
	}
	fmt.Printf("永久删除 %q [%s] · %q\n版本 %s · 历史 %d · 同空间引用 %d\n", p.Title, id, p.Space, p.Revision, p.History, p.References)
	fmt.Println("不可撤销。其他文档中的引用和外部备份保留。源文件仍在时同步可能重新导入。")
	if c.dryRun {
		return nil
	}
	fmt.Print("输入完整文档 ID 确认永久删除 > ")
	answer, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil || strings.TrimSpace(answer) != id {
		return fmt.Errorf("已取消")
	}
	if err = s.DeleteArchived(ctx, p); err != nil {
		return err
	}
	fmt.Println("已永久删除", id)
	return nil
}
