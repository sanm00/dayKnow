// Package tui provides the interactive local DayKnow browser.
package tui

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/sanm00/dayKnow/internal/store"
)

type section int

const (
	library section = iota
	review
	archive
)

type position struct {
	query, id, location string
	cursor, offset      int
	detail, scrolled    bool
}
type editorFunc func(context.Context, string) ([]byte, error)

type model struct {
	ctx           context.Context
	db            *store.Store
	opts          store.Options
	editor        editorFunc
	plain         bool
	width, height int
	project       store.ProjectBinding
	interval      time.Duration
	stamp         store.BrowserStamp
	section       section
	owner         int
	position
	saved                    [3]position
	before                   position
	notes                    []store.Note
	detailNote               *store.Note
	snippets                 map[string]string
	effective, message       string
	pending                  int
	modal                    modal
	scroll                   int
	work                     sync.Mutex
	cancel                   context.CancelFunc
	seq                      uint64
	loading, openAfter, busy bool
	listMoves                []int
	cache                    map[previewKey][]string
	preview                  []string
	form                     editForm
	deletion                 store.DeletePreview
	fullDraft                bool
	editBuffer               string
}

func Run(ctx context.Context, opts store.Options, noColor bool, editor editorFunc) error {
	db, err := store.Open(ctx, opts, false)
	if err != nil {
		return err
	}
	m := &model{ctx: ctx, db: db, opts: opts, editor: editor, interval: time.Second, width: 80, height: 24,
		plain: noColor || os.Getenv("NO_COLOR") != "" || db.Config.Display.Color == "never"}
	defer func() {
		m.modal.stopScopePreview()
		m.stopRead()
		m.work.Lock()
		defer m.work.Unlock()
		m.db.Close()
	}()
	_, err = tea.NewProgram(m, tea.WithContext(ctx), tea.WithAltScreen()).Run()
	return err
}

func (m *model) Init() tea.Cmd {
	m.stamp = m.db.BrowserStamp()
	return tea.Batch(m.load(false), m.nextCheck())
}

var owners = []string{"我的", "Agent", "全部归属"}

func filter(owner int) store.NoteFilter {
	switch owner {
	case 0:
		return store.NoteFilter{Owner: store.OwnerUser, IncludeUnassigned: true}
	case 1:
		return store.NoteFilter{Owner: store.OwnerAgent}
	default:
		return store.NoteFilter{}
	}
}

type result struct {
	seq       uint64
	notes     []store.Note
	snippets  map[string]string
	effective string
	pending   int
	stamp     store.BrowserStamp
	err       error
}

func (r *result) read(ctx context.Context, db *store.Store, sec section, f store.NoteFilter, query string, refresh bool) error {
	var drafts []store.Note
	var err error
	if refresh || sec == review {
		drafts, err = db.List(ctx, "", true)
		if err != nil {
			return err
		}
		r.pending = 0
		for _, n := range drafts {
			if n.Status == "draft" {
				r.pending++
			}
		}
	}
	switch {
	case sec == review:
		r.notes = drafts
	case sec == archive:
		r.notes, err = db.ArchivedNotes(ctx, "")
	case query == "":
		r.notes, err = db.Browse(ctx)
	default:
		hits, _, effective, e := db.Guided(ctx, store.SearchOptions{Query: query, Filter: f}, db.Config.Search.Typo)
		if e != nil {
			return e
		}
		r.effective = effective
		r.snippets = make(map[string]string)
		for _, h := range hits {
			one, e := db.Owner(h.Note)
			if e != nil {
				return e
			}
			n, e := one.Get(ctx, h.ID, h.Scope)
			if e != nil {
				return e
			}
			if n.Revision != h.Revision {
				return store.ErrConflict
			}
			r.notes = append(r.notes, n)
			r.snippets[n.Revision] = h.Snippet
		}
		return nil
	}
	if err != nil {
		return err
	}
	if sec != review {
		r.notes = f.Select(r.notes)
	}
	if query != "" {
		found := r.notes[:0]
		for _, n := range r.notes {
			if strings.Contains(strings.ToLower(n.Title+" "+n.Content), strings.ToLower(query)) {
				found = append(found, n)
			}
		}
		r.notes = found
	}
	return nil
}

func (m *model) stopRead() {
	if m.cancel != nil {
		m.cancel()
		m.cancel = nil
	}
	m.seq++
	m.loading = false
	m.openAfter = false
	m.listMoves = nil
}

