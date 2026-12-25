package store

import (
	"context"
	"github.com/sanm00/dayKnow/internal/search"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

var word = regexp.MustCompile(`[A-Za-z][A-Za-z0-9_]*`)

// Only correct a unique near match in visible titles or tags. Never change a
// remote query, or rewrite an identifier already present in a visible note.
func suggest(ctx context.Context, s *Store, o SearchOptions) string {
	q := o.Query
	if strings.ContainsAny(q, "\"\x60_") || len(q) > 512 {
		return ""
	}
	tokens := word.FindAllString(q, -1)
	if len(tokens) != 1 || len(tokens[0]) < 5 || len(tokens[0]) > 40 {
		return ""
	}
	token := strings.ToLower(tokens[0])
	if hits, err := s.Strict(ctx, SearchOptions{Scope: o.Scope, Filter: o.Filter, Query: token, Limit: 1}); err != nil || len(hits) > 0 {
		return ""
	}
	// Read only indexed titles on a miss. Revalidate every plausible match
	// against the approved Markdown before exposing a correction.
	keys, e := s.scopes(o.Scope)
	if e != nil || len(keys) == 0 {
		return ""
	}
	args := make([]any, len(keys))
	for i, k := range keys {
		args[i] = k
	}
	rows, e := s.db.QueryContext(ctx, "SELECT owner,id,revision,title FROM "+s.docsTable()+" WHERE owner IN (?"+strings.Repeat(",?", len(keys)-1)+") ORDER BY owner,id", args...)
	if e != nil {
		return ""
	}
	defer rows.Close()
	ctx = withValidity(ctx)
	match := ""
	for rows.Next() {
		var owner, id, rev, title string
		if rows.Scan(&owner, &id, &rev, &title) != nil {
			return ""
		}
		if !plausible(title, token) {
			continue
		}
		n, e := s.load(owner, id, false)
		if e != nil || n.Revision != rev {
			continue
		}
		s.fresh(ctx, &n)
		n, ok := s.filtered(n, o.Filter)
		if !ok {
			continue
		}
		for _, w := range word.FindAllString(n.Title+" "+strings.Join(n.Tags, " "), 64) {
			if !nearWord(token, strings.ToLower(w)) {
				continue
			}
			if match != "" && !strings.EqualFold(match, w) {
				return ""
			}
			match = w
		}
	}
	if rows.Err() != nil {
		return ""
	}
	return match
}
func plausible(title, token string) bool {
	for w := range strings.FieldsSeq(title) {
		if len(w) >= len(token)-1 && len(w) <= len(token)+1 && nearWord(token, strings.ToLower(w)) {
			return true
		}
	}
	return false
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

func nearWord(a, b string) bool {
	if movedLetter(a, b) {
		return true
	}
	if len(a) > len(b) {
		a, b = b, a
	}
	if len(b)-len(a) > 1 || a == b {
		return false
	}
	for len(a) > 0 && a[0] == b[0] {
		a, b = a[1:], b[1:]
	}
	if len(a) == len(b) {
		a = a[1:]
	}
	return a == b[1:]
}

var howTo = regexp.MustCompile(`(?i)^(?:请问)?(?:如何使用|怎样使用|怎么使用|怎么用|如何用|how (?:do i|to) use )\s*(.+?)[？?。]*$`)
var guideHeading = regexp.MustCompile(`(?i)^#{1,6}\s+.*(上手|入门|快速开始|使用方法|quick ?start|getting started|usage$)`)

// Guided is local only. Keep remote requests and benchmark queries untouched.
func (s *Store) Guided(ctx context.Context, o SearchOptions, typo bool) ([]Hit, string, string, error) {
	return s.guided(ctx, o, typo, false)
}

func (s *Store) guided(ctx context.Context, o SearchOptions, typo, focused bool) ([]Hit, string, string, error) {
	original := o.Query
	subject := howTo.FindStringSubmatch(strings.TrimSpace(original))
	if o.Limit < 0 {
		return nil, "", original, ErrInvalid
	}
	if subject != nil {
		o.Query = strings.TrimSpace(subject[1])
	}
	correction := ""
	if alt := search.IdentifierAlternative(o.Query); typo && alt != "" && !strings.Contains(o.Query, "_") {
		// A split symbol is already a valid match. Avoid scanning titles for a typo.
		split := o
		split.Query, split.Limit = alt, 1
		if h, err := s.Strict(ctx, split); err == nil && len(h) > 0 {
			typo = false
		}
	}
	if typo {
		correction = suggest(ctx, s, o)
		if correction != "" {
			o.Query = word.ReplaceAllString(o.Query, correction)
		}
	}
	if !strings.ContainsAny(original, "\"\x60_") {
		normalized := phrases.Replace(o.Query)
		if search.Terms(normalized, true) != "" {
			o.Query = strings.TrimSpace(normalized)
		}
	}
	rank := newHeadingRank(o.Query, original, subject != nil)
	rank.focused = focused
	hits, e := s.rankedKeyword(ctx, o, true, &rank)
	if e == nil && len(hits) == 0 && o.Query != original {
		o.Query = original
		correction = ""
		hits, e = s.rankedKeyword(ctx, o, true, &rank)
	}
	return hits, correction, o.Query, e
}

var phrases = strings.NewReplacer(
	"是什么意思", " ", "有什么要求", " ", "会不会", " ",
	"怎么回事", " ", "怎么做", " ", "查不到", "搜索",
	"搜不出来", "搜索", "搜索不到", "搜索", "找不着", "查找",
	"配置文件在哪", "配置文件", "导进来", "导入", "导进去", "导入",
	"导出到", "导出", "备份还原", "备份 恢复", "还原", "恢复",
	"重建索引", "索引 重建", "重新索引", "索引 重建", "初次运行", "初始化",
	"新手教程", "入门", "装好", "安装", "报错", "错误",
	"重排序", "重排", "如何", " ", "怎么", " ",
	"怎样", " ", "装上", "安装", "导进", "导入",
	"汇入", "导入", "向量化模型", "向量模型", "搜不到", "搜索",
	"检索不到", "搜索", "设定", "配置", "说明书", "手册",
	"命令行", "CLI",
)

type headingRank struct {
	terms, aliases                   []string
	passage                          search.PassageQuery
	guide, chinese, trouble, focused bool
}

func newHeadingRank(q, original string, guide bool) headingRank {
	terms := strings.Fields(strings.ToLower(strings.ReplaceAll(search.Terms(q, true), `"`, "")))
	terms = terms[:min(32, len(terms))]
	return headingRank{terms: terms, passage: search.NewPassageQuery(q, terms), guide: guide, chinese: hasHan(original), trouble: problem.MatchString(original)}
}

var problem = regexp.MustCompile(`(?i)为什么|为何|报错|失败|不到|不出来|无法|errors?\b|fail(?:s|ed|ure|ing)?\b|troubleshoot`)
var diagnostics = regexp.MustCompile(`(?i)诊断|排查|故障|常见问题|troubleshoot|diagnostic|doctor`)

func hasHan(s string) bool {
	return strings.IndexFunc(s, func(r rune) bool { return unicode.Is(unicode.Han, r) }) >= 0
}
func (r headingRank) weight(line string) int {
	text := strings.ToLower(line)
	score := 0
	for _, w := range r.terms {
		if strings.Contains(text, w) {
			score += 2
			if text == w {
				score++
			}
		}
	}
	for _, alias := range r.aliases {
		if !slices.Contains(r.terms, alias) && strings.Contains(text, alias) {
			score += 2
		}
	}
	return score
}
func (r headingRank) score(n Note) (int, string) {
	title := r.weight(n.Title)
	if title >= 4 && r.passage.Broad() {
		title += 4
	}
	best := 0
	heading := ""
	fenced := false
	for line := range strings.SplitSeq(n.Content, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~") {
			fenced = !fenced
			continue
		}
		if fenced || !strings.HasPrefix(line, "#") {
			continue
		}
		rest := strings.TrimLeft(line, "#")
		if len(line)-len(rest) > 6 || !strings.HasPrefix(rest, " ") {
			continue
		}
		name := strings.TrimSpace(rest)
		if name == n.Title {
			continue
		}
		value := r.weight(name)
		if r.guide && guideHeading.MatchString(line) && (title > 0 || len(r.terms) == 1) {
			value += 8
			if r.chinese == hasHan(name) {
				value += 2
			}
		}
		if r.trouble && (value > 0 || title > 0 && len(r.aliases) == 0) && diagnostics.MatchString(name) {
			value += 5
		}
		if value > best {
			heading = line
			best = value
		}
	}
	if score, line := r.passage.Best(n.Content, r.aliases); score > 0 && !r.guide {
		if score >= best || score >= 6 && r.passage.Broad() && len(n.Content) > 512 {
			heading = line
		}
		if len(n.Content) > 512 && hasHan(heading) {
			if r.chinese {
				score += 2
			} else if r.passage.Broad() {
				score -= 4
			}
		}
		// For long questions the best heading may be unrelated to the winning line.
		if r.passage.Broad() && best < 8 {
			best = min(best, 2)
		}
		return title + best + score, heading
	}
	return title + best, heading
}
