package tui

import (
	"context"
	"fmt"
	"io"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/sanm00/dayKnow/internal/store"
)

type outcome struct {
	message string
	err     error
}

func (m *model) run(label string, fn func() (string, error)) tea.Cmd {
	m.busy = true
	m.message = label
	return func() tea.Msg {
		m.work.Lock()
		defer m.work.Unlock()
		msg, err := fn()
		return outcome{msg, err}
	}
}

func (m *model) index() tea.Cmd {
	db, ctx := m.db, m.ctx
	return m.run("正在更新索引…", func() (string, error) {
		sources, err := db.Sources()
		if err != nil {
			return "", err
		}
		for _, one := range sources {
			if err = one.Index(ctx, "", false); err != nil {
				return "", err
			}
		}
		return "索引已更新", nil
	})
}

func (m *model) noteKey(key string, n store.Note) tea.Cmd {
	switch key {
	case "a":
		if m.section == library {
			m.modal = modal{kind: move}
		}
		if m.section == review && m.detail && n.Status == "draft" {
			m.modal = modal{kind: approve}
		}
	case "r":
		if m.section == archive {
			m.modal = modal{kind: restore}
		}
		if m.section == review && m.detail && n.Status == "draft" {
			m.modal = modal{kind: reject}
		}
	case "D":
		if m.section != archive {
			m.message = "永久删除需先归档 · A 打开归档列表"
			if m.section == library {
				m.message = "先按 a 归档，再按 A 打开归档列表"
			}
			return nil
		}
		if !m.detail {
			m.message = "先按 Enter 打开详情，再按 D 永久删除"
			return nil
		}
		one, err := m.db.Owner(n)
		if err == nil {
			m.deletion, err = one.PreviewDelete(m.ctx, n.ID)
		}
		if err == nil && m.deletion.Revision != n.Revision {
			err = store.ErrConflict
		}
		if err != nil {
			m.message = err.Error()
			return nil
		}
		m.modal = modal{kind: remove}
	case "v":
		if m.section == review && n.Base != "" {
			m.fullDraft = !m.fullDraft
			m.offset = 0
			m.render(false)
		}
	case "h":
		if m.section == library {
			m.history(n)
		}
	case "e":
		if m.section != archive {
			m.form = editForm{note: n, draft: m.section == review}
			return m.startEditor()
		}
	}
	return nil
}

func (m *model) history(n store.Note) {
	one, err := m.db.Owner(n)
	var older []store.Note
	if err == nil {
		older, err = one.History(m.ctx, n.ID, n.Scope)
	}
	if err != nil {
		m.message = err.Error()
		return
	}
	var b strings.Builder
	fmt.Fprintf(&b, "当前版本 · %s\n%s\n", n.Updated, n.Revision)
	for _, rev := range older {
		fmt.Fprintf(&b, "\n%s · %s · %s\n%s\n", rev.Updated, ownerName(rev), rev.Title, rev.Revision)
	}
	if len(older) == 0 {
		b.WriteString("\n暂无历史版本")
	}
	m.info("版本历史 · "+n.Title, b.String())
}

func (m *model) confirm(d modal) tea.Cmd {
	n := m.notes[m.cursor]
	answer := strings.TrimSpace(d.text)
	var expected string
	switch d.kind {
	case move, restore, remove:
		expected = "yes"
	case approve:
		expected = "publish"
	case reject:
		expected = answer
	default:
		return nil
	}
	if answer == "" || answer != expected {
		m.message = "输入不匹配，未执行 · Esc 取消"
		return nil
	}
	one, err := m.db.Owner(n)
	m.modal = modal{}
	if err != nil {
		m.message = err.Error()
		return nil
	}
	ctx, preview := m.ctx, m.deletion
	return m.run("正在处理…", func() (string, error) {
		switch d.kind {
		case move:
			return "已归档 · 按 A 查看归档，可恢复或永久删除 · " + n.Title, one.Move(ctx, n.ID, n.Scope, n.Revision, false)
		case restore:
			return "已恢复 · " + n.Title, one.Move(ctx, n.ID, n.Scope, n.Revision, true)
		case approve:
			return "已批准并发布 · " + n.Title, one.Approve(ctx, n)
		case reject:
			return "已驳回 · " + n.Title, one.Reject(ctx, n, answer)
		case remove:
			return "已永久删除 · " + n.ID, one.DeleteArchived(ctx, preview)
		}
		return "", store.ErrInvalid
	})
}

type editForm struct {
	note          store.Note
	create, draft bool
	target        store.HubSpace
	project       string
}

// Let Bubble Tea release and restore the terminal around the CLI's editor.
// The editor callback manages its own temporary file and terminal streams.
type editCommand struct {
	ctx      context.Context
	editor   editorFunc
	original string
	body     []byte
}

func (c *editCommand) SetStdin(io.Reader) {}

func (c *editCommand) SetStdout(io.Writer) {}

func (c *editCommand) SetStderr(io.Writer) {}

func (c *editCommand) Run() error {
	var err error
	c.body, err = c.editor(c.ctx, c.original)
	return err
}

type edited struct {
	body string
	err  error
}

func (m *model) startEditor() tea.Cmd {
	cmd := &editCommand{ctx: m.ctx, editor: m.editor, original: m.form.note.Content}
	m.busy = true
	m.message = "编辑中…"
	return tea.Exec(cmd, func(err error) tea.Msg { return edited{string(cmd.body), err} })
}

func (m *model) finishEdit(e edited) tea.Cmd {
	m.busy = false
	f := m.form
	m.form = editForm{}
	if e.err != nil {
		m.message = e.err.Error()
		return m.load(false)
	}
	if strings.TrimSpace(e.body) == "" || e.body == f.note.Content {
		m.message = "内容未改变，已取消"
		return m.load(false)
	}
	ctx, db := m.ctx, m.db
	m.editBuffer = e.body
	return m.run("正在保存…", func() (string, error) {
		saved, err := f.save(ctx, db, e.body)
		if err != nil {
			return "", err
		}
		state := "已发布"
		if saved.Status != "published" {
			state = "待人工审批 · " + saved.ReviewReason
		}
		if saved.Status == "rejected" {
			state = "已驳回 · 需修改重提"
		}
		if saved.Action == "duplicate" {
			state = "内容已存在 · " + state
		}
		return fmt.Sprintf("%s · %s · %s · %.8s", state, spaceName(saved), ownerName(saved), saved.ID), nil
	})
}

func (f editForm) save(ctx context.Context, db *store.Store, body string) (store.Note, error) {
	p := f.note.Proposal
	p.Content = body
	if f.create {
		if f.project != "" {
			current, err := db.Project(ctx, ".")
			if err != nil {
				return store.Note{}, err
			}
			if current.Key != f.project {
				return store.Note{}, store.ErrConflict
			}
		}
		one, err := db.CheckedView(ctx, f.target.Space, f.target.Revision, f.project)
		if err != nil {
			return store.Note{}, err
		}
		p.Scope = "project"
		if f.target.Space == "default" {
			p.Scope = "global"
		}
		return one.Propose(ctx, p)
	}
	one, err := db.Owner(f.note)
	if err != nil {
		return store.Note{}, err
	}
	return one.Revise(ctx, f.note.ID, f.note.Revision, p, f.draft)
}
