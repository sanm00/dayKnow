package tui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/sanm00/dayKnow/internal/store"
	"strings"
	"testing"
)

func TestBrowser(t *testing.T) {
	ctx := t.Context()
	opts := store.Options{Home: t.TempDir(), IncludeDefault: true}
	db, e := store.Open(ctx, opts, true)
	if e != nil {
		t.Fatal(e)
	}
	if err := db.UpdateConfig(ctx, "review.mode", "manual"); err != nil {
		t.Fatal(err)
	}
	m := &model{ctx: ctx, db: db, opts: opts, plain: true}
	defer func() { m.db.Close() }()
	n, e := db.Propose(ctx, store.Proposal{Scope: "global", Content: "# DayKnow\n" + strings.Repeat("example\n", 50)})
	if e != nil {
		t.Fatal(e)
	}
	if e = db.Approve(ctx, n); e != nil {
		t.Fatal(e)
	}
	m.reload()
	for _, w := range []int{120, 52, 115} {
		m.Update(tea.WindowSizeMsg{Width: w, Height: 18})
		v := m.View()
		if !strings.Contains(v, "example") || strings.Contains(v, "\x1b") || lipgloss.Width(v) > w || lipgloss.Height(v) > 18 || strings.Contains(v, "命名空间") != (w >= 108) {
			t.Fatal(v)
		}
	}
	key := func(k string) { m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}) }
	key("/")
	key("如何使用daykown")
	if len(m.notes) != 1 || m.effective != "DayKnow" {
		t.Fatal(m.View())
	}
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m.Update(tea.KeyMsg{Type: tea.KeyPgDown})
	if m.offset == 0 {
		t.Fatal("preview did not scroll")
	}
	key("t")
	if !strings.Contains(m.View(), "/rerank") {
		t.Fatal(m.View())
	}
	key("t")
	key("s")
	if len(m.notes) != 0 {
		t.Fatal(m.View())
	}
	key("g")
	if len(m.notes) != 1 {
		t.Fatal(m.View())
	}
}
