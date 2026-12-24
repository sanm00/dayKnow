// Package tui provides the interactive local DayKnow browser.
package tui

import (
	"context"
	"fmt"
	"github.com/sanm00/dayKnow/internal/search"
	"os"
	"strings"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/lipgloss"
	"github.com/sanm00/dayKnow/internal/store"
)

const spaceMode = "↑↓ 选择空间或输入名称/路径（留空返回全局）"

type model struct {
	plain, usage                                bool
	effective                                   string
	choices                                     []string
	pick                                        int
	ctx                                         context.Context
	db                                          *store.Store
	opts                                        store.Options
	notes                                       []store.Note
	cursor, width, height, offset               int
	query, entry, mode, scope, message, preview string
	drafts, detail                              bool
}

func Run(ctx context.Context, opts store.Options, noColor bool) error {
	s, e := store.Open(ctx, opts, false)
	if e != nil {
		return e
	}
	m := &model{plain: noColor || os.Getenv("NO_COLOR") != "" || s.Config.Display.Color == "never", ctx: ctx, db: s, opts: opts, width: 80, height: 24}
	defer func() { m.db.Close() }()
	m.inventory()
	m.reload()
	_, e = tea.NewProgram(m, tea.WithContext(ctx), tea.WithAltScreen()).Run()
	return e
}
func (m *model) Init() tea.Cmd { return nil }
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if r != '\n' && !unicode.IsPrint(r) {
			return '�'
		}
		return r
	}, s)
}
func (m *model) reload() {
	m.cursor = 0
	m.detail = false
	m.offset = 0
	m.notes = nil
	m.message = ""
	m.usage = false
	m.effective = m.query
	var e error
	if m.query == "" || m.drafts {
		m.notes, e = m.db.List(m.ctx, m.scope, m.drafts)
	} else {
		var hits []store.Hit
		hits, _, m.effective, e = m.db.Guided(m.ctx, store.SearchOptions{Scope: m.scope, Query: m.query}, m.db.Config.Search.Typo)
		if m.effective != m.query {
			m.message = "本地检索词 · " + m.effective
		}
		for _, h := range hits {
			owner, err := m.db.Owner(h.Note)
			if err != nil {
				continue
			}
			n, err := owner.Get(m.ctx, h.ID, h.Scope)
			if err == nil && n.Revision == h.Revision {
				m.notes = append(m.notes, n)
			}
		}
	}
	if e != nil {
		m.message = e.Error()
	}
	m.render()
}
func (m *model) render() {
	m.preview = ""
	if len(m.notes) == 0 {
		return
	}
	n := m.notes[m.cursor]
	width := m.previewWidth()
	text := n.Content
	if m.drafts {
		text = fmt.Sprintf("原文 · %s · %s · %v · pin=%v\n任务 %s · %s · %v · %s\n驳回原因 %s\n%s", n.Title, n.Type, n.Tags, n.Pinned, n.Task, n.Commit, n.Files, n.ReviewAfter, n.Reason, text)
		if n.Source != "" {
			text = fmt.Sprintf("导入来源 %q\n%s", n.Source, text)
		}
		if n.Base != "" {
			old, e := m.db.Get(m.ctx, n.ID, n.Scope)
			if e == nil {
				text = "已发布 · " + old.Title + "\n" + old.Content + "\n──── 修订稿 ────\n" + text
			}
		}
		if m.db.WillEmbed(n) {
			text = fmt.Sprintf("发布后自动向量化至 %q · %q\n%s", m.db.Config.Remote.BaseURL, m.db.Config.Remote.Embedding, text)
		}
		state := "待人工审批 · 本次内容尚未发布 · " + n.ReviewReason
		if n.Status == "rejected" {
			state = "已驳回 · 用 dk edit --draft 修改后重新送审"
		}
		m.preview = lipgloss.NewStyle().Width(width).Render(clean(state + "\n" + text))
	} else if m.plain || !m.db.Config.Display.Markdown {
		m.preview = lipgloss.NewStyle().Width(width).Render(clean(text))
	} else {
		r, e := glamour.NewTermRenderer(glamour.WithStandardStyle("dark"), glamour.WithWordWrap(width-2))
		if e == nil {
			m.preview, _ = r.Render(clean(text))
		}
		if m.preview == "" {
			m.preview = clean(text)
		}
	}
}
func (m *model) submit() {
	var e error
	switch m.mode {
	case spaceMode:
		opts := m.opts
		opts.Spaces = nil
		opts.IncludeDefault = false
		opts.IncludePersonal = false
		opts.AllSpaces = m.entry == ""
		if m.entry != "" {
			opts.Spaces = []string{m.entry}
		}
		var next *store.Store
		next, e = store.Open(m.ctx, opts, false)
		if e == nil {
			m.db.Close()
			m.db = next
			m.opts = opts
			m.scope = ""
			m.query = ""
		}
	case "输入 publish":
		if m.entry == "publish" {
			var owner *store.Store
			owner, e = m.db.Owner(m.notes[m.cursor])
			if e == nil {
				e = owner.Approve(m.ctx, m.notes[m.cursor])
			}
		}
	case "驳回理由":
		var owner *store.Store
		owner, e = m.db.Owner(m.notes[m.cursor])
		if e == nil {
			e = owner.Reject(m.ctx, m.notes[m.cursor], m.entry)
		}
	}
	m.mode = ""
	m.entry = ""
	m.reload()
	if e != nil {
		m.message = e.Error()
	}
}
func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch k := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = k.Width
		m.height = k.Height
		m.render()
	case tea.KeyMsg:
		key := k.String()
		if m.usage && key != "ctrl+c" && key != "q" {
			m.usage = false
			return m, nil
		}
		if key == "ctrl+c" {
			return m, tea.Quit
		}
		if m.mode != "" {
			switch key {
			case "esc":
				m.mode = ""
				m.entry = ""
				m.query = ""
				m.reload()
				return m, nil
			case "enter":
				m.submit()
				return m, nil
			case "up", "down":
				if m.mode == spaceMode && len(m.choices) > 0 {
					if key == "down" {
						m.pick = (m.pick + 1) % len(m.choices)
					} else if m.pick <= 0 {
						m.pick = len(m.choices) - 1
					} else {
						m.pick--
					}
					m.entry = m.choices[m.pick]
				}
			case " ":
				m.entry += " "
			case "backspace":
				if r := []rune(m.entry); len(r) > 0 {
					m.entry = string(r[:len(r)-1])
				}
			default:
				m.entry += string(k.Runes)
			}
			if m.mode == "搜索" {
				m.query = m.entry
				m.reload()
			}
			return m, nil
		}
		switch key {
		case "q":
			return m, tea.Quit
		case "esc":
			if m.detail {
				m.detail = false
				m.offset = 0
				m.render()
				return m, nil
			}
			m.query = ""
			m.reload()
		case "/":
			m.drafts = false
			m.mode = "搜索"
			m.entry = m.query
			m.reload()
		case "p":
			m.inventory()
			m.pick = -1
			m.mode = spaceMode
		case "t":
			m.usage = !m.usage
		case "g", "d", "s":
			opts := store.Options{Home: m.opts.Home, AllSpaces: key == "g", IncludeDefault: key == "d", IncludePersonal: key == "s"}
			m.switchScope(opts)
		case "tab":
			m.drafts = !m.drafts
			m.query = ""
			m.reload()
		case "i":
			m.message = m.db.Diagnostics(m.ctx)
		case "u":
			sources, e := m.db.Sources()
			for _, one := range sources {
				if e = one.Index(m.ctx, "", false); e != nil {
					break
				}
			}
			m.reload()
			if e != nil {
				m.message = e.Error()
			} else {
				m.message = "索引已更新"
			}
		case "enter":
			m.detail = !m.detail && len(m.notes) > 0
			m.render()
			m.offset = 0
		case "a", "r":
			if m.drafts && len(m.notes) > 0 && m.detail && m.notes[m.cursor].Status == "draft" {
				m.mode = "输入 publish"
				if key == "r" {
					m.mode = "驳回理由"
				}
			}
		case "pgdown", "pgup":
			step := max(m.height-7, 1)
			if key == "pgup" {
				step = -step
			}
			m.offset = max(0, min(m.offset+step, m.maxOffset()))
		case "down", "j", "up", "k":
			d := 1
			if key == "up" || key == "k" {
				d = -1
			}
			if m.detail {
				m.offset = max(0, min(m.offset+d, m.maxOffset()))
			} else if len(m.notes) > 0 {
				m.cursor = max(0, min(len(m.notes)-1, m.cursor+d))
				m.offset = 0
				m.render()
			}
		}
	}
	return m, nil
}

