package store

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/sanm00/dayKnow/internal/privacy"
)

func TestPrivacyRevisionAndMigration(t *testing.T) {
	s := policyLibrary(t)
	ctx := t.Context()
	const raw = "联系人：dev@example.invalid，周一值班。\n密码是 SecretFixture"
	n, e := s.Propose(ctx, Proposal{Title: "通知", Content: raw})
	must(t, e)
	report := n.Sensitivity
	if n.Status != "draft" || n.ReviewReason != "sensitive" || report == nil || !report.HasSensitive || len(report.Findings) != 2 || report.Revision != n.Revision || report.Findings[0].Start != 4 || report.Findings[0].End != 23 {
		t.Fatal(n, report)
	}
	var data string
	must(t, s.db.QueryRow("SELECT report FROM sensitivity WHERE owner=? AND id=? AND revision=?", n.owner, n.ID, n.Revision).Scan(&data))
	if strings.Contains(data, "example.invalid") || strings.Contains(data, "SecretFixture") {
		t.Fatal("values copied to scan metadata")
	}
	must(t, s.Approve(ctx, n))
	agent := s.AgentView()
	// An old index, including an invalid or forged report, cannot expose the original.
	_, e = s.db.Exec("DELETE FROM agent_docs")
	must(t, e)
	_, e = s.db.Exec("INSERT OR REPLACE INTO agent_index VALUES(?, 'old')", n.owner)
	must(t, e)
	_, e = s.db.Exec("UPDATE sensitivity SET report='{}',rules='old'")
	must(t, e)
	hits, e := agent.Search(ctx, SearchOptions{Query: "SecretFixture"})
	must(t, e)
	if len(hits) != 0 {
		t.Fatal("raw secret searchable by agent")
	}
	hits, e = s.Search(ctx, SearchOptions{Query: "SecretFixture"})
	must(t, e)
	if len(hits) != 1 {
		t.Fatal("local original missing")
	}
	must(t, s.db.QueryRow("SELECT report FROM sensitivity WHERE id=? AND rules=?", n.ID, privacy.Version).Scan(&data))
	var saved privacy.Report
	must(t, json.Unmarshal([]byte(data), &saved))
	if !saved.HasSensitive || saved.Revision != n.Revision {
		t.Fatal(saved)
	}
	read := func() Note { a, e := agent.Get(ctx, n.ID, ""); must(t, e); return a }
	a := read()
	if !a.Redacted || a.Sensitivity != nil || a.Content != "联系人：[EMAIL]，周一值班。\n密码是 [PASSWORD]" {
		t.Fatal(a)
	}
	if _, e = s.ReviseAgent(ctx, n.ID, n.Revision, a.Proposal); !errors.Is(e, ErrRedacted) {
		t.Fatal(e)
	}
	draft, e := s.Revise(ctx, n.ID, n.Revision, Proposal{Content: "调整后\n" + raw}, false)
	must(t, e)
	if !draft.ReviewRequired || draft.Sensitivity.Findings[0].Start != 8 || read().Revision != n.Revision {
		t.Fatal(draft)
	}
	must(t, s.Approve(ctx, draft))
	if read().Revision != draft.Revision {
		t.Fatal("stale agent read")
	}
	next, e := s.Revise(ctx, n.ID, draft.Revision, Proposal{Content: "普通值班公告"}, false)
	must(t, e)
	if next.Sensitivity.HasSensitive || len(next.Sensitivity.Findings) != 0 || read().Redacted {
		t.Fatal(next)
	}
	back, e := s.Rollback(ctx, n.ID, "", next.Revision, n.Revision)
	must(t, e)
	if !back.Sensitivity.HasSensitive || !back.ReviewRequired {
		t.Fatal(back)
	}
}

