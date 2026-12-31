package devflow

import (
	"strings"
	"testing"

	"github.com/sanm00/dayKnow/internal/store"
)

func TestSpaceReferences(t *testing.T) {
	ctx := t.Context()
	home := t.TempDir()
	for _, name := range []string{"api", "web", "hidden"} {
		db, e := store.Open(ctx, store.Options{Home: home, Spaces: []string{name}}, true)
		if e != nil {
			t.Fatal(e)
		}
		if err := db.UpdateConfig(ctx, "review.mode", "manual"); err != nil {
			t.Fatal(err)
		}
		n, e := db.Propose(ctx, store.Proposal{Content: "鉴权 " + name})
		if e != nil {
			t.Fatal(e)
		}
		if e = db.Approve(ctx, n); e != nil {
			t.Fatal(e)
		}
		db.Close()
	}
	r, e := SpaceReferences(ctx, home, []string{"web", "api"}, false, "鉴权", nil)
	if e != nil || !strings.Contains(r.Markdown, "space=web") || !strings.Contains(r.Markdown, "space=api") || strings.Contains(r.Markdown, "hidden") {
		t.Fatal(r, e)
	}
}

func TestReopenApprovedReferences(t *testing.T) {
	ctx := t.Context()
	home := t.TempDir()
	db, e := store.Open(ctx, store.Options{Home: home, Spaces: []string{"api"}}, true)
	if e != nil {
		t.Fatal(e)
	}
	if err := db.UpdateConfig(ctx, "review.mode", "manual"); err != nil {
		t.Fatal(err)
	}
	n, e := db.Propose(ctx, store.Proposal{Content: "# Memory\nSQLite 写锁"})
	if e != nil {
		t.Fatal(e)
	}
	if e = db.Approve(ctx, n); e != nil {
		t.Fatal(e)
	}
	db.Close()
	brief, e := ApprovedReferences(ctx, home, []string{"api"}, "SQLite", nil, true)
	if e != nil || brief.Mode != "keyword" || len(brief.Warnings) != 1 || len(brief.Sources) != 1 || brief.Sources[0].ID != n.ID {
		t.Fatal(brief, e)
	}
}

func TestPolicyReferences(t *testing.T) {
	ctx := t.Context()
	home := t.TempDir()
	spaces := []string{"api"}
	db, err := store.Open(ctx, store.Options{Home: home, Spaces: spaces}, true)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.UpdateConfig(ctx, "review.mode", "manual"); err != nil {
		t.Fatal(err)
	}
	n, err := db.Propose(ctx, store.Proposal{Content: "SQLite transactions"})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Approve(ctx, n); err != nil {
		t.Fatal(err)
	}
	call := func(h, r bool) error {
		brief, e := PolicyReferences(ctx, home, spaces, "SQLite", nil, h, r)
		if e == nil && (brief.Mode != "keyword" || len(brief.Sources) != 1 || brief.Sources[0].ID != n.ID || brief.Sources[0].Revision == "") {
			t.Fatal(brief)
		}
		return e
	}
	if err = call(false, false); err != nil {
		t.Fatal(err)
	}
	if err = db.UpdateConfig(ctx, "agent.retrieval", "rerank"); err != nil {
		t.Fatal(err)
	}
	if call(false, false) == nil || call(true, false) == nil {
		t.Fatal("missing outbound permission")
	}
	if err = call(true, true); err != nil {
		t.Fatal(err)
	}
}

func sampleValue() *store.ValueAssessment {
	return &store.ValueAssessment{Scenario: "Choose the lock order on the next schema migration", Reuse: "recurring", Gain: "non_obvious", Impact: "decision", Durability: "lasting", Evidence: "verified"}
}

func TestTaskMemory(t *testing.T) {
	ctx := t.Context()
	task := TaskMemory{Home: t.TempDir(), Spaces: []string{"web", "api"}, TaskID: "T42", Files: []string{"db.go"}}
	db, e := store.Open(ctx, store.Options{Home: task.Home, Spaces: []string{"web"}}, true)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	if err := db.UpdateConfig(ctx, "review.mode", "manual"); err != nil {
		t.Fatal(err)
	}
	if _, e = task.Finish(ctx, "other", "unauthorized", sampleValue()); e == nil {
		t.Fatal("unexpected destination")
	}
	n, e := task.Finish(ctx, "web", "Use a transaction", sampleValue())
	if e != nil || n.Status != "draft" {
		t.Fatal(n, e)
	}
	retry, e := task.Finish(ctx, "web", n.Content, sampleValue())
	if e != nil || retry.ID != n.ID || retry.Status != "draft" {
		t.Fatal(retry, e)
	}
	if r, e := task.Start(ctx); e != nil || len(r.Sources) != 0 {
		t.Fatal(r, e)
	}
	if e = db.Approve(ctx, n); e != nil {
		t.Fatal(e)
	}
	if r, e := task.Start(ctx); e != nil || len(r.Sources) != 1 || r.Sources[0].ID != n.ID {
		t.Fatal(r, e)
	}
	same, e := task.Finish(ctx, "web", n.Content, sampleValue())
	if e != nil || same.ID != n.ID {
		t.Fatal(same, e)
	}
	task.TaskID = "T43"
	if r, e := task.Start(ctx); e != nil || len(r.Sources) != 0 {
		t.Fatal(r, e)
	}
}

func TestTaskMemoryFinishWithReviews(t *testing.T) {
	ctx := t.Context()
	task := TaskMemory{Home: t.TempDir(), Spaces: []string{"web"}, TaskID: "T42"}
	db, err := store.Open(ctx, store.Options{Home: task.Home, Spaces: task.Spaces}, true)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = db.UpdateConfig(ctx, "review.mode", "auto"); err != nil {
		t.Fatal(err)
	}
	_, err = db.ProposeAgent(ctx, store.Proposal{ValueAssessment: sampleValue(), Owner: store.OwnerAgent, Task: task.TaskID, Content: "# Old query plan", ReviewAfter: "2000-01-01"})
	if err != nil {
		t.Fatal(err)
	}
	start, err := task.Start(ctx)
	if err != nil || len(start.ReferenceCandidates) != 1 {
		t.Fatal(start, err)
	}
	ref := start.ReferenceCandidates[0].ReviewTarget()
	none, statuses, err := task.FinishWithReviews(ctx, []store.ReviewTarget{ref}, "", "", nil)
	if err != nil || none.ID != "" || len(statuses) != 1 || statuses[0].Status != "needs_review" {
		t.Fatal(none, statuses, err)
	}
	if _, err = db.DeferRecheck(ctx, ref, "inconclusive"); err != nil {
		t.Fatal(err)
	}
	other := ref
	other.Source = "space=other"
	saved, statuses, err := task.FinishWithReviews(ctx, []store.ReviewTarget{ref, other}, "web", "# Independent finding", sampleValue())
	if err != nil || saved.ID == "" || len(statuses) != 2 || statuses[0].Status != "deferred" || statuses[1].Status != "unavailable" {
		t.Fatal(saved, statuses, err)
	}
}
