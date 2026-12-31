package tui

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/x/ansi"
	"github.com/pmezard/go-difflib/difflib"
	"github.com/sanm00/dayKnow/internal/search"
	"github.com/sanm00/dayKnow/internal/store"
)

func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\t' {
			return ' '
		}
		if r != '\n' && !unicode.IsPrint(r) {
			return '�'
		}
		return r
	}, s)
}

func line(s string) string { return strings.ReplaceAll(clean(s), "\n", " ") }

func ownerName(n store.Note) string {
	switch n.Owner {
	case store.OwnerUser:
		return "我的"
	case store.OwnerAgent:
		return "Agent"
	default:
		return "归属未确认"
	}
}

func spaceName(n store.Note) string {
	switch n.Scope {
	case "global":
		return "default"
	case "personal":
		return "私人"
	}
	if n.Space == "default" {
		return "space=default"
	}
	return n.Space
}

// Keep the badge short in narrow lists. Give the next step in the reader.
func evidenceHint(reason string) (string, string) {
	switch reason {
	case "repository_unavailable":
		return "仓库未定位", "请在已绑定的项目目录运行 dk。需要跨目录核验时，在该仓库运行 dk space repo remember。"
	case "commit_unavailable":
		return "缺少基准提交", "当前仓库找不到记录的提交。请检查仓库选择与本地提交历史。"
	case "head_unavailable":
		return "无法读取 HEAD", "请检查仓库是否有可读取的当前提交。"
	case "baseline_file_unavailable":
		return "缺少基准文件", "请核对基准提交中是否包含笔记关联的文件。"
	case "invalid_commit", "invalid_file_path":
		return "核验参数有误", "请检查笔记的提交号和相对文件路径。"
	case "metadata_error":
		return "状态数据异常", "无法读取本地复核或同步记录，请检查知识库数据。"
	case "conflict_check_failed":
		return "冲突核验失败", "暂时无法对比相关笔记，引用前请重新检查。"
	case "file_changed":
		return "", "关联文件与基准提交不同，请核对正文中受影响的结论。"
	}
	return "", ""
}

func flags(n store.Note) string {
	var out []string
	switch n.Status {
	case "draft":
		out = append(out, "待审批")
	case "rejected":
		out = append(out, "已驳回")
	case "archived":
		out = append(out, "已归档")
	}
	if n.Sensitivity != nil && n.Sensitivity.HasSensitive {
		out = append(out, "敏感")
	}
	issues := n.Issues
	if len(issues) == 0 && n.Freshness != "" && n.Freshness != "current" {
		issues = []string{n.Freshness}
	}
	for _, v := range issues {
		if v == "unchecked" {
			continue
		}
		s := map[string]string{"conflict": "冲突", "superseded": "已替代", "changed": "版本待核对", "missing": "来源缺失", "source_changed": "来源变更", "unknown": "有效性未知", "due": "待复核"}[v]
		if v == "unknown" {
			if label, _ := evidenceHint(n.EvidenceReason); label != "" {
				s = label
			}
		}
		if s == "" {
			s = v
		}
		out = append(out, s)
	}
	if n.Applicability == "unchecked" {
		out = append(out, "Git "+shortCommit(n.Commit))
	}
	return strings.Join(out, " · ")
}

func shortCommit(commit string) string {
	r := []rune(line(commit))
	return string(r[:min(len(r), 9)])
}

func versionLabel(n store.Note) string {
	if n.Applicability == "" || n.Applicability == "general" {
		return ""
	}
	label := map[string]string{"exact": "基准提交", "compatible": "关联文件一致", "changed": "关联文件已变更", "unknown": "适用性未知", "unchecked": "适用性未核验"}[n.Applicability]
	commit := n.Commit
	if n.MatchedCommit != "" {
		commit = n.MatchedCommit
	}
	if n.Validity == "current" && n.Status == "published" {
		label = "知识有效 · " + label
	}
	return "Git " + shortCommit(commit) + " · " + label
}

func metadata(n store.Note) string {
	s := spaceName(n) + " · " + ownerName(n)
	if f := flags(n); f != "" {
		s += " · " + f
	}
	return s
}

func (m *model) reviewInfo(n store.Note) string {
	if n.Status == "rejected" {
		return "已驳回 · " + line(n.Reason) + " · e 修改后重新送审"
	}
	s := "待人工审批 · " + n.ReviewMode + " · " + n.ReviewReason
	if one, err := m.db.Owner(n); err == nil && one.WillEmbed(n) {
		s += "\n发布后自动向量化 · " + m.db.Config.Remote.BaseURL + " · " + m.db.Config.Remote.Embedding
	} else {
		s += "\n当前未计划自动向量化"
	}
	return s
}

func summary(n store.Note) string {
	return fmt.Sprintf("标题 %s\n类型 %s · 标签 %v · 置顶 %v\n任务 %s · 提交 %s · 文件 %v · 复核 %s\n来源 %s\n",
		line(n.Title), n.Type, n.Tags, n.Pinned, n.Task, n.Commit, n.Files, n.ReviewAfter, n.Source)
}

