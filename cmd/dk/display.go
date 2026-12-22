package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/charmbracelet/glamour"
	"github.com/sanm00/dayKnow/internal/store"
	"golang.org/x/term"
)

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
	if term.IsTerminal(int(os.Stdout.Fd())) && os.Getenv("NO_COLOR") == "" {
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

var word = regexp.MustCompile(`[A-Za-z][A-Za-z0-9_]*`)

// Suggest one moved letter only from visible titles. Never change a
// remote query, or rewrite an identifier already present in a visible note.
func suggest(ctx context.Context, s *store.Store, q string) string {
	if strings.ContainsAny(q, "\"\x60_") || len(q) > 512 {
		return ""
	}
	tokens := word.FindAllString(q, -1)
	if len(tokens) != 1 || len(tokens[0]) < 5 || len(tokens[0]) > 40 {
		return ""
	}
	token := strings.ToLower(tokens[0])
	if hits, err := s.Strict(ctx, store.SearchOptions{Query: token, Limit: 1}); err != nil || len(hits) > 0 {
		return ""
	}
	notes, e := s.List(ctx, "", false)
	if e != nil {
		return ""
	}
	vocab := map[string]string{}
	for _, n := range notes {
		if strings.Contains(strings.ToLower(n.Content), token) || strings.Contains(strings.ToLower(n.Title), token) {
			return ""
		}
		for _, w := range word.FindAllString(n.Title, -1) {
			vocab[strings.ToLower(w)] = w
		}
	}
	match := ""
	for candidate, original := range vocab {
		if !movedLetter(token, candidate) {
			continue
		}
		if match != "" && match != original {
			return ""
		}
		match = original
	}
	return match
}
func movedLetter(a, b string) bool {
	if len(a) != len(b) || a == b {
		return false
	}
	for len(a) > 0 && a[0] == b[0] {
		a = a[1:]
		b = b[1:]
	}
	for len(a) > 0 && a[len(a)-1] == b[len(b)-1] {
		a = a[:len(a)-1]
		b = b[:len(b)-1]
	}
	return len(a) >= 2 && (a[1:]+a[:1] == b || b[1:]+b[:1] == a)
}

type resultRow struct {
	store.Hit
	Section string `json:"section,omitempty"`
	Rank    int    `json:"rank"`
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
			for line := range strings.SplitSeq(body[len(lines):], "\n") {
				line = strings.TrimSpace(line)
				if strings.HasPrefix(line, "#") {
					break
				}
				if line != "" && !strings.HasPrefix(line, "```") && !strings.HasPrefix(line, "~~~") {
					snippet = line
					break
				}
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
	requested := "keyword"
	switch {
	case c.exact:
		if c.hybrid || c.vector {
			return store.ErrInvalid
		}
		r.Items, err = s.Strict(ctx, o)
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
		r.Items, err = s.Search(ctx, o)
	}
	if err != nil {
		return err
	}
	r.Items = r.Items[min(len(r.Items), c.offset):]
	if r.Items == nil {
		r.Items = []store.Hit{}
	}
	if r.Warnings == nil {
		r.Warnings = []string{}
	}
	suggestion := ""
	if !c.noTypo && r.Mode == "keyword" && !c.exact {
		suggestion = suggest(ctx, s, q)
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
		rows = append(rows, resultRow{h, section, c.offset + i + 1})
	}
	if c.json {
		return json.NewEncoder(os.Stdout).Encode(object{"ok": true, "schema_version": 2, "data": rows, "mode": r.Mode, "warnings": r.Warnings, "meta": object{"query": q, "requested_mode": requested, "degraded": requested != r.Mode, "returned": len(rows), "suggestion": suggestion}})
	}
	if suggestion != "" {
		fmt.Printf("你是否想搜索 %s？以下仍为原查询结果。\n", safe(suggestion))
	}
	for _, w := range r.Warnings {
		message := map[string]string{"vector_unavailable": "向量不可用，已回退到关键词。请检查索引、授权或网络。", "insufficient_rerank_grants": "获授权的重排候选不足，保留混合排名。", "rerank_unavailable": "重排服务不可用，保留混合排名。"}[w]
		if message == "" {
			message = w
		}
		fmt.Fprintln(os.Stderr, safe(message))
	}
	modes := map[string]string{"keyword": "关键词", "vector": "向量", "hybrid": "混合", "reranked": "混合 + 重排"}
	fmt.Printf("范围  %s · %s检索 · 返回 %d 篇\n", c.selection(), modes[r.Mode], len(rows))
	if len(rows) == 0 {
		fmt.Println("无匹配结果。请检查拼写，或用 dk space 查看已发布知识。")
	}
	if c.explain {
		fmt.Printf("请求 %s · 实际 %s · 降级 %t\n", requested, r.Mode, requested != r.Mode)
	}
	for i, h := range rows {
		source := location(h.Note)
		if h.Source != "" {
			source += " · " + h.Source
		}
		if h.Section != "" {
			source += " › " + h.Section
		}
		fmt.Printf("\n%d. %s  [%s]\n   %s\n   %s\n", c.offset+i+1, safe(h.Title), c.noteID(h.Note), safe(source), safe(strings.Join(strings.Fields(h.Snippet), " ")))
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
