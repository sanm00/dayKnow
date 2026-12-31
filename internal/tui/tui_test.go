package tui

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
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

func TestArticleListHierarchy(t *testing.T) {
	m := fixture(t)
	m.notes = []store.Note{
		{Proposal: store.Proposal{Title: "索引维护", Owner: "user", Scope: "global"}},
		{Proposal: store.Proposal{Title: "索引维护", Owner: "agent"}, Space: "研发团队-Operations-长空间名"},
		{Proposal: store.Proposal{Title: strings.Repeat("长标题", 12)}, Space: "db", Status: "draft"},
	}
	for _, width := range []int{26, 54, 80, 120} {
		m.width = width
		for _, plain := range []bool{true, false} {
			m.plain = plain
			m.cursor = 1
			rows := m.body()
			col := -1
			for i, want := range []string{"我的", "Agent", "未确认"} {
				title, _, _ := strings.Cut(rows[2*i], " │ ")
				meta, _, _ := strings.Cut(rows[2*i+1], " │ ")
				if plain && strings.Contains(title+meta, "\x1b") {
					t.Fatal("unexpected styling in plain mode")
				}
				if !plain && (strings.Contains(title, "\x1b[1;7m") != (i == 1) || !strings.Contains(meta, "\x1b[2m")) {
					t.Fatalf("unexpected title or metadata style: %q %q", title, meta)
				}
				title, meta = ansi.Strip(title), ansi.Strip(meta)
				prefix, owner, ok := strings.Cut(meta, " 归属 ")
				if !ok || strings.TrimSpace(owner) != want || !strings.Contains(prefix, "空间 ") ||
					strings.HasPrefix(title, "› ") != (i == 1) || ansi.StringWidth(title) > m.listWidth() || ansi.StringWidth(meta) > m.listWidth() {
					t.Fatalf("width %d: %q %q", width, title, meta)
				}
				if col >= 0 && col != ansi.StringWidth(prefix) {
					t.Fatalf("misaligned owner at width %d: %q", width, meta)
				}
				col = ansi.StringWidth(prefix)
			}
			if !strings.Contains(rows[1], "空间 default") || !strings.Contains(rows[3], "…") || !strings.Contains(rows[4], "[待审批]") {
				t.Fatalf("missing truncation or status: %q", rows)
			}
		}
	}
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
	contains(t, m, "a 归档")
	contains(t, m, "A 归档与删除")
	press(m, "enter", "D")
	contains(t, m, "先按 a 归档")
	press(m, "a")
	contains(t, m, "归档后按 A")
	press(m, "esc")
	if m.modal.kind != "" || !m.detail {
		t.Fatal(m.View())
	}
	press(m, "a", "yes", "enter", "A", "r", "yes", "enter", "A")
	if m.id != n.ID {
		t.Fatal(m.View())
	}
	press(m, "a", "yes", "enter")
	contains(t, m, "已归档 · 按 A")
	press(m, "A")
	contains(t, m, "Enter 详情 → D 永久删除")
	press(m, "D")
	contains(t, m, "先按 Enter")
	if m.modal.kind != "" {
		t.Fatal("deletion allowed without details")
	}
	press(m, "enter")
	contains(t, m, "D 永久删除")
	press(m, "D")
	for _, hint := range []string{"不可撤销", n.Title, n.ID, "历史", "输入 yes", "Enter 确认", "Esc 取消"} {
		contains(t, m, hint)
	}
	for _, invalid := range []string{"", "y", "YES", n.ID} {
		press(m, "ctrl+u", invalid, "enter")
		contains(t, m, "未执行")
	}
	press(m, "ctrl+u", "yes", "esc")
	if m.modal.kind != "" || !m.detail || m.id != n.ID {
		t.Fatal(m.View())
	}
	press(m, "D", "yes", "enter")
	contains(t, m, "已永久删除")
	if len(m.notes) > 0 {
		t.Fatal(m.View())
	}
	if _, e := m.db.PreviewDelete(m.ctx, n.ID); e == nil {
		t.Fatal("still present")
	}
}