func TestPrivacyBeforeTruncation(t *testing.T) {
	s := policyLibrary(t)
	ctx := t.Context()
	must(t, s.UpdateConfig(ctx, "review.detect_sensitive", "false"))
	secret := strings.Repeat("MarkerABC", 200)
	n, e := s.Propose(ctx, Proposal{Title: "demo", Content: "demo password=" + secret + "\npublic", Pinned: true, Tags: []string{"tag", "tag@example.invalid"}, Files: []string{"abc@example.invalid"}, Task: "token=MarkerABC", Type: "test@example.invalid"})
	must(t, e)
	if n.Status != "published" || !n.Sensitivity.HasSensitive {
		t.Fatal("detection coupled to approval")
	}
	raw, e := s.Get(ctx, n.ID, "")
	must(t, e)
	if !strings.Contains(raw.Content, secret) || raw.Tags[1] != "tag@example.invalid" {
		t.Fatal("lost local value")
	}
	agent := s.AgentView()
	for _, limit := range []int{70, 1000, 4000} {
		r, e := agent.BuildContext(ctx, ContextOptions{Task: "demo", Budget: limit})
		must(t, e)
		if !r.Redacted || strings.Contains(r.Markdown, "Marker") || !strings.Contains(r.Markdown, "[PASSWORD]") {
			t.Fatal(r)
		}
	}
	for _, chunk := range remoteChunks(raw) {
		if strings.Contains(chunk, "Marker") {
			t.Fatal("raw chunk")
		}
	}
	notes, e := agent.List(ctx, "", false)
	must(t, e)
	b, e := json.Marshal(notes)
	must(t, e)
	if strings.Contains(string(b), "Marker") || strings.Contains(string(b), "example.invalid") || strings.Contains(string(b), "findings") {
		t.Fatal(string(b))
	}
	if len(notes) != 1 || !notes[0].Redacted {
		t.Fatal(notes)
	}
}

func TestPrivacyMetadataIdentity(t *testing.T) {
	s := library(t, t.TempDir(), "fixture")
	ctx := t.Context()
	base := publish(t, s, Proposal{Content: "Anchor", Task: "one@example.invalid", Files: []string{"one@example.invalid", "public.md"}, Tags: []string{"tag1@example.invalid"}})
	publish(t, s, Proposal{Content: "Unrelated", Task: "two@example.invalid", Tags: []string{"tag2@example.invalid"}})
	same := publish(t, s, Proposal{Content: "Related", Task: "one@example.invalid"})
	agent := s.AgentView()
	links, err := agent.Links(ctx, base.ID, "")
	must(t, err)
	if len(links.Related) != 1 || links.Related[0].ID != same.ID || links.Related[0].Task != "[EMAIL]" {
		t.Fatal(links)
	}
	for _, task := range []string{"[EMAIL]", "two@example.invalid", base.Task} {
		hits, err := agent.Search(ctx, SearchOptions{Query: "Anchor", Filter: NoteFilter{Task: task}})
		must(t, err)
		if len(hits) != 0 {
			t.Fatal("matched placeholder", hits)
		}
	}
	for _, files := range [][]string{{"one@example.invalid", "[EMAIL]"}, {"public.md", "[EMAIL]"}} {
		hits, err := agent.Search(ctx, SearchOptions{Query: "Anchor", Filter: NoteFilter{Files: files}})
		must(t, err)
		if (len(hits) == 1) != (files[0] == "public.md") {
			t.Fatal("file alternatives must match a single visible path", files)
		}
	}
	c, err := agent.BuildContext(ctx, ContextOptions{Filter: NoteFilter{Task: base.Task}})
	must(t, err)
	if len(c.Sources) != 0 {
		t.Fatal("hidden metadata was searchable")
	}
	c, err = s.BuildContext(ctx, ContextOptions{Filter: NoteFilter{Task: base.Task}})
	must(t, err)
	if len(c.Sources) != 2 || strings.Contains(c.Markdown, "Unrelated") {
		t.Fatal(c)
	}
}

func TestPrivacyScanRollback(t *testing.T) {
	s := library(t, t.TempDir(), "fixture")
	ctx := t.Context()
	n := publish(t, s, Proposal{Content: "Original"})
	pending, err := s.Revise(ctx, n.ID, n.Revision, Proposal{Content: "password: first"}, false)
	must(t, err)
	_, err = s.Revise(ctx, n.ID, n.Revision, Proposal{Content: "password: conflicting"}, false)
	if !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	var count int
	must(t, s.db.QueryRow("SELECT count(*) FROM sensitivity WHERE id=?", n.ID).Scan(&count))
	if count != 2 {
		t.Fatal("orphaned scan", count)
	}
	_, err = s.db.Exec("DROP TABLE sensitivity")
	must(t, err)
	if _, err = s.Revise(ctx, n.ID, pending.Revision, Proposal{Content: "password: third"}, true); err == nil {
		t.Fatal("accepted unrecorded scan")
	}
	draft, err := s.Draft(ctx, n.ID, "")
	must(t, err)
	if draft.Revision != pending.Revision {
		t.Fatal("overwrote draft")
	}
}