// Snapshot all inputs before dispatch. Old reads never change the current
// selection, even when the terminal is resized or another scope is opened.
func (m *model) load(debounce bool) tea.Cmd {
	m.stopRead()
	ctx, cancel := context.WithCancel(m.ctx)
	m.cancel = cancel
	m.loading = true
	db, sec, f, q := m.db, m.section, filter(m.owner), strings.TrimSpace(m.query)
	r := result{seq: m.seq, effective: q, pending: m.pending}
	if !debounce {
		m.project, _ = db.Project(m.ctx, ".")
		m.cache = nil
	}
	return func() tea.Msg {
		if debounce {
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(110 * time.Millisecond):
			}
		}
		m.work.Lock()
		defer m.work.Unlock()
		if ctx.Err() != nil {
			return nil
		}
		if !debounce {
			r.stamp = db.BrowserStamp()
		}
		r.err = r.read(ctx, db, sec, f, q, !debounce)
		return r
	}
}

func (m *model) accept(r result) {
	if r.seq != m.seq {
		return
	}
	open, moves := m.openAfter, m.listMoves
	m.stopRead()
	m.detailNote = nil
	m.effective, m.pending, m.notes, m.snippets = r.effective, r.pending, r.notes, r.snippets
	if r.err != nil {
		m.message = r.err.Error()
		m.notes = nil
	} else if r.stamp.Data != nil && (!m.opts.AllSpaces || m.stamp.Catalog == r.stamp.Catalog) {
		// A full load already accounted for changes (including our own edits).
		// A new global catalog still needs a new space selection.
		m.stamp = r.stamp
	}
	if len(m.notes) == 0 {
		m.position = position{query: m.query}
		m.preview = nil
		return
	}
	if m.id != "" {
		for i, n := range m.notes {
			if n.ID == m.id && n.Location() == m.location {
				m.cursor = i
				break
			}
		}
	}
	m.cursor = clamp(m.cursor, len(m.notes)-1)
	// Apply each step at the new list's boundaries, then render just once.
	for _, step := range moves {
		m.cursor = clamp(m.cursor+step, len(m.notes)-1)
	}
	n := m.notes[m.cursor]
	same := m.id == n.ID && m.location == n.Location()
	if !same {
		m.offset = 0
		m.fullDraft = false
		m.detail = false
	}
	m.detail = m.detail || open
	m.selectNote(!same)
}

func (m *model) selectNote(jump bool) {
	n := m.notes[m.cursor]
	m.id, m.location = n.ID, n.Location()
	if jump {
		m.scrolled = false
	}
	m.render(jump)
}

func (m *model) change(sec section) tea.Cmd {
	// Remember the selected note, but never re-enter a full-screen reader
	// when returning from another section.
	if m.detail {
		m.detail, m.scrolled, m.offset = false, false, 0
	}
	m.saved[m.section] = m.position
	m.section = sec
	m.position = m.saved[sec]
	m.fullDraft = false
	return m.load(false)
}

func (m *model) switchScope(opts store.Options, selector string) tea.Cmd {
	m.stopRead()
	m.work.Lock()
	defer m.work.Unlock()
	var next *store.Store
	var err error
	if selector != "" {
		next, err = m.db.HubView(m.ctx, selector)
	} else {
		next, err = store.Open(m.ctx, opts, false)
		if err == nil {
			m.db.Close()
		}
	}
	if err != nil {
		m.message = err.Error()
		return m.load(false)
	}
	m.db, m.opts = next, opts
	m.stamp = next.BrowserStamp()
	for i, p := range m.saved {
		m.saved[i] = position{query: p.query}
	}
	m.position = position{query: m.query}
	return m.load(false)
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch k := msg.(type) {
	case changeCheck:
		return m, m.checkChanges(k)
	case refreshed:
		return m, m.finishRefresh(k)
	case tea.WindowSizeMsg:
		m.width, m.height = max(1, k.Width), max(1, k.Height)
		if !m.loading && !m.busy && len(m.notes) > 0 {
			m.render(false)
		}
	case scopePreview:
		if m.modal.kind == scopeMode && k.ctx.Err() == nil {
			m.modal.scopeLines = k.lines
			m.modal.stopScopePreview()
		}
	case result:
		m.accept(k)
	case outcome:
		m.busy = false
		m.message = k.message
		if k.err != nil {
			m.message = k.err.Error()
			if m.editBuffer != "" {
				m.info("提交未确认 · 请复制保留下方内容", m.message+"\n核对原文后再修改，Esc 关闭并丢弃缓冲。\n\n"+m.editBuffer)
				m.message = ""
			}
		}
		m.editBuffer = ""
		m.detail = false
		m.fullDraft = false
		return m, m.load(false)
	case edited:
		return m, m.finishEdit(k)
	case tea.KeyMsg:
		if m.busy {
			return m, nil
		}
		if k.String() == "ctrl+c" {
			return m, tea.Quit
		}
		if (m.height < 6 || m.width < 26) && k.String() != "esc" && k.String() != "q" {
			return m, nil
		}
		if m.modal.kind != "" {
			return m, m.input(k)
		}
		if !k.Paste {
			return m, m.key(k.String())
		}
	}
	return m, nil
}