func (m *model) inventory() {
	items, err := m.db.Inventory(m.ctx, false, false)
	if err != nil {
		m.message = err.Error()
		return
	}
	m.choices = nil
	for _, i := range items {
		if i.Kind == "space" {
			m.choices = append(m.choices, i.Name)
		}
	}
}
func (m *model) switchScope(o store.Options) {
	next, e := store.Open(m.ctx, o, false)
	if e != nil {
		m.message = e.Error()
		return
	}
	m.db.Close()
	m.db = next
	m.opts = o
	m.query = ""
	m.scope = ""
	m.reload()
}
func (m *model) wide() bool { return !m.detail && m.width >= 108 }
func (m *model) previewWidth() int {
	if m.wide() {
		return m.width - 59
	}
	return max(12, m.width-2)
}
func (m *model) maxOffset() int { return max(0, strings.Count(m.preview, "\n")+1-m.rows()) }
func (m *model) rows() int {
	h := max(1, m.height-4)
	if !m.wide() && !m.detail {
		return max(1, h-min(len(m.notes), h/3, 6))
	}
	return h
}

func (m *model) View() string {
	w, h := max(1, m.width-1), max(1, m.height-4)
	style := lipgloss.NewStyle().MaxWidth(w).MaxHeight(1)
	title := style
	if !m.plain {
		title = title.Bold(true).Foreground(lipgloss.Color("87"))
	}
	var scope []string
	if m.opts.AllSpaces {
		scope = append(scope, "全局")
	} else if m.opts.IncludeDefault {
		scope = append(scope, "默认")
	}
	scope = append(scope, m.opts.Spaces...)
	if m.opts.IncludePersonal {
		scope = append(scope, "私人")
	}
	tab := "已发布"
	if m.drafts {
		tab = "草稿"
	}
	header := fmt.Sprintf(" DayKnow · %s (%d) · %s   %s", tab, len(m.notes), strings.Join(scope, " + "), m.query)
	prompt := m.message
	if m.mode != "" {
		prompt = m.mode + " > " + m.entry + "▏"
	}
	footer := "/ 搜索  ↑↓ 选择  Enter 详情  Tab 审核  p 空间  d 默认  g 全局  s 私人  t 用量  i 状态  u 索引  q 退出"
	if m.detail {
		footer = "↑↓ / PgUp PgDn 滚动 · Enter 返回"
		if m.drafts && len(m.notes) > 0 && m.notes[m.cursor].Status == "draft" {
			footer += " · a 批准 · r 驳回"
		}
	}
	rows := m.rows()
	lines := strings.Split(m.preview, "\n")
	offset := min(m.offset, m.maxOffset())
	body := strings.Join(lines[offset:min(len(lines), offset+rows)], "\n")
	if len(m.notes) == 0 {
		body = "暂无内容 · Tab 查看草稿"
		if m.query != "" {
			body = "无匹配 · Esc 清除搜索"
		}
	}
	if !m.detail {
		count, col := h-rows, w
		if m.wide() {
			count, col = h, 36
		}
		start := max(0, m.cursor-count+1)
		mark := search.Highlighter(m.effective, !m.plain && m.db.Config.Search.Highlight)
		var list []string
		for i := start; i < min(len(m.notes), start+count); i++ {
			n := m.notes[i]
			prefix := "  "
			if i == m.cursor {
				prefix = "› "
			}
			if m.drafts {
				if n.Status == "rejected" {
					prefix += "[已驳回] "
				} else {
					prefix += "[待审批] "
				}
			}
			line := prefix + mark(strings.ReplaceAll(clean(n.Title), "\n", " ")) + " · " + clean(n.Location())
			list = append(list, style.MaxWidth(col).Render(line))
		}
		results := strings.Join(list, "\n")
		if m.wide() {
			spaces := []string{"g 全局", "d 默认", "s 私人", "p 命名空间"}
			first := max(0, m.pick-max(1, h-4)+1)
			for i := first; i < min(len(m.choices), first+max(0, h-4)); i++ {
				prefix := "  "
				if m.mode == spaceMode && m.pick == i {
					prefix = "› "
				}
				spaces = append(spaces, prefix+clean(m.choices[i]))
			}
			pane := func(width int, s string) string {
				return lipgloss.NewStyle().Width(width).MaxWidth(width).Height(h).MaxHeight(h).Render(s)
			}
			body = lipgloss.JoinHorizontal(lipgloss.Top, pane(17, strings.Join(spaces, "\n")), " │ ", pane(col, results), " │ ", pane(m.previewWidth()-1, body))
		} else if results != "" {
			body = results + "\n" + body
		}
	}
	if m.usage {
		body = "全库累计 · 服务报告用量\n"
		u, e := m.db.Usage(m.ctx)
		if e != nil {
			body = clean(e.Error())
		} else {
			for _, path := range []string{"/embeddings", "/rerank"} {
				v := u[path]
				body += fmt.Sprintf("\n%s · 请求 %d · 未报告 %d · token %d", path, v.Requests, v.Requests-v.Reported, v.Tokens)
			}
		}
		footer = "任意键返回 · q 退出"
	}
	return title.Render(clean(header)) + "\n" + lipgloss.NewStyle().Height(h).MaxHeight(h).MaxWidth(w).Render(body) + "\n" + title.Render(clean(prompt)) + "\n" + style.Render(footer)
}
