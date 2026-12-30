package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/sanm00/dayKnow/internal/store"
)

func externalWriter(t *testing.T, m *model) *store.Store {
	t.Helper()
	db, err := store.Open(m.ctx, m.opts, false)
	must(t, err)
	t.Cleanup(func() { db.Close() })
	return db
}

// Drive the same message as the timer without sleeping in unit tests.
func checkNow(m *model) tea.Cmd {
	_, cmd := m.Update(changeCheck{db: m.db, stamp: m.db.BrowserStamp()})
	return cmd
}

func TestExternalEditWhileReading(t *testing.T) {
	m := fixture(t)
	must(t, m.db.UpdateConfig(m.ctx, "review.mode", "auto"))
	db := externalWriter(t, m)
	n := add(t, m, "# LiveExample\n"+strings.Repeat("old line\n", 90), "agent")
	send(m, m.Init())
	press(m, "o", "/", "LiveExample", "enter", "pgdown")
	pos := m.position
	if pos.id != n.ID || !pos.detail || pos.offset == 0 {
		t.Fatal(pos)
	}
	if checkNow(m) != nil {
		t.Fatal("idle check triggered a list read")
	}
	p := n.Proposal
	p.Content = "# LiveExample\n" + strings.Repeat("new line\n", 90)
	updated, err := db.ReviseAgent(m.ctx, n.ID, n.Revision, p)
	must(t, err)
	cmd := checkNow(m)
	if cmd == nil || m.loading || m.busy {
		t.Fatal("external update should load in the background")
	}
	contains(t, m, "old line")
	send(m, cmd)
	if m.position != pos || m.notes[m.cursor].Revision != updated.Revision {
		t.Fatal(m.position, pos, m.View())
	}
	contains(t, m, "new line")
	if checkNow(m) != nil {
		t.Fatal("change processed twice")
	}
	must(t, db.Move(m.ctx, n.ID, "", updated.Revision, false))
	send(m, checkNow(m))
	if len(m.notes) != 0 || len(m.preview) != 0 || m.detail || m.query != pos.query {
		t.Fatal(m.View())
	}
	press(m, "esc", "A")
	contains(t, m, "LiveExample")
	must(t, db.Move(m.ctx, n.ID, "", updated.Revision, true))
	send(m, checkNow(m))
	if len(m.notes) != 0 {
		t.Fatal(m.View())
	}
}

func TestExternalDraftAndConfirmation(t *testing.T) {
	m := fixture(t)
	must(t, m.db.UpdateConfig(m.ctx, "review.mode", "manual"))
	db := externalWriter(t, m)
	send(m, m.Init())
	draft, err := db.Propose(m.ctx, store.Proposal{Content: "# SharedDraft", Scope: "global", Owner: "agent"})
	must(t, err)
	send(m, checkNow(m))
	if m.pending != 1 || len(m.notes) != 0 {
		t.Fatal(m.View())
	}
	press(m, "tab", "enter")
	must(t, db.Approve(m.ctx, draft))
	cmd := checkNow(m)
	if cmd == nil {
		t.Fatal("approval not detected")
	}
	press(m, "a", "pub")
	send(m, cmd)
	if m.id != draft.ID || m.modal.kind != approve || m.modal.text != "pub" || checkNow(m) != nil {
		t.Fatal("confirmation changed under user", m.View())
	}
	press(m, "esc")
	send(m, checkNow(m))
	if m.pending != 0 || len(m.notes) != 0 || m.detail {
		t.Fatal(m.View())
	}
}

func TestExternalChangesRespectScopeAndNavigation(t *testing.T) {
	m := fixture(t)
	db := externalWriter(t, m)
	add(t, m, "# Original", "user")
	send(m, m.Init())
	press(m, "g", "enter")
	orig := m.id
	must(t, db.ChangeSpace(m.ctx, "create", "second", ""))
	view, err := db.HubView(m.ctx, "second")
	must(t, err)
	_, err = view.Propose(m.ctx, store.Proposal{Content: "# Later", Scope: "project"})
	must(t, err)
	send(m, checkNow(m))
	if !m.detail || m.id != orig || len(m.notes) != 2 {
		t.Fatal(m.View())
	}
	_, err = view.Propose(m.ctx, store.Proposal{Content: "# Another", Scope: "project"})
	must(t, err)
	cmd := checkNow(m)
	if cmd == nil {
		t.Fatal("missing change")
	}
	late := cmd()
	press(m, "d")
	m.Update(late)
	if len(m.notes) != 1 || m.id != orig || !m.opts.IncludeDefault {
		t.Fatal(m.View())
	}
	_, err = view.Propose(m.ctx, store.Proposal{Content: "# Outside", Scope: "project"})
	must(t, err)
	if checkNow(m) != nil {
		t.Fatal("unrelated space triggered read")
	}
}

func TestExternalChangesKeepSearchInput(t *testing.T) {
	m := fixture(t)
	db := externalWriter(t, m)
	send(m, m.Init())
	press(m, "/", "OnlyMatch", "left")
	_, err := db.Propose(m.ctx, store.Proposal{Content: "# OnlyMatch", Scope: "global"})
	must(t, err)
	send(m, checkNow(m))
	if m.modal.kind != searchMode || m.modal.text != "OnlyMatch" || m.modal.pos != 8 || len(m.notes) != 1 {
		t.Fatal(m.View())
	}
	_, err = db.Propose(m.ctx, store.Proposal{Content: "# OnlyMatch second", Scope: "global"})
	must(t, err)
	cmd := checkNow(m)
	if cmd == nil {
		t.Fatal("new note not detected")
	}
	press(m, "ctrl+u", "NoResults")
	send(m, cmd)
	if m.query != "NoResults" || len(m.notes) != 0 {
		t.Fatal(m.View())
	}
}
