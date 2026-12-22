// Package tui provides the interactive local DayKnow browser.
package tui

import (
	"context"
	"fmt"
	"strings"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/lipgloss"
	"github.com/sanm00/dayKnow/internal/store"
)

const spaceMode = "↑↓ 选择空间或输入名称/路径（留空返回全局）"

type model struct {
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

func Run(ctx context.Context, opts store.Options) error {
	s, e := store.Open(ctx, opts, false)
	if e != nil {
		return e
	}
	m := &model{ctx: ctx, db: s, opts: opts, width: 80, height: 24}
	defer func() { m.db.Close() }()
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
	var e error
	if m.query == "" || m.drafts {
		m.notes, e = m.db.List(m.ctx, m.scope, m.drafts)
	} else {
		var hits []store.Hit
		hits, e = m.db.Search(m.ctx, store.SearchOptions{Scope: m.scope, Query: m.query})
		for _, h := range hits {
			n, err := m.db.Get(m.ctx, h.ID, h.Scope)
			if err == nil {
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
		if m.db.Queued(n) {
			text = fmt.Sprintf("发布后自动向量化至 %q · %q\n%s", m.db.Config.Remote.BaseURL, m.db.Config.Remote.Embedding, text)
		}
		m.preview = lipgloss.NewStyle().Width(max(12, m.width-2)).Render(clean(text))
	} else {
		r, e := glamour.NewTermRenderer(glamour.WithStandardStyle("dark"), glamour.WithWordWrap(max(12, m.width-4)))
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
			m.query = ""
			m.reload()
		case "/":
			m.drafts = false
			m.mode = "搜索"
			m.entry = m.query
			m.reload()
		case "p":
			spaces, err := m.db.Inventory(m.ctx, false, false)
			if err != nil {
				m.message = err.Error()
				break
			}
			m.choices = nil
			for _, i := range spaces {
				if i.Kind == "space" {
					m.choices = append(m.choices, i.Name)
				}
			}
			m.pick = -1

			m.mode = spaceMode
		case "tab":
			m.drafts = !m.drafts
			m.query = ""
			m.reload()
		case "s":
			opts := store.Options{Home: m.opts.Home, IncludePersonal: !m.opts.IncludePersonal, AllSpaces: m.opts.IncludePersonal}
			next, err := store.Open(m.ctx, opts, false)
			if err != nil {
				m.message = err.Error()
				break
			}
			m.db.Close()
			m.db = next
			m.opts = opts
			m.scope = ""
			m.query = ""
			m.reload()
		case "i":
			m.message = m.db.Diagnostics(m.ctx)
		case "u":
			e := m.db.Index(m.ctx, m.scope, false)
			m.reload()
			if e != nil {
				m.message = e.Error()
			} else {
				m.message = "索引已更新"
			}
		case "enter":
			m.detail = !m.detail
			m.offset = 0
		case "a", "r":
			if m.drafts && len(m.notes) > 0 && m.detail {
				m.mode = "输入 publish"
				if key == "r" {
					m.mode = "驳回理由"
				}
			}
		case "down", "j", "up", "k":
			d := 1
			if key == "up" || key == "k" {
				d = -1
			}
			if m.detail {
				m.offset = max(0, min(m.offset+d, strings.Count(m.preview, "\n")))
			} else if len(m.notes) > 0 {
				m.cursor = max(0, min(len(m.notes)-1, m.cursor+d))
				m.render()
			}
		}
	}
	return m, nil
}
func (m *model) View() string {
	w := max(12, m.width-1)
	tab := "已发布"
	if m.drafts {
		tab = "待审核"
	}
	var parts []string
	if m.opts.AllSpaces {
		parts = append(parts, "全局")
	} else if m.opts.IncludeDefault {
		parts = append(parts, "默认")
	}
	parts = append(parts, m.opts.Spaces...)
	if m.opts.IncludePersonal {
		parts = append(parts, "私人")
	}
	scope, target := "范围", strings.Join(parts, " + ")
	header := fmt.Sprintf(" DayKnow  ·  %s (%d)  ·  %s  ·  %s  %s", tab, len(m.notes), scope, clean(target), m.query)
	title := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("87")).MaxWidth(w)
	rows := max(1, m.height-6)
	var b strings.Builder
	if !m.detail {
		count := min(7, max(1, rows/3))
		start := max(0, m.cursor-count+1)
		for i := start; i < min(len(m.notes), start+count); i++ {
			n := m.notes[i]
			line := fmt.Sprintf("%s · %s · %s", clean(n.Location()), n.Status, strings.ReplaceAll(clean(n.Title), "\n", " "))
			if i == m.cursor {
				line = title.Render("› " + line)
			} else {
				line = "  " + line
			}
			b.WriteString(lipgloss.NewStyle().MaxWidth(w).Render(line) + "\n")
			rows--
		}
	}
	content := strings.Split(m.preview, "\n")
	if len(m.notes) == 0 {
		content = []string{"暂无内容"}
	}
	b.WriteString(strings.Join(content[m.offset:min(len(content), m.offset+max(1, rows))], "\n"))
	footer := "/ 搜索 · ↑↓ 移动 · Enter 详情 · Tab 审核 · s 范围 · p 选空间 · i 状态 · u 索引 · q 退出"
	if m.detail && m.drafts {
		footer = "↑↓ 滚动 · a 批准 · r 驳回 · Enter 返回"
	}
	prompt := m.message
	if m.mode != "" {
		prompt = m.mode + " > " + m.entry + "▏"
	}
	return title.Render(clean(header)) + "\n" + lipgloss.NewStyle().Height(max(1, m.height-5)).MaxHeight(max(1, m.height-5)).MaxWidth(w).Render(b.String()) + "\n" + title.Render(clean(prompt)) + "\n" + lipgloss.NewStyle().MaxWidth(w).Render(footer)
}
