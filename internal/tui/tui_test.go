package tui

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/sanm00/dayKnow/internal/store"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func fixture(t *testing.T) *model {
	t.Helper()
	t.Chdir(t.TempDir())
	opts := store.Options{Home: t.TempDir(), IncludeDefault: true}
	db, e := store.Open(t.Context(), opts, true)
	must(t, e)
	m := &model{ctx: t.Context(), db: db, opts: opts, plain: true, width: 110, height: 24}
	t.Cleanup(func() { m.stopRead(); m.db.Close() })
	return m
}

func send(m *model, cmd tea.Cmd) {
	for cmd != nil {
		msg := cmd()
		if msg == nil {
			return
		}
		_, cmd = m.Update(msg)
	}
}

func key(k string) tea.KeyMsg {
	special := map[string]tea.KeyType{"esc": tea.KeyEsc, "enter": tea.KeyEnter, "tab": tea.KeyTab, "pgdown": tea.KeyPgDown, "down": tea.KeyDown, "up": tea.KeyUp, "left": tea.KeyLeft, "backspace": tea.KeyBackspace, "ctrl+r": tea.KeyCtrlR, "ctrl+u": tea.KeyCtrlU}
	if t, ok := special[k]; ok {
		return tea.KeyMsg{Type: t}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
}

func press(m *model, keys ...string) {
	for _, k := range keys {
		_, cmd := m.Update(key(k))
		_ = m.View()
		send(m, cmd)
	}
}

func contains(t *testing.T, m *model, s string) {
	t.Helper()
	if !strings.Contains(m.View(), s) {
		t.Fatalf("missing %q in %s", s, m.View())
	}
}

func add(t *testing.T, m *model, body, owner string) store.Note {
	t.Helper()
	n, e := m.db.Propose(m.ctx, store.Proposal{Scope: "global", Content: body, Owner: owner})
	must(t, e)
	return n
}

func TestBrowser(t *testing.T) {
	m := fixture(t)
	must(t, m.db.UpdateConfig(m.ctx, "review.mode", "manual"))
	n := add(t, m, "# DayKnow\n"+strings.Repeat("example\n", 50)+"## NeedleBeacon\nlast", "user")
	must(t, m.db.Approve(m.ctx, n))
	send(m, m.Init())
	for _, w := range []int{120, 52, 115, 80, 32, 79, 124} {
		m.Update(tea.WindowSizeMsg{Width: w, Height: 18})
		v := m.View()
		if !strings.Contains(v, "example") || strings.Contains(v, "\x1b") || lipgloss.Width(v) > w || lipgloss.Height(v) > 18 || strings.Contains(v, " │ ") != (w >= 80) {
			t.Fatal(v)
		}
	}
	press(m, "/", "如何使用daykown")
	if len(m.notes) != 1 || m.effective != "DayKnow" {
		t.Fatal(m.View())
	}
	press(m, "enter", "pgdown")
	if m.offset == 0 {
		t.Fatal("preview did not scroll")
	}
	prev := m.position
	press(m, "t")
	contains(t, m, "/rerank")
	press(m, "t", "p", "esc", "/", "ctrl+u", "else", "esc")
	if m.position != prev {
		t.Fatal("cancel lost position", prev, m.position)
	}
	press(m, "esc", "/", "ctrl+u", "NeedleBeacon", "enter")
	contains(t, m, "NeedleBeacon")
	if m.offset == 0 {
		t.Fatal("did not jump to match")
	}
	press(m, "esc", "p", "default", "enter")
	if m.query != "NeedleBeacon" || !m.opts.IncludeDefault {
		t.Fatal(m.View())
	}
	press(m, "g")
	if len(m.notes) != 1 {
		t.Fatal(m.View())
	}
	press(m, "?", "esc", ":", "i", "enter")
	contains(t, m, "FTS5")
}

func TestOwnerAndStaleQueries(t *testing.T) {
	m := fixture(t)
	a := add(t, m, "# SharedFixture\nBlueReport", "user")
	b := add(t, m, "# SharedFixture\nOtherReport", "agent")
	send(m, m.Init())
	if len(m.notes) != 1 || m.id != a.ID {
		t.Fatal(m.View())
	}
	press(m, "/", "SharedFixture", "enter", "esc", "o")
	if len(m.notes) != 1 || m.id != b.ID {
		t.Fatal(m.View())
	}
	press(m, "o")
	if len(m.notes) != 2 {
		t.Fatal(m.View())
	}
	press(m, "down", "tab", "tab")
	if m.cursor != 1 || m.query != "SharedFixture" {
		t.Fatal(m.View())
	}
	press(m, "/", "ctrl+u")
	_, old := m.Update(key("OtherReport"))
	stale := old()
	_, cmd := m.Update(key("ctrl+u"))
	_, next := m.Update(key("BlueReport"))
	if cmd() != nil {
		t.Fatal("cancelled query ran")
	}
	m.Update(key("enter"))
	send(m, next)
	m.Update(stale)
	if m.id != a.ID || !m.detail || m.query != "BlueReport" {
		t.Fatal(m.View())
	}
	press(m, "esc", "/", "ctrl+u")
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("中间文\nq"), Paste: true})
	press(m, "left", "left", "left", "backspace")
	if m.query != "中文 q" {
		t.Fatal(m.query)
	}
	press(m, "esc")
	if m.query != "BlueReport" {
		t.Fatal(m.View())
	}
}

