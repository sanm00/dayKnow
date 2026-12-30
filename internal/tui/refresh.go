package tui

import (
	"context"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/sanm00/dayKnow/internal/store"
)

type changeCheck struct {
	db    *store.Store
	stamp store.BrowserStamp
}

type refreshed struct {
	result
	project store.ProjectBinding
}

// Only one timer or background read is outstanding. The captured view's
// selection and home are immutable, including after a scope switch.
func (m *model) nextCheck() tea.Cmd {
	if m.interval <= 0 {
		return nil
	}
	db := m.db
	return tea.Tick(m.interval, func(time.Time) tea.Msg {
		return changeCheck{db, db.BrowserStamp()}
	})
}

func (m *model) canRefresh() bool {
	return !m.busy && !m.loading && (m.modal.kind == "" || m.modal.kind == searchMode)
}

func (m *model) checkChanges(c changeCheck) tea.Cmd {
	if c.db != m.db || !m.canRefresh() {
		return m.nextCheck()
	}
	if c.stamp.Catalog != m.stamp.Catalog && m.opts.AllSpaces {
		// A new or retired space needs a new selection, just like Ctrl+R.
		cmd := m.key("ctrl+r")
		return tea.Batch(cmd, m.nextCheck())
	}
	if c.stamp.Catalog == m.stamp.Catalog && slices.Equal(c.stamp.Data, m.stamp.Data) {
		return m.nextCheck()
	}

	// Keep the visible list interactive until a complete replacement arrives.
	// Foreground loads and shutdown cancel this read through stopRead.
	ctx, cancel := context.WithCancel(m.ctx)
	m.cancel = cancel
	sec, f, q := m.section, filter(m.owner), strings.TrimSpace(m.query)
	r := refreshed{result: result{seq: m.seq, effective: q, stamp: c.stamp}}
	return func() tea.Msg {
		m.work.Lock()
		defer m.work.Unlock()
		if ctx.Err() == nil {
			r.project, _ = c.db.Project(ctx, ".")
			r.err = r.read(ctx, c.db, sec, f, q, true)
		}
		return r
	}
}

func (m *model) finishRefresh(r refreshed) tea.Cmd {
	if r.seq != m.seq {
		return m.nextCheck()
	}
	if !m.canRefresh() {
		// A confirmation or editor may have opened while the read ran.
		m.stopRead()
		return m.nextCheck()
	}
	const failed = "自动刷新失败 · Ctrl+R 重试 · "
	if r.err != nil {
		m.stopRead()
		m.message = failed + r.err.Error()
		return m.nextCheck()
	}
	if strings.HasPrefix(m.message, failed) {
		m.message = ""
	}
	m.project = r.project
	m.accept(r.result)
	return m.nextCheck()
}
