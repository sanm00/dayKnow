package tui

import (
	"context"
	"fmt"
	"strings"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/sanm00/dayKnow/internal/store"
)

type mode string

const (
	searchMode mode = "搜索"
	scopeMode  mode = "选择空间"
	targetMode mode = "新增到"
	commands   mode = "命令"
	panel      mode = "信息"
	newMode    mode = "新建"
	approve    mode = "批准"
	reject     mode = "驳回"
	move       mode = "归档"
	restore    mode = "恢复"
	remove     mode = "永久删除"
)

type choice struct {
	label, key string
	space      store.HubSpace
}
type modal struct {
	kind           mode
	text, title    string
	pos, pick, top int
	items          []choice
	scopeLines     []string
	cancelScope    context.CancelFunc
}

func (d modal) confirming() bool {
	switch d.kind {
	case newMode, move, restore, approve, reject, remove:
		return true
	}
	return false
}

var commandsList = []choice{
	{label: "切换归档列表（恢复或永久删除）", key: "A"}, {label: "刷新列表", key: "ctrl+r"}, {label: "索引与配置摘要", key: "i"},
	{label: "更新当前范围索引", key: "u"}, {label: "用量统计", key: "t"}, {label: "快捷键", key: "?"},
}

const help = `/ 搜索   ↑↓ 或 j/k 选择   Enter 阅读   Esc 逐层返回
输入时 ←→ 移动，Ctrl+U 清空，回车打开选中项
p 选空间，↑↓ 预览，Enter 切换，也可输入 Git 路径
g 全部   d 默认   s 私人
o 我的 / Agent / 全部归属   我的包含归属未确认的记录
切换页面后 ↑↓ 选文章并预览，Enter 全屏阅读
n 新增   e 编辑   h 历史
知识列表按 a，输入 yes 回车归档。按 A 打开归档列表。
选中归档文档后按 r，输入 yes 回车恢复。
永久删除需在归档列表按 Enter 查看详情，再按大写 D。
核对影响后输入 yes 回车确认，Esc 取消。删除不可撤销。
Tab 切换审核（所有归属）   v 修订差异 / 完整草稿
审核详情 a 批准   r 驳回   e 修改已驳回的草稿
PgUp/PgDn 翻页   Home/End 首尾   Ctrl+R 刷新
: 命令   i 诊断   u 更新索引   t 用量   q 退出`

func (m *model) info(title, body string) {
	m.modal = modal{kind: panel, title: title, text: body}
	m.scroll = 0
}

func (m *model) picker(create bool) {
	spaces, err := m.db.HubSpaces(m.ctx, false)
	if err != nil {
		m.message = err.Error()
		return
	}
	d := modal{kind: scopeMode}
	if create {
		m.project, err = m.db.Project(m.ctx, ".")
		if err != nil {
			m.message = err.Error()
			return
		}
		d.kind = targetMode
		d.pick = -1
	} else {
		d.items = append(d.items, choice{label: "全部空间", key: "g"})
	}
	for _, s := range spaces {
		if create && m.project.Selector == s.Space {
			d.pick = len(d.items)
		} else if !create && !m.opts.AllSpaces && m.scopeLabel() == s.Space {
			d.pick = len(d.items)
		}
		d.items = append(d.items, choice{label: s.Space, space: s})
	}
	m.modal = d
}

type scopePreview struct {
	ctx   context.Context
	lines []string
}

func (d *modal) stopScopePreview() {
	if d.cancelScope != nil {
		d.cancelScope()
		d.cancelScope = nil
	}
}

// Preview the highlighted space without committing a scope change. A separate
// context keeps Esc and late responses independent of the main list read.
func (m *model) previewSpace() tea.Cmd {
	d := &m.modal
	d.stopScopePreview()
	d.scopeLines = nil
	choices := d.choices()
	if d.pick < 0 || d.pick >= len(choices) {
		return nil
	}
	c := choices[d.pick]
	header := "预览 · " + line(c.label)
	d.scopeLines = []string{header, "正在检索…"}
	ctx, cancel := context.WithCancel(m.ctx)
	d.cancelScope = cancel
	db, sec, f, q := m.db, m.section, filter(m.owner), strings.TrimSpace(m.query)
	return func() tea.Msg {
		m.work.Lock()
		defer m.work.Unlock()
		if ctx.Err() != nil {
			return nil
		}
		// The "all spaces" choice has an empty hub selector.
		view, err := db.HubView(ctx, c.space.Space)
		var r result
		if err == nil {
			err = r.read(ctx, view, sec, f, q, false)
		}
		if err != nil {
			return scopePreview{ctx, []string{header, line(err.Error())}}
		}
		lines := []string{fmt.Sprintf("%s · %d 篇", header, len(r.notes))}
		for _, n := range r.notes {
			lines = append(lines, line(n.Title))
		}
		return scopePreview{ctx, lines}
	}
}

func (d modal) choices() []choice {
	if d.text == "" {
		return d.items
	}
	var out []choice
	for _, c := range d.items {
		if strings.Contains(strings.ToLower(c.label), strings.ToLower(d.text)) || strings.EqualFold(c.key, d.text) {
			if c.label == d.text || c.key == d.text {
				out = append([]choice{c}, out...)
			} else {
				out = append(out, c)
			}
		}
	}
	return out
}

