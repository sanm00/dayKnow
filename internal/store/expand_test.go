package store

import (
	"testing"
)

func TestExpansionIsolation(t *testing.T) {
	ctx := t.Context()
	home := t.TempDir()
	s := library(t, home, "web")
	target := publish(t, s, Proposal{Content: "Run orchestration", Task: "T1"})
	publish(t, library(t, home, "other"), Proposal{Content: "Orchestration operations", Task: "T1"})
	publish(t, s, Proposal{Content: "Orchestration guide", Task: "T2"})
	draft, e := s.Propose(ctx, Proposal{Content: "编排", Task: "T1"})
	must(t, e)
	opt := SearchOptions{Query: "编排", Filter: NoteFilter{Task: "T1"}}
	check := func(db *Store, want string) {
		t.Helper()
		hits, _, _, err := db.Guided(ctx, opt, true)
		must(t, err)
		if len(hits) != 1 || hits[0].ID != want {
			t.Fatal(hits)
		}
	}
	must(t, s.UpdateConfig(ctx, "search.synonyms", `[["编排","orchestration"]]`))
	reopened := library(t, home, "web")
	check(reopened, target.ID)
	for _, fn := range []func() (int, error){
		func() (int, error) { h, e := s.Strict(ctx, opt); return len(h), e },
		func() (int, error) { h, e := s.Search(ctx, opt); return len(h), e },
		func() (int, error) { r, e := s.Hybrid(ctx, opt, false); return len(r.Items), e },
	} {
		count, e := fn()
		if e != nil || count != 0 {
			t.Fatal("unexpected expansion", count, e)
		}
	}
	r, e := s.BuildContext(ctx, ContextOptions{Task: "编排", Filter: opt.Filter})
	must(t, e)
	if len(r.Sources) != 1 || r.Sources[0].ID != target.ID {
		t.Fatal(r)
	}
	must(t, s.Approve(ctx, draft))
	check(reopened, draft.ID)
}

func TestIdentifierFallback(t *testing.T) {
	s := library(t, t.TempDir(), "code")
	publish(t, s, Proposal{Content: "HTTP status codes"})
	for _, pair := range [][2]string{{"ReadHTTPStatus", "read_http_status"}, {"watch_queue", "watchQueue"}} {
		n := publish(t, s, Proposal{Content: pair[0]})
		h, _, _, e := s.Guided(t.Context(), SearchOptions{Query: pair[1]}, true)
		if e != nil || len(h) != 1 || h[0].ID != n.ID {
			t.Fatal(h, e)
		}
	}
}
