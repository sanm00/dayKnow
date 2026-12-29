package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/sanm00/dayKnow/internal/search"
	"github.com/sanm00/dayKnow/internal/store"
)

func color(text, style string) string { return "\033[" + style + "m" + text + "\033[0m" }

func (m *model) accent(s string) string {
	if m.plain {
		return s
	}
	return color(s, "1;36")
}

func (m *model) cols() int { return max(1, m.width-1) }

func (m *model) heightBody() int { return max(1, m.height-4) }

func (m *model) split() bool { return !m.detail && m.width >= 80 }

func (m *model) listWidth() int {
	if !m.split() {
		return m.cols()
	}
	return min(48, m.cols()*2/5)
}

func (m *model) previewWidth() int {
	if m.split() {
		return m.cols() - m.listWidth() - 3
	}
	return m.cols()
}

func (m *model) rows() int {
	h := m.heightBody()
	if !m.detail && !m.split() {
		return min(4, h/3)
	}
	return h
}

func (m *model) infoLines() []string { return wrap(m.modal.text, m.cols()) }

func pad(s string, w int) string {
	s = ansi.Truncate(s, w, "…")
	return s + strings.Repeat(" ", max(0, w-ansi.StringWidth(s)))
}

func (m *model) listTitle(n store.Note, w int, selected bool, mark func(string) string) string {
	title := line(n.Title)
	prefix, style := "  ", "1"
	if selected {
		prefix, style = "› ", "1;7"
	} else {
		title = mark(title)
	}
	badge := ""
	if f := flags(n); f != "" {
		badge = " [" + ansi.Truncate(line(f), w/3, "…") + "]"
	}
	row := pad(prefix+title, w-ansi.StringWidth(badge)) + badge
	if m.plain {
		return row
	}
	return color(row, style)
}

func (m *model) listMetadata(n store.Note, w int) string {
	prefix, gap := "  └ 空间 ", "  归属 "
	if w < 29 {
		// Fit "default" plus the longest owner label in 25 cells.
		prefix, gap = "└空间 ", " 归属 "
	}
	// Keep the owner column aligned even for mixed-width space names.
	spaceWidth := min(20, w-ansi.StringWidth(prefix+gap+"未确认"))
	space := pad(line(spaceName(n)), spaceWidth)
	owner := strings.TrimPrefix(ownerName(n), "归属")
	row := prefix + space + gap + owner
	if m.plain {
		return row
	}
	return color(row, "2")
}

func (m *model) body() []string {
	if m.busy {
		return nil
	}
	if m.loading {
		return []string{"正在检索…"}
	}
	if len(m.notes) == 0 {
		if m.query != "" {
			return []string{"无匹配 · Esc 清空搜索，p 更换空间"}
		}
		return []string{[]string{"暂无知识 · n 新增，o 查看其他归属", "暂无草稿 · Tab 返回知识", "暂无归档 · Esc 返回知识"}[m.section]}
	}
	preview := m.visible()
	if m.detail {
		return preview
	}
	h, w := m.heightBody(), m.listWidth()
	if !m.split() {
		h -= m.rows()
	}
	list := make([]string, h)
	stride := 2
	if h < 4 {
		stride = 1
	}
	count := max(1, h/stride)
	start := clamp(m.cursor-count/2, len(m.notes)-count)
	mark := search.Highlighter(m.effective, !m.plain && m.db.Config.Search.Highlight)
	for j := start; j < min(start+count, len(m.notes)); j++ {
		n := m.notes[j]
		pos := (j - start) * stride
		list[pos] = m.listTitle(n, w, j == m.cursor, mark)
		if stride == 2 {
			list[pos+1] = m.listMetadata(n, w)
		}
	}
	if !m.split() {
		return append(list, preview...)
	}
	for j, s := range list {
		right := ""
		if j < len(preview) {
			right = preview[j]
		}
		list[j] = pad(s, w) + " │ " + right
	}
	return list
}