func (m *model) input(k tea.KeyMsg) tea.Cmd {
	d := &m.modal
	key := k.String()
	if key == "esc" {
		kind := d.kind
		d.stopScopePreview()
		m.modal = modal{}
		m.form = editForm{}
		m.message = ""
		if kind == searchMode {
			m.position = m.before
			return m.load(false)
		}
		return nil
	}
	if d.kind == panel {
		if key == "enter" || key == "q" || key == "?" || key == "t" || key == "i" || key == "h" {
			m.modal = modal{}
			return nil
		}
		m.scroll = clamp(m.scroll+delta(key, m.heightBody()), len(m.infoLines())-m.heightBody())
		return nil
	}
	if d.confirming() {
		if key == "pgdown" || key == "pgup" {
			d.top = clamp(d.top+delta(key, m.heightBody()), len(wrap(m.confirmation(), m.cols()))-m.heightBody())
			m.message = ""
			return nil
		}
		if key == "enter" && (m.height < 6 || m.width < 26 || d.top+m.heightBody() < len(wrap(m.confirmation(), m.cols()))) {
			m.message = "PgDn 查看完整提示后确认"
			return nil
		}
	}
	if key == "enter" {
		return m.submit()
	}
	if d.kind == newMode {
		if key == "o" {
			if m.form.note.Owner == store.OwnerUser {
				m.form.note.Owner = store.OwnerAgent
			} else {
				m.form.note.Owner = store.OwnerUser
			}
		}
		return nil
	}
	if key == "up" || key == "down" {
		if d.kind == searchMode {
			m.move(key)
			return nil
		}
		if n := len(d.choices()); n > 0 {
			if d.pick < 0 && key == "up" {
				d.pick = n - 1
			} else {
				d.pick = (d.pick + n + delta(key, 1)) % n
			}
			if d.kind == scopeMode {
				return m.previewSpace()
			}
		}
		return nil
	}
	if d.kind == searchMode && key == "tab" {
		m.modal = modal{}
		return m.key("tab")
	}
	old := d.text
	d.edit(k)
	if old == d.text {
		return nil
	}
	m.message = ""
	d.pick = 0
	if d.kind == scopeMode {
		return m.previewSpace()
	}
	if d.kind == targetMode && strings.TrimSpace(d.text) == "" {
		d.pick = -1
	}
	if d.kind == searchMode {
		m.position = position{query: d.text}
		return m.load(true)
	}
	return nil
}

func (d *modal) edit(k tea.KeyMsg) {
	r := []rune(d.text)
	switch k.String() {
	case "left":
		d.pos = max(0, d.pos-1)
	case "right":
		d.pos = min(len(r), d.pos+1)
	case "home", "ctrl+a":
		d.pos = 0
	case "end", "ctrl+e":
		d.pos = len(r)
	case "ctrl+u":
		d.pos = 0
		d.text = ""
	case "backspace":
		if d.pos > 0 {
			d.text = string(r[:d.pos-1]) + string(r[d.pos:])
			d.pos--
		}
	case "delete":
		if d.pos < len(r) {
			d.text = string(r[:d.pos]) + string(r[d.pos+1:])
		}
	default:
		a := k.Runes
		if k.Type == tea.KeySpace {
			a = []rune{' '}
		}
		// Pasted control characters are text, never keys or confirmation events.
		insert := strings.Map(func(c rune) rune {
			if !unicode.IsPrint(c) {
				return ' '
			}
			return c
		}, string(a))
		if len(d.text)+len(insert) <= 2048 {
			d.text = string(r[:d.pos]) + insert + string(r[d.pos:])
			d.pos += len([]rune(insert))
		}
	}
}

func (m *model) submit() tea.Cmd {
	d := m.modal
	m.message = ""
	switch d.kind {
	case searchMode:
		m.modal = modal{}
		if m.loading {
			m.openAfter = true
		} else if len(m.notes) > 0 {
			m.detail = true
			m.render(false)
		}
	case scopeMode, targetMode, commands:
		choices := d.choices()
		if d.kind == scopeMode && (d.text == "." || d.text == ".." || strings.Contains(d.text, "/")) {
			d.stopScopePreview()
			m.modal = modal{}
			return m.switchScope(store.Options{Home: m.opts.Home, Spaces: []string{d.text}}, "")
		}
		if d.pick < 0 || d.pick >= len(choices) {
			m.message = "请先选择已有空间或命令"
			return nil
		}
		c := choices[d.pick]
		d.stopScopePreview()
		m.modal = modal{}
		if c.key != "" {
			return m.key(c.key)
		}
		if d.kind == targetMode {
			m.form = editForm{target: c.space, create: true}
			m.form.note.Owner = store.OwnerUser
			if m.project.Selector == c.space.Space {
				m.form.project = m.project.Key
			}
			m.modal = modal{kind: newMode}
			return nil
		}
		opts := store.Options{Home: m.opts.Home, Spaces: []string{c.label}}
		if c.space.Space == "default" {
			opts.Spaces = nil
			opts.IncludeDefault = true
		}
		return m.switchScope(opts, c.space.Space)
	case newMode:
		// The explicit target is independent of any in-flight list read.
		// Invalidate that read before suspending the terminal for the editor.
		m.stopRead()
		m.modal = modal{}
		return m.startEditor()
	default:
		return m.confirm(d)
	}
	return nil
}
