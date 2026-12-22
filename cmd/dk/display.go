package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/sanm00/dayKnow/internal/search"
	"os"
	"slices"
	"strings"

	"github.com/charmbracelet/glamour"
	"github.com/sanm00/dayKnow/internal/store"
	"golang.org/x/term"
)

func (c *cli) label(zh, en string) string {
	if c.english {
		return en
	}
	return zh
}
func location(n store.Note) string {
	if n.Space != "" {
		return n.Space
	}
	if n.Scope == "global" {
		return "default"
	}
	return n.Scope
}
func (c *cli) noteID(n store.Note) string {
	if c.fullID || len(n.ID) < 8 {
		return n.ID
	}
	return n.ID[:8]
}
func (c *cli) showNote(n store.Note) error {
	if c.meta {
		n.Content = ""
	}
	if c.json {
		return c.print(n)
	}
	if c.raw {
		if term.IsTerminal(int(os.Stdout.Fd())) {
			fmt.Print(safe(n.Content))
		} else {
			_, err := fmt.Print(n.Content)
			return err
		}
		return nil
	}
	fmt.Printf("%s · %s · %s\n%s\n", safe(location(n)), safe(n.Source), n.ID, safe(n.Title))
	if c.meta {
		fmt.Printf("版本 %s · %s · %s · %s\n", n.Revision, safe(n.Type), safe(n.Freshness), safe(strings.Join(n.Tags, ", ")))
		return nil
	}
	body := safe(n.Content)
	if !c.noColor && !c.plain {
		if rendered, e := glamour.Render(body, "dark"); e == nil {
			body = rendered
		}
	}
	fmt.Print(body)
	if !strings.HasSuffix(body, "\n") {
		fmt.Println()
	}
	return nil
}

type resultRow struct {
	store.Hit
	Section string   `json:"section,omitempty"`
	Rank    int      `json:"rank"`
	Matches []string `json:"matches,omitempty"`
}