func TestNewAndEdit(t *testing.T) {
	m := fixture(t)
	must(t, m.db.ChangeSpace(m.ctx, "create", "alpha", ""))
	send(m, m.Init())
	press(m, "n", "enter")
	if m.modal.kind != targetMode {
		t.Fatal("silently chose a target")
	}
	press(m, "esc")
	must(t, m.db.Bind(m.ctx, ".", "alpha"))
	press(m, "n", "enter")
	if m.form.target.Space != "alpha" || m.form.project == "" || m.form.note.Owner != "user" {
		t.Fatal(m.form)
	}
	stale := m.form
	must(t, m.db.Bind(m.ctx, ".", ""))
	if _, e := stale.save(m.ctx, m.db, "# refused"); !errors.Is(e, store.ErrConflict) {
		t.Fatal(e)
	}
	press(m, "esc", "n", "alpha", "enter", "o")
	m.Update(key("enter"))
	send(m, m.finishEdit(edited{body: "# AgentExample\nfirst"}))
	press(m, "p", "alpha", "enter", "o")
	if len(m.notes) != 1 || m.notes[0].Owner != "agent" {
		t.Fatal(m.View())
	}
	original := editForm{note: m.notes[0]}
	m.form = original
	send(m, m.finishEdit(edited{body: "# AgentExample\nupdated"}))
	if m.notes[0].Owner != "agent" || m.notes[0].Revision == original.note.Revision {
		t.Fatal(m.View())
	}
	if _, e := original.save(m.ctx, m.db, "stale"); !errors.Is(e, store.ErrConflict) {
		t.Fatal(e)
	}
	press(m, "h")
	contains(t, m, original.note.Revision)
}

func TestReview(t *testing.T) {
	m := fixture(t)
	n := add(t, m, "# Config\nold line", "agent")
	must(t, m.db.UpdateConfig(m.ctx, "review.mode", "manual"))
	p := n.Proposal
	p.Content = "# Config\nnew line"
	d, e := m.db.Revise(m.ctx, n.ID, n.Revision, p, false)
	must(t, e)
	send(m, m.Init())
	if len(m.notes) != 0 || m.pending != 1 {
		t.Fatal(m.View())
	}
	press(m, "tab", "a")
	if m.modal.kind != "" {
		t.Fatal("approved from list")
	}
	press(m, "enter")
	contains(t, m, "-old line")
	contains(t, m, "+new line")
	press(m, "v")
	contains(t, m, "new line")
	press(m, "a", "wrong", "enter")
	if m.modal.kind != approve {
		t.Fatal("unconfirmed")
	}
	press(m, "esc", "a", "publish", "enter")
	got, e := m.db.Get(m.ctx, n.ID, n.Scope)
	must(t, e)
	if got.Revision != d.Revision || m.pending != 0 {
		t.Fatal(m.View())
	}
	_ = add(t, m, "# Wait\ntest", "user")
	press(m, "ctrl+r", "enter", "r", "需要依据", "enter")
	if m.notes[0].Status != "rejected" || m.pending != 0 {
		t.Fatal(m.View())
	}
	contains(t, m, "已驳回")
}

func TestArchiveConfirm(t *testing.T) {
	m := fixture(t)
	n := add(t, m, "# Lifecycle\ntest", "user")
	send(m, m.Init())
	press(m, "enter", "D", "a", "esc")
	if m.modal.kind != "" || !m.detail {
		t.Fatal(m.View())
	}
	press(m, "a", "yes", "enter", "A", "r", "yes", "enter", "A")
	if m.id != n.ID {
		t.Fatal(m.View())
	}
	press(m, "a", "yes", "enter", "A", "D")
	if m.modal.kind != "" {
		t.Fatal("deletion allowed without details")
	}
	press(m, "enter", "D", n.ID[:8], "enter")
	contains(t, m, "未执行")
	press(m, "esc", "D", n.ID, "enter")
	if len(m.notes) > 0 {
		t.Fatal(m.View())
	}
	if _, e := m.db.PreviewDelete(m.ctx, n.ID); e == nil {
		t.Fatal("still present")
	}
}