// Keep the next step visible even when the terminal cannot fit all shortcuts.
func (m *model) shortcuts(primary string, extra ...string) string {
	for _, hint := range extra {
		if ansi.StringWidth(primary)+2+ansi.StringWidth(hint) <= m.cols() {
			primary += "  " + hint
		}
	}
	return primary
}

func (m *model) footer() string {
	if m.loading {
		return "↑↓ 选择  / 搜索  Esc 返回"
	}
	if m.busy {
		return "正在处理，请稍候…"
	}
	if m.detail {
		s := "Esc 返回  ↑↓ 滚动  "
		switch m.section {
		case archive:
			return m.shortcuts("D 永久删除  r 恢复", "Esc 返回", "? 帮助", "↑↓ 滚动")
		case review:
			if len(m.notes) > 0 && m.notes[m.cursor].Status == "draft" {
				s += "a 批准  r 驳回  "
			}
			return s + "v 对比  e 编辑  ? 帮助"
		default:
			return m.shortcuts("a 归档  A 归档与删除", "Esc 返回", "? 帮助", "e 编辑", "h 历史", "↑↓ 滚动")
		}
	}
	switch m.section {
	case review:
		return m.shortcuts("↑↓ 选择  Enter 审核", "/ 搜索", "Tab 知识", "p 空间", "? 帮助")
	case archive:
		if len(m.notes) == 0 {
			return "Esc 返回  o 归属  ? 帮助"
		}
		return m.shortcuts("Enter 详情 → D 永久删除", "↑↓ 选择", "r 恢复", "Esc 返回", "? 帮助", "/ 搜索")
	}
	if len(m.notes) == 0 {
		return m.shortcuts("A 归档与删除  ? 帮助", "n 新增", "p 空间", "o 归属", "Tab 审核", ": 命令", "q 退出")
	}
	return m.shortcuts("a 归档  A 归档与删除", "↑↓ 选择", "Enter 阅读", "/ 搜索", "p 空间", "o 归属", "? 帮助", "n 新增", "Tab 审核", ": 命令", "q 退出")
}

func (m *model) prompt() string {
	d := m.modal
	r := []rune(d.text)
	label := string(d.kind) + " › "
	switch d.kind {
	case move, restore, remove:
		label += "输入 yes "
	case approve:
		label += "输入 publish "
	case reject:
		label += "理由 "
	}
	prefix := label + string(r[:d.pos])
	if cut := ansi.StringWidth(prefix) + 1 - m.cols(); cut > 0 {
		prefix = ansi.TruncateLeft(prefix, cut+1, "…")
	}
	return prefix + "▏" + string(r[d.pos:])
}

func (m *model) menu(height int) (lines []string, status, footer string) {
	d := m.modal
	choices := d.choices()
	count := max(1, height-1)
	if d.kind == targetMode {
		if m.project.Selector == "" {
			lines = append(lines, "项目未绑定可用空间，请明确选择")
		} else {
			lines = append(lines, "项目绑定 · "+line(m.project.Selector))
		}
	} else if d.kind == scopeMode {
		lines = append(lines, "筛选名称或输入 Git 路径")
	} else {
		lines = append(lines, "输入命令或筛选名称")
	}
	start := clamp(d.pick-count/2, len(choices)-count)
	for i := start; i < min(len(choices), start+count); i++ {
		c := choices[i]
		s := line(c.label)
		if c.key != "" {
			s = c.key + "  " + s
		}
		if i == d.pick {
			s = m.accent("› " + s)
		} else {
			s = "  " + s
		}
		lines = append(lines, s)
	}
	if len(choices) == 0 {
		lines = append(lines, "没有匹配项")
	}
	return lines, m.prompt(), "↑↓ 选择  Enter 确认  Esc 取消"
}