func (m *model) key(key string) tea.Cmd {
	m.message = ""
	switch key {
	case "q":
		return tea.Quit
	case "esc":
		if m.detail {
			m.detail = false
			m.fullDraft = false
			if len(m.notes) > 0 && !m.loading {
				m.render(false)
			}
			return nil
		}
		if m.query != "" {
			m.position = position{}
			return m.load(false)
		}
		if m.section != library {
			return m.change(library)
		}
	case "/":
		m.before = m.position
		m.detail = false
		m.modal = modal{kind: searchMode, text: m.query, pos: len([]rune(m.query))}
		if len(m.notes) > 0 && !m.loading {
			m.render(false)
		}
	case "tab":
		if m.section == review {
			return m.change(library)
		}
		return m.change(review)
	case "A":
		if m.section == archive {
			return m.change(library)
		}
		return m.change(archive)
	case "o":
		if m.section != review {
			m.owner = (m.owner + 1) % len(owners)
			m.position = position{query: m.query}
			return m.load(false)
		}
	case "p", "n":
		m.picker(key == "n")
		if m.modal.kind == scopeMode {
			return m.previewSpace()
		}
	case "g", "d", "s":
		return m.switchScope(store.Options{Home: m.opts.Home, AllSpaces: key == "g", IncludeDefault: key == "d", IncludePersonal: key == "s"}, "")
	case "ctrl+r":
		if m.opts.AllSpaces {
			// Reload the catalog as well as the notes. The old scope may
			// refer to a project renamed or archived by another client.
			pos, saved := m.position, m.saved
			cmd := m.switchScope(m.opts, "")
			m.position, m.saved = pos, saved
			return cmd
		}
		return m.load(false)
	case "?":
		m.info("快捷键", help)
	case ":":
		m.modal = modal{kind: commands, items: commandsList}
	case "up", "k", "down", "j", "pgup", "pgdown", "home", "end":
		m.move(key)
	case "enter":
		if m.loading {
			m.openAfter = !m.detail
		} else if len(m.notes) > 0 {
			m.detail = !m.detail
			m.render(false)
		}
	default:
		if m.loading {
			return nil
		}
		switch key {
		case "i":
			cfg := m.db.Config
			auth := m.db.AuthStatus()
			m.info("状态", fmt.Sprintf("%s\nAPI Key · %s · auth.json %s\n范围 %s\n审核 %s · 自动向量化 %s\nTUI 本地检索 · 拼写纠正 %t · 高亮 %t\n项目绑定 %s %s", m.db.Diagnostics(m.ctx), auth.Source, auth.File, m.scopeLabel(), cfg.Review.Mode, cfg.Index.Embedding.Mode, cfg.Search.Typo, cfg.Search.Highlight, m.project.Status, m.project.Selector))
		case "t":
			m.usage()
		case "u":
			return m.index()
		default:
			if len(m.notes) > 0 {
				return m.noteKey(key, m.notes[m.cursor])
			}
		}
	}
	return nil
}

func delta(key string, step int) int {
	switch key {
	case "up", "k":
		return -1
	case "down", "j":
		return 1
	case "pgup":
		return -step
	case "pgdown":
		return step
	case "home":
		return -1 << 30
	case "end":
		return 1 << 30
	}
	return 0
}

func (m *model) move(key string) {
	if m.loading {
		// Only buffer list navigation for this read, never actions on notes.
		if !m.detail && !m.openAfter && key != "pgup" && key != "pgdown" {
			m.listMoves = append(m.listMoves, delta(key, 1))
		}
		return
	}
	if len(m.notes) == 0 {
		return
	}
	if m.detail || key == "pgup" || key == "pgdown" {
		m.scrolled = true
		m.offset = clamp(m.offset+delta(key, m.rows()), len(m.preview)-m.rows())
		return
	}
	i := clamp(m.cursor+delta(key, 1), len(m.notes)-1)
	if i != m.cursor {
		m.cursor = i
		m.fullDraft = false
		m.selectNote(true)
	}
}

func clamp(n, limit int) int { return max(0, min(n, limit)) }

func (m *model) scopeLabel() string {
	var labels []string
	if m.opts.AllSpaces {
		labels = append(labels, "全部空间")
	} else if m.opts.IncludeDefault {
		labels = append(labels, "default")
	}
	labels = append(labels, m.opts.Spaces...)
	if m.opts.IncludePersonal {
		labels = append(labels, "私人")
	}
	if len(labels) == 0 {
		return "default"
	}
	return strings.Join(labels, " + ")
}

func (m *model) usage() {
	u, err := m.db.Usage(m.ctx)
	if err != nil {
		m.message = err.Error()
		return
	}
	var b strings.Builder
	for _, path := range []string{"/embeddings", "/rerank"} {
		v := u[path]
		fmt.Fprintf(&b, "%s · 请求 %d · 未报告 %d · token %d\n", path, v.Requests, v.Requests-v.Reported, v.Tokens)
	}
	m.info("全库累计 · 服务报告用量", b.String())
}