func TestSmallTerminalAndRevisionRace(t *testing.T) {
	m := fixture(t)
	n := add(t, m, "# 删除确认\n测试记录", "user")
	send(m, m.Init())
	press(m, "a", "yes", "enter", "A", "enter", "D")
	m.Update(tea.WindowSizeMsg{Width: 42, Height: 7})
	press(m, n.ID, "enter")
	contains(t, m, "PgDn")
	if m.modal.kind != remove {
		t.Fatal("accepted clipped confirmation")
	}
	press(m, "esc")
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	press(m, "D")
	// A concurrent restore invalidates the preview even if the user typed the exact ID.
	must(t, m.db.Move(m.ctx, n.ID, n.Scope, n.Revision, true))
	press(m, n.ID, "enter")
	if _, err := m.db.Get(m.ctx, n.ID, n.Scope); err != nil {
		t.Fatal("removed a restored note", err)
	}
	press(m, "A")
	old := editForm{note: m.notes[0]}
	_, err := old.save(m.ctx, m.db, "# 删除确认\nthird party")
	must(t, err)
	m.form = old
	send(m, m.finishEdit(edited{body: "uncommitted buffer"}))
	contains(t, m, "uncommitted buffer")
	got, err := m.db.Get(m.ctx, n.ID, n.Scope)
	must(t, err)
	if !strings.Contains(got.Content, "third party") {
		t.Fatal("stale revision replaced newer content")
	}
}

func TestWindowAndControlCharacters(t *testing.T) {
	m := fixture(t)
	_ = add(t, m, "# Wide\n"+strings.Repeat("中文测试", 80)+"\x1b[2J", "user")
	send(m, m.Init())
	for _, plain := range []bool{true, false} {
		m.plain = plain
		m.cache = nil
		for _, w := range []int{1, 24, 26, 32, 60, 79, 80, 119, 120, 180} {
			for _, h := range []int{2, 6, 16, 25} {
				m.Update(tea.WindowSizeMsg{Width: w, Height: h})
				for _, k := range []string{"", "p", "esc", "?", "esc"} {
					if k != "" {
						press(m, k)
					}
					v := m.View()
					if lipgloss.Width(v) > w || lipgloss.Height(v) > h || strings.Contains(v, "\x1b[2J") || plain && strings.Contains(v, "\x1b") {
						t.Fatalf("size %dx%d: %q", w, h, v)
					}
				}
			}
		}
	}
}

func TestConcurrentScopeChange(t *testing.T) {
	m := fixture(t)
	for _, s := range []string{"One", "Two", "Three"} {
		add(t, m, "# Test"+s+"\nSynthetic", "user")
	}
	send(m, m.Init())
	press(m, "down", "down", "enter", "tab", "tab")
	if m.cursor != 2 || !m.detail {
		t.Fatal(m.View())
	}
	for range 4 {
		cmd := m.load(false)
		done := make(chan tea.Msg, 1)
		go func() { done <- cmd() }()
		press(m, "g")
		m.Update(<-done)
		if m.loading || len(m.notes) != 3 {
			t.Fatal(m.View())
		}
	}
}

func TestPrivacyAndStateIndicators(t *testing.T) {
	m := fixture(t)
	add(t, m, "# RedactedFixture\npassword = SyntheticExample9", "user")
	send(m, m.Init())
	press(m, "tab", "enter")
	contains(t, m, "敏感")
	contains(t, m, "待人工审批")
	contains(t, m, "sensitive")
	n := store.Note{Issues: []string{"due", "conflict", "superseded", "missing"}}
	for _, s := range []string{"待复核", "冲突", "已替代", "来源缺失", "归属未确认"} {
		if !strings.Contains(metadata(n), s) {
			t.Fatal(metadata(n))
		}
	}
}

func TestRefreshDiscoversNewSpace(t *testing.T) {
	m := fixture(t)
	add(t, m, "# Initial\nFirst", "user")
	press(m, "g", "enter")
	selected := m.id
	root, err := store.Open(m.ctx, store.Options{Home: m.opts.Home, IncludeDefault: true}, false)
	must(t, err)
	defer root.Close()
	must(t, root.ChangeSpace(m.ctx, "create", "later", ""))
	one, err := root.HubView(m.ctx, "later")
	must(t, err)
	_, err = one.Propose(m.ctx, store.Proposal{Scope: "project", Content: "# Later\nSecond"})
	must(t, err)
	press(m, "ctrl+r")
	if m.id != selected || len(m.notes) != 2 || !m.detail {
		t.Fatal(m.View())
	}
}

func TestNewDuringScopeReload(t *testing.T) {
	m := fixture(t)
	add(t, m, "# Visible\nSynthetic", "user")
	send(m, m.Init())
	_, pending := m.Update(key("o"))
	press(m, "n", "default", "enter")
	_, start := m.Update(key("enter"))
	if start == nil || !m.busy || m.loading {
		t.Fatal("lost editor confirmation during reload")
	}
	if pending() != nil {
		t.Fatal("stale reload accepted")
	}
	send(m, m.finishEdit(edited{}))
	if m.busy || m.loading || len(m.notes) != 0 {
		t.Fatal("stale list after cancelling edit", m.View())
	}
}