func (m *model) draft(n store.Note) string {
	header := m.reviewInfo(n) + "\n"
	text := summary(n) + n.Content
	if n.Base == "" || m.fullDraft {
		return header + text
	}
	one, err := m.db.Owner(n)
	if err != nil {
		return header + err.Error() + "\n" + text
	}
	old, err := one.Get(m.ctx, n.ID, n.Scope)
	if err != nil || old.Revision != n.Base {
		return header + "原版本已变化或不可读，请先刷新\n" + text
	}
	prev := summary(old) + old.Content
	if len(text)+len(prev) > 512*1024 || strings.Count(text, "\n")+strings.Count(prev, "\n") > 8000 {
		return header + "文档较长，展开两个版本\n已发布\n" + prev + "\n修订稿\n" + text
	}
	diff, err := difflib.GetUnifiedDiffString(difflib.UnifiedDiff{
		A: difflib.SplitLines(prev), B: difflib.SplitLines(text), FromFile: "已发布", ToFile: "修订稿", Context: 3,
	})
	if err != nil || diff == "" {
		return header + "未发现可显示的差异\n" + text
	}
	return header + "v 查看完整草稿\n" + diff
}

type previewKey struct {
	rev   string
	width int
}

func (m *model) content(n store.Note, w int) []string {
	if m.section == review {
		return wrap(m.draft(n), w)
	}
	k := previewKey{n.Revision, w}
	if lines, ok := m.cache[k]; ok {
		return lines
	}
	text := clean(n.Content)
	if !m.plain && m.db.Config.Display.Markdown && w >= 24 && len(text) < 512*1024 {
		r, err := glamour.NewTermRenderer(glamour.WithStandardStyle("dark"), glamour.WithWordWrap(w-2))
		if err == nil {
			if rendered, e := r.Render(text); e == nil && rendered != "" {
				text = strings.Trim(rendered, "\n")
			}
		}
	}
	lines := strings.Split(ansi.Hardwrap(text, w, true), "\n")
	if len(text) <= 256*1024 {
		if m.cache == nil || len(m.cache) >= 16 {
			m.cache = make(map[previewKey][]string)
		}
		m.cache[k] = lines
	}
	return lines
}

func wrap(text string, w int) []string {
	return strings.Split(ansi.Hardwrap(clean(text), max(w, 1), true), "\n")
}

func hitLine(lines []string, snippet, query string) int {
	// Glamour removes Markdown headings and may wrap a matching passage.
	for _, term := range []string{strings.Trim(snippet, "# …\t"), query} {
		term = strings.ToLower(strings.TrimSpace(term))
		if term == "" {
			continue
		}
		r := []rune(term)
		term = string(r[:min(20, len(r))])
		for i, s := range lines {
			if strings.Contains(strings.ToLower(ansi.Strip(s)), term) {
				return i
			}
		}
	}
	return 0
}

func (m *model) render(jump bool) {
	n := m.notes[m.cursor]
	// Re-read one selected version on entry, never on every resize or
	// cursor movement in the ordinary library list.
	if !m.detail {
		m.detailNote = nil
	} else if n.Status == "published" && n.Commit != "" && len(n.Files) > 0 {
		if m.detailNote == nil || m.detailNote.Revision != n.Revision {
			if one, err := m.db.Owner(n); err == nil {
				if current, err := one.Get(m.ctx, n.ID, n.Scope); err == nil && current.Revision == n.Revision {
					m.detailNote = &current
				}
			}
		}
		if m.detailNote != nil && m.detailNote.Revision == n.Revision {
			n = *m.detailNote
		}
	}
	w := m.previewWidth()
	header := metadata(n)
	if m.detail {
		header += "\n" + n.Title + " · " + n.ID
		if label := versionLabel(n); label != "" {
			header += "\n" + label
		}
		if _, hint := evidenceHint(n.EvidenceReason); hint != "" {
			header += "\n" + hint
		}
		if n.SupersededBy != "" {
			header += "\n替代文档 " + n.SupersededBy
		}
		if len(n.Conflicts) > 0 {
			header += "\n冲突文档 " + strings.Join(n.Conflicts, " ")
		}
		if n.NextReview != "" {
			header += "\n下次复核 " + n.NextReview
		} else if n.ReviewAfter != "" {
			header += "\n复核 " + n.ReviewAfter
		}
		if n.Sensitivity != nil && n.Sensitivity.HasSensitive {
			header += fmt.Sprintf("\n敏感信息 %d 处", len(n.Sensitivity.Findings))
		}
	}
	top := wrap(header, w)
	lines := m.content(n, w)
	m.preview = append(top, lines...)
	if jump || (!m.scrolled && m.effective != "") {
		m.offset = 0
		if m.effective != "" && m.section != review {
			if i := hitLine(lines, m.snippets[n.Revision], m.effective); i > 0 {
				m.offset = max(0, len(top)+i-2)
			}
		}
	}
	m.offset = clamp(m.offset, len(m.preview)-m.rows())
}

func (m *model) visible() []string {
	start := clamp(m.offset, len(m.preview))
	out := append([]string(nil), m.preview[start:min(len(m.preview), start+m.rows())]...)
	mark := search.Highlighter(m.effective, !m.plain && m.db.Config.Search.Highlight)
	for i, text := range out {
		if m.section == review && !m.plain {
			if strings.HasPrefix(text, "+") {
				out[i] = color(text, "32")
			} else if strings.HasPrefix(text, "-") {
				out[i] = color(text, "31")
			}
		} else if m.effective != "" && mark(ansi.Strip(text)) != ansi.Strip(text) {
			out[i] = mark(ansi.Strip(text))
		}
	}
	return out
}