func excerpt(body, snippet string, limit int) (string, string) {
	path := [6]string{}
	needle := strings.Trim(snippet, "… \n")
	idx := strings.Index(body, needle)
	if idx >= 0 && needle != "" {
		lineEnd, _, _ := strings.Cut(body[idx:], "\n")
		lines := body[:idx+len(lineEnd)]
		fenced := false
		for line := range strings.SplitSeq(lines, "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~") {
				fenced = !fenced
				continue
			}
			if fenced {
				continue
			}
			rest := strings.TrimLeft(line, "#")
			level := len(line) - len(rest)
			if level > 0 && level <= 6 && strings.HasPrefix(rest, " ") {
				clear(path[level-1:])
				path[level-1] = strings.TrimSpace(rest)
			}
		}
		if strings.HasPrefix(needle, "#") && !fenced {
			var paragraph []string
			size := 0
			for line := range strings.SplitSeq(body[len(lines):], "\n") {
				line = strings.TrimSpace(line)
				if strings.HasPrefix(line, "#") || line == "" && len(paragraph) > 0 {
					break
				}
				if line == "" || search.Navigation(line) {
					continue
				}
				if strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~") {
					if len(paragraph) > 0 {
						break
					}
					continue
				}
				paragraph = append(paragraph, line)
				size += len([]rune(line)) + 1
				if size >= limit {
					break
				}
			}
			if len(paragraph) > 0 {
				snippet = strings.Join(paragraph, " ")
			}
		}
	}
	var names []string
	for _, s := range path {
		if s != "" {
			names = append(names, s)
		}
	}
	out := []rune(strings.Join(strings.Fields(snippet), " "))
	if len(out) > limit {
		out = append(out[:limit-1], '…')
	}
	return strings.Join(names, " › "), string(out)
}
func (c *cli) searchNotes(ctx context.Context, s *store.Store, q string) error {
	if c.cache {
		if !c.vector && !c.hybrid && !c.auto {
			return fmt.Errorf("%w: --cache 需指定远程检索模式", store.ErrInvalid)
		}
		ctx = store.WithQueryCache(ctx)
	}
	o := store.SearchOptions{Filter: c.filter, RerankCandidates: c.candidates, Query: q, Limit: c.limit, Scope: c.scope}
	if o.Limit == 0 {
		o.Limit = s.Config.Limit
	}
	if c.offset > 10000-o.Limit {
		return store.ErrInvalid
	}
	o.Limit += c.offset
	r := store.Results{Mode: "keyword", Warnings: []string{}}
	var err error
	suggestion, effective := "", q
	requested := "keyword"
	switch {
	case c.exact:
		if c.hybrid || c.vector {
			return store.ErrInvalid
		}
		r.Items, err = s.Strict(ctx, o)
	case c.auto:
		requested = "auto"
		r, err = s.Auto(ctx, o)
		if err == nil && r.Mode == "keyword" {
			r.Items, suggestion, effective, err = s.Guided(ctx, o, !c.noTypo)
		}
	case c.vector:
		requested = "vector"
		r, err = s.VectorSearch(ctx, o)
		if err == nil && len(r.Warnings) > 0 {
			r.Mode = "keyword"
			r.Items, err = s.Search(ctx, o)
		}
	case c.hybrid:
		requested = "hybrid"
		if c.rerank {
			requested = "reranked"
		}
		r, err = s.Hybrid(ctx, o, c.rerank)
	default:
		r.Items, suggestion, effective, err = s.Guided(ctx, o, !c.noTypo)
	}
	if err != nil {
		return err
	}
	degraded := requested != r.Mode
	if c.auto {
		degraded = len(r.Warnings) > 0
	}
	r.Items = r.Items[min(len(r.Items), c.offset):]
	if r.Items == nil {
		r.Items = []store.Hit{}
	}
	if r.Warnings == nil {
		r.Warnings = []string{}
	}

	rows := make([]resultRow, 0, len(r.Items))
	for i, h := range r.Items {
		one, e := s.Owner(h.Note)
		if e != nil {
			return e
		}
		n, e := one.Get(ctx, h.ID, h.Scope)
		if e != nil || n.Revision != h.Revision {
			continue
		}
		section, snippet := excerpt(n.Content, h.Snippet, c.snippet)
		h.Snippet = snippet
		h.Content = ""
		row := resultRow{Hit: h, Section: section, Rank: c.offset + i + 1}
		if c.explain {
			row.Matches = evidence(n, section, effective)
		}
		rows = append(rows, row)
	}
	if c.json {
		return json.NewEncoder(os.Stdout).Encode(object{"ok": true, "schema_version": 2, "data": rows, "mode": r.Mode, "warnings": r.Warnings, "meta": object{"query": q, "requested_mode": requested, "degraded": degraded, "returned": len(rows), "suggestion": suggestion, "effective_query": effective}})
	}
	if effective != q && !c.quiet {
		if c.english {
			fmt.Printf("Local search · %s\n", safe(effective))
		} else {
			fmt.Printf("本地检索词 · %s（--exact 使用原查询）\n", safe(effective))
		}
	}
	for _, w := range r.Warnings {
		message := map[string]string{"vector_unavailable": "向量不可用，已回退到关键词。请检查索引、授权或网络。", "insufficient_rerank_grants": "获授权的重排候选不足，保留混合排名。", "rerank_unavailable": "重排服务不可用，保留混合排名。"}[w]
		if message == "" || c.english {
			message = w
		}
		fmt.Fprintln(os.Stderr, safe(message))
	}
	modes := map[string]string{"keyword": "关键词", "vector": "向量", "hybrid": "混合", "reranked": "混合 + 重排"}
	if !c.quiet {
		if c.english {
			fmt.Printf("Scope %s · %s · %d results\n", c.selection(), r.Mode, len(rows))
			if len(rows) == 0 {
				fmt.Println("Check scope and filters with dk ls, drafts with dk review and indexes with dk doctor.")
			}
		} else {
			fmt.Printf("范围  %s · %s检索 · 返回 %d 篇\n", c.selection(), modes[r.Mode], len(rows))
			if len(rows) == 0 {
				fmt.Println("无匹配结果。用 dk ls 检查范围和筛选条件，dk review 查看未发布草稿，dk doctor 检查索引。")
			}
		}
	}
	if len(rows) == 0 && !c.quiet {
		switch {
		case c.exact:
			fmt.Println(c.label("可去掉 --exact 再试。", "Retry without --exact."))
		case c.offset > 0:
			fmt.Println(c.label("可去掉 --offset 查看第一页。", "Retry without --offset."))
		case !c.global:
			fmt.Println(c.label("请用 dk space 核对当前选择的空间。", "Check the selected space with dk space."))
		}
	}
	if c.explain {
		fmt.Printf(c.label("请求 %s · 实际 %s · 降级 %t\n", "Requested %s · actual %s · degraded %t\n"), requested, r.Mode, degraded)
	}
	mark := search.Highlighter(effective, c.highlight)
	for i, h := range rows {
		if c.quiet {
			fmt.Printf("%s  %s\n", c.noteID(h.Note), safe(h.Title))
			continue
		}
		source := location(h.Note)
		if h.Source != "" {
			source += " · " + h.Source
		}
		if h.Section != "" {
			source += " › " + h.Section
		}
		fmt.Printf("\n%d. %s  [%s]\n   %s\n   %s\n", c.offset+i+1, mark(safe(h.Title)), c.noteID(h.Note), mark(safe(source)), mark(safe(strings.Join(strings.Fields(h.Snippet), " "))))
		if c.explain {
			names := map[string]string{"title": "标题", "section": "章节", "tags": "标签", "body": "正文", "no_literal_match": "无字面匹配"}
			var labels []string
			for _, field := range h.Matches {
				labels = append(labels, c.label(names[field], field))
			}
			fmt.Println(c.label("   匹配位置 ·", "   Match ·"), strings.Join(labels, " / "))
		}
	}
	return nil
}

func sortNotes(notes []store.Note, by string) {
	if by == "" {
		return
	}
	slices.SortStableFunc(notes, func(a, b store.Note) int {
		if by == "title" {
			return strings.Compare(a.Title, b.Title)
		}
		return strings.Compare(b.Updated, a.Updated)
	})
}

// Report observable lexical overlap, never inferred model confidence.
func evidence(n store.Note, section, q string) []string {
	terms := strings.Fields(strings.ToLower(strings.ReplaceAll(search.Terms(q, true), `"`, "")))
	var out []string
	for _, f := range []struct{ name, value string }{{"title", n.Title}, {"section", section}, {"tags", strings.Join(n.Tags, " ")}, {"body", n.Content}} {
		text := strings.ToLower(f.value)
		for _, w := range terms[:min(32, len(terms))] {
			if strings.Contains(text, w) {
				out = append(out, f.name)
				break
			}
		}
	}
	if len(out) == 0 {
		return []string{"no_literal_match"}
	}
	return out
}