func TestArchiveHintsNarrow(t *testing.T) {
	m := fixture(t)
	add(t, m, "# 窄屏\n测试记录", "user")
	send(m, m.Init())
	m.Update(tea.WindowSizeMsg{Width: 26, Height: 24})
	contains(t, m, "a 归档")
	contains(t, m, "A 归档与删除")
	press(m, "a", "yes", "enter", "A")
	contains(t, m, "Enter 详情 → D 永久删除")
	press(m, "enter")
	contains(t, m, "D 永久删除")
	press(m, "D")
	contains(t, m, "输入 yes")
	contains(t, m, "Esc 取消")
}

func TestSmallTerminalAndRevisionRace(t *testing.T) {
	m := fixture(t)
	n := add(t, m, "# 删除确认\n测试记录", "user")
	send(m, m.Init())
	press(m, "a", "yes", "enter", "A", "enter", "D")
	m.Update(tea.WindowSizeMsg{Width: 42, Height: 7})
	press(m, "yes", "enter")
	contains(t, m, "PgDn")
	if m.modal.kind != remove {
		t.Fatal("accepted clipped confirmation")
	}
	press(m, "esc")
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	press(m, "D")
	// A concurrent restore invalidates the preview even after confirmation.
	must(t, m.db.Move(m.ctx, n.ID, n.Scope, n.Revision, true))
	press(m, "yes", "enter")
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
	if m.cursor != 2 || m.detail {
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

func checkSelection(t *testing.T, m *model, index int) {
	t.Helper()
	if m.loading || m.detail || m.modal.kind != "" || index >= len(m.notes) || m.cursor != index {
		t.Fatalf("expected list selection %d, got %d\n%s", index, m.cursor, m.View())
	}
	n := m.notes[index]
	left, right := "", ""
	for _, row := range m.body() {
		list, preview, _ := strings.Cut(row, " │ ")
		left += list + "\n"
		right += preview + "\n"
	}
	if n.ID != m.id || !strings.Contains(left, "› "+n.Title) || !strings.Contains(right, "body-"+n.Title) {
		t.Fatalf("selection and preview disagree\n%s", m.View())
	}
}

func TestListNavigationDuringLoad(t *testing.T) {
	m := fixture(t)
	for _, owner := range []string{"user", "agent"} {
		for _, title := range []string{"One", "Two", "Three"} {
			name := owner + title
			add(t, m, "# "+name+"\nbody-"+name+" NavigationFixture", owner)
		}
	}
	// Send keys before the read runs. The first up must clamp at zero.
	cmd := m.Init()
	press(m, "up", "down", "down", "up")
	send(m, cmd)
	checkSelection(t, m, 1)
	press(m, "enter")
	_, cmd = m.Update(key("o"))
	press(m, "down")
	send(m, cmd)
	checkSelection(t, m, 1)
	if m.notes[m.cursor].Owner != "agent" {
		t.Fatal(m.View())
	}
	press(m, "up")
	checkSelection(t, m, 0)

	// A second switch supersedes both the first result and its pending keys.
	_, old := m.Update(key("g"))
	press(m, "down", "down")
	stale := old()
	press(m, "p", "default")
	_, cmd = m.Update(key("enter"))
	press(m, "j")
	m.Update(stale)
	send(m, cmd)
	checkSelection(t, m, 1)
	press(m, "down")
	checkSelection(t, m, 2)

	press(m, "/")
	_, cmd = m.Update(key("NavigationFixture"))
	press(m, "down", "enter")
	send(m, cmd)
	if !m.detail || m.cursor != 1 {
		t.Fatal(m.View())
	}
	press(m, "esc")
	checkSelection(t, m, 1)
}

func TestSectionChangeReturnsToList(t *testing.T) {
	m := fixture(t)
	for _, title := range []string{"First", "Second", "ArchiveOne", "ArchiveTwo"} {
		n := add(t, m, "# "+title+"\nbody-"+title, "user")
		if strings.HasPrefix(title, "Archive") {
			must(t, m.db.Move(m.ctx, n.ID, n.Scope, n.Revision, false))
		}
	}
	must(t, m.db.UpdateConfig(m.ctx, "review.mode", "manual"))
	for _, title := range []string{"DraftOne", "DraftTwo"} {
		add(t, m, "# "+title+"\nbody-"+title, "user")
	}
	send(m, m.Init())
	for _, toggle := range []string{"tab", "A"} {
		press(m, "down", "enter")
		_, cmd := m.Update(key(toggle))
		press(m, "down")
		send(m, cmd)
		checkSelection(t, m, 1)
		press(m, "enter", toggle)
		checkSelection(t, m, 1)
		press(m, "up")
		checkSelection(t, m, 0)
		press(m, toggle, "up")
		checkSelection(t, m, 0)
		press(m, "esc")
		checkSelection(t, m, 0)
	}
}

func TestSpacePreviewAndImmediateSelection(t *testing.T) {
	m := fixture(t)
	add(t, m, "# Original\nbody-Original", "user")
	must(t, m.db.ChangeSpace(m.ctx, "create", "demo", ""))
	view, err := m.db.HubView(m.ctx, "demo")
	must(t, err)
	for _, title := range []string{"Alpha", "Bravo", "Charlie"} {
		_, err := view.Propose(m.ctx, store.Proposal{
			Scope: "project", Owner: "user", Content: "# " + title + "\nbody-" + title,
		})
		must(t, err)
	}
	send(m, m.Init())
	press(m, "p")
	contains(t, m, "预览 · default · 1 篇")
	_, cmd := m.Update(key("up"))
	stale := cmd()
	press(m, "down")
	m.Update(stale)
	contains(t, m, "预览 · default · 1 篇")
	press(m, "up")
	contains(t, m, "预览 · demo · 3 篇")
	contains(t, m, "Alpha")
	m.Update(tea.WindowSizeMsg{Width: 52, Height: 18})
	contains(t, m, "Bravo")
	press(m, "esc")
	contains(t, m, "body-Original")
	m.Update(tea.WindowSizeMsg{Width: 90, Height: 18})
	press(m, "p")
	_, pending := m.Update(key("up"))
	_, selectSpace := m.Update(key("enter"))
	press(m, "down")
	send(m, pending)
	send(m, selectSpace)
	checkSelection(t, m, 1)
	press(m, "up")
	checkSelection(t, m, 0)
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

func TestExplainUnverifiedEvidence(t *testing.T) {
	m := fixture(t)
	n := add(t, m, "# Example\nCheck me", "agent")
	n.Issues = []string{"unknown"}
	n.EvidenceReason = "repository_unavailable"
	m.notes = []store.Note{n}
	m.detail = true
	m.render(false)
	contains(t, m, "仓库未定位")
	contains(t, m, "dk space repo remember")
	for _, reason := range []string{"commit_unavailable", "head_unavailable", "baseline_file_unavailable", "invalid_commit", "invalid_file_path", "metadata_error", "conflict_check_failed"} {
		label, hint := evidenceHint(reason)
		if label == "" || hint == "" {
			t.Error(reason)
		}
	}
}

func TestVersionedLibraryDefersCheckout(t *testing.T) {
	t.Chdir(t.TempDir())
	opts := store.Options{Home: t.TempDir(), Spaces: []string{"versions"}}
	db, err := store.Open(t.Context(), opts, true)
	must(t, err)
	defer db.Close()
	_, err = db.Propose(t.Context(), store.Proposal{Content: "# GitFixture\nBody", Commit: "123456789abcdef", Files: []string{"file"}})
	must(t, err)
	m := &model{ctx: t.Context(), db: db, opts: opts, plain: true, width: 110, height: 24}
	defer m.stopRead()
	send(m, m.Init())
	contains(t, m, "Git 123456789")
	if strings.Contains(m.View(), "仓库未定位") || strings.Contains(m.View(), "有效性未知") {
		t.Fatal(m.View())
	}
	press(m, "enter")
	contains(t, m, "知识有效")
	contains(t, m, "适用性未知")
	contains(t, m, "仓库未定位")
	press(m, "esc")
	if strings.Contains(m.View(), "仓库未定位") {
		t.Fatal(m.View())
	}
}

func TestCredentialDiagnostics(t *testing.T) {
	m := fixture(t)
	send(m, m.Init())
	cfg := m.db.Config.Remote
	t.Setenv(cfg.KeyEnv, "")
	must(t, m.db.SaveKey(m.ctx, "synthetic-hidden-file"))
	for _, test := range []struct{ override, want string }{
		{"", "file · auth.json ready"},
		{"synthetic-hidden-env", "environment · auth.json ready"},
	} {
		t.Setenv(cfg.KeyEnv, test.override)
		press(m, "i")
		if strings.Contains(m.View(), "synthetic-hidden") || !strings.Contains(m.View(), test.want) {
			t.Fatal("credential diagnostic missing or disclosed a key")
		}
		press(m, "esc")
	}
}