func (m *model) confirmation() string {
	if m.modal.kind == newMode {
		return "新建知识 · " + m.form.target.Space + " · " + ownerName(m.form.note) + "\n\no 切换归属 · Enter 打开编辑器\n首行作为标题，保存并退出后按审核策略提交。\n已授权的项目发布后可能自动向量化。"
	}
	n := m.notes[m.cursor]
	s := string(m.modal.kind) + " · " + metadata(n) + "\n" + n.ID + "\n"
	switch m.modal.kind {
	case move:
		return s + line(n.Title) + "\n归档后按 A 打开归档列表，可恢复或永久删除。"
	case remove:
		p := m.deletion
		return fmt.Sprintf("永久删除 · 不可撤销\n%s\n%s\nID %s\n将清除文档、历史 %d 版、索引和向量。\n保留其他引用 %d 处及外部备份，源文件可能重新导入。",
			line(n.Title), metadata(n), n.ID, p.History, p.References)
	case approve:
		s += m.reviewInfo(n) + "\n"
	}
	return s + line(n.Title)
}

func (m *model) View() string {
	w, h := m.cols(), m.heightBody()
	if m.height < 6 || m.width < 26 {
		return ansi.Truncate("请放大终端", w, "")
	}
	tab := []string{"知识", "审核", "归档"}[m.section]
	owner := owners[m.owner]
	if m.section == review {
		owner = "全部归属"
	}
	title := fmt.Sprintf("DayKnow · %s %d · %s · %s · 待审 %d", tab, len(m.notes), line(m.scopeLabel()), owner, m.pending)
	if m.project.Selector != "" {
		title += " · 项目 " + line(m.project.Selector)
	}
	title += " · 本地"
	status := line(m.message)
	footer := m.footer()
	if m.loading {
		status = "检索中…"
	}
	if status == "" && m.query != "" {
		status = "/ " + line(m.query)
		if m.effective != strings.TrimSpace(m.query) {
			status += " → " + line(m.effective)
		}
	}
	if status == "" && len(m.notes) > 0 {
		status = fmt.Sprintf("%d/%d · %s", m.cursor+1, len(m.notes), line(metadata(m.notes[m.cursor])))
	}
	var body []string
	switch m.modal.kind {
	case panel:
		title = line(m.modal.title)
		lines := m.infoLines()
		start := clamp(m.scroll, len(lines)-h)
		body = lines[start:min(start+h, len(lines))]
		status = fmt.Sprintf("%d/%d", start+len(body), len(lines))
		footer = "↑↓ 滚动  Esc 返回"
	case scopeMode, targetMode, commands:
		menuHeight := h
		preview := m.modal.scopeLines
		if len(preview) > 0 && m.width < 80 {
			menuHeight -= min(4, h/3)
		}
		body, status, footer = m.menu(menuHeight)
		if len(preview) > 0 && m.width >= 80 {
			side := make([]string, h)
			for i := range side {
				if i < len(body) {
					side[i] = body[i]
				}
				side[i] = pad(side[i], 30) + " │ "
				if i < len(preview) {
					side[i] += preview[i]
				}
			}
			body = side
		} else if len(preview) > 0 {
			body = append(body, preview...)
		}
	case searchMode:
		body = m.body()
		status = m.prompt()
		footer = "↑↓ 选择  Enter 阅读  Esc 取消  Ctrl+U 清空"
	case "":
		body = m.body()
	default:
		body = wrap(m.confirmation(), w)
		start := clamp(m.modal.top, len(body)-h)
		status = m.prompt()
		if m.modal.kind == newMode {
			status = "o 切换归属"
		}
		footer = "Enter 确认  Esc 取消"
		if len(body) > h {
			footer = "PgUp/PgDn 翻页  Enter 确认  Esc 取消"
		}
		body = body[start:]
	}
	if m.message != "" && m.modal.kind != "" {
		footer = line(m.message)
	}
	lines := []string{m.accent(ansi.Truncate(title, w, "…"))}
	for i := 0; i < h; i++ {
		s := ""
		if i < len(body) {
			s = ansi.Truncate(body[i], w, "…")
		}
		lines = append(lines, s)
	}
	lines = append(lines, m.accent(ansi.Truncate(status, w, "…")), ansi.Truncate(footer, w, "…"))
	return strings.Join(lines, "\n")
}