func TestPrivacyLegacyWriter(t *testing.T) {
	s := library(t, t.TempDir(), "fixture")
	ctx := t.Context()
	search := func(q string, want int) {
		t.Helper()
		hits, e := s.AgentView().Search(ctx, SearchOptions{Query: q})
		must(t, e)
		if len(hits) != want {
			t.Fatalf("%s got %d want %d", q, len(hits), want)
		}
		for _, h := range hits {
			if strings.Contains(h.Snippet, "RawMarker") {
				t.Fatal("leaked old content")
			}
		}
	}
	search("warmup", 0)
	// Simulate commits where an old writer updated only the original FTS.
	n := publish(t, s, Proposal{Content: "Inserted password: RawMarker"})
	_, err := s.db.Exec("DELETE FROM agent_docs WHERE id=?", n.ID)
	must(t, err)
	search("Inserted", 1)
	search("RawMarker", 0)
	revised, e := s.Revise(ctx, n.ID, n.Revision, Proposal{Title: "Updated", Content: "Revised password: RawMarker"}, false)
	must(t, e)
	must(t, s.Approve(ctx, revised))
	_, err = s.db.Exec("UPDATE agent_docs SET revision=? WHERE id=?", n.Revision, n.ID)
	must(t, err)
	search("Revised", 1)
	search("Inserted", 0)
	must(t, s.Move(ctx, n.ID, "", revised.Revision, false))
	_, err = s.db.Exec("INSERT INTO agent_docs VALUES(?,?,?,?,?)", indexValues(AgentNote(revised))...)
	must(t, err)
	search("Revised", 0)
	var count int
	must(t, s.db.QueryRow("SELECT count(*) FROM agent_docs").Scan(&count))
	if count != 0 {
		t.Fatal("stale deleted rows")
	}
}

func TestPrivacySpaceAlias(t *testing.T) {
	home := t.TempDir()
	ctx := t.Context()
	admin := library(t, home)
	const raw = "synthetic@example.invalid"
	created, e := admin.ChangeHubSpace(ctx, "create", raw, "", "")
	must(t, e)
	alias := created.Space
	if !isSpaceAlias(alias) || created.Source != "space="+alias {
		t.Fatal(created)
	}
	if _, e = admin.HubView(ctx, raw); e == nil {
		t.Fatal("accepted unlisted selector")
	}
	_, e = admin.ChangeHubSpace(ctx, "create", alias, "", "")
	if !errors.Is(e, ErrInvalid) {
		t.Fatal(e)
	}
	// A literal legacy space with the same name cannot shadow the alias.
	must(t, admin.ChangeSpace(ctx, "create", alias, ""))
	view, e := admin.HubView(ctx, alias)
	must(t, e)
	n := publish(t, view, Proposal{Content: "SpaceFixture"})
	if n.Space != raw || AgentNote(n).Space != alias {
		t.Fatal("incorrect owner")
	}
	archived, e := admin.ChangeHubSpace(ctx, "archive", alias, created.Revision, "")
	must(t, e)
	if _, e = admin.HubView(ctx, alias); e == nil {
		t.Fatal("archived alias visible")
	}
	if _, e = admin.ChangeHubSpace(ctx, "restore", alias, created.Revision, ""); !errors.Is(e, ErrConflict) {
		t.Fatal(e)
	}
	restored, e := admin.ChangeHubSpace(ctx, "restore", alias, archived.Revision, "")
	must(t, e)
	renamed, e := admin.ChangeHubSpace(ctx, "rename", alias, restored.Revision, "public")
	must(t, e)
	if renamed.Previous != alias || renamed.Space != "public" {
		t.Fatal(renamed)
	}
	if _, e = admin.HubView(ctx, alias); e == nil {
		t.Fatal("stale alias rebound")
	}
}
