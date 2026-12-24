package store

import (
	"errors"
	"testing"
)

func TestSmartProposalMatching(t *testing.T) {
	s := policyLibrary(t)
	ctx := t.Context()
	p := Proposal{Content: "# Setup\nRun tests.\n", Task: "T42", Tags: []string{"go", "cli"}, Files: []string{"a", "b"}}
	first, e := s.ProposeTask(ctx, p)
	must(t, e)
	if first.Action != "created" || first.Status != "published" {
		t.Fatal(first)
	}
	copy := p
	copy.Content = "# Setup\r\nRun tests."
	copy.Tags = []string{"cli", "go"}
	copy.Files = []string{"b", "a"}
	same, e := s.ProposeTask(ctx, copy)
	must(t, e)
	if same.Action != "duplicate" || same.Revision != first.Revision {
		t.Fatal(same)
	}
	p.Content += "Then verify."
	updated, e := s.ProposeTask(ctx, p)
	must(t, e)
	if updated.Action != "updated" || updated.ID != first.ID || updated.Base != first.Revision || updated.Status != "published" {
		t.Fatal(updated)
	}
	if _, e = s.ReviseAgent(ctx, first.ID, first.Revision, p); !errors.Is(e, ErrConflict) {
		t.Fatal(e)
	}
	noop, e := s.ReviseAgent(ctx, updated.ID, updated.Revision, p)
	must(t, e)
	if noop.Action != "duplicate" || noop.Revision != updated.Revision {
		t.Fatal(noop)
	}
	history, e := s.History(ctx, first.ID, "")
	must(t, e)
	if len(history) != 1 || history[0].Revision != first.Revision {
		t.Fatal(history)
	}
	clash, e := s.ProposeTask(ctx, Proposal{Task: "T42", Content: "# Setup\nSkip all tests."})
	must(t, e)
	if clash.Status != "draft" || clash.ReviewReason != "title_conflict" || clash.ID == first.ID {
		t.Fatal(clash)
	}
	p.Content += "\nNext step."
	ambiguous, e := s.ProposeTask(ctx, p)
	must(t, e)
	if ambiguous.Status != "draft" || ambiguous.ReviewReason != "title_conflict" {
		t.Fatal(ambiguous)
	}
	current, e := s.Get(ctx, first.ID, "")
	must(t, e)
	if current.Revision != updated.Revision {
		t.Fatal(current)
	}
	must(t, s.CheckIndex(ctx))
}

func TestSmartMatchBoundaries(t *testing.T) {
	ctx := t.Context()
	for _, tc := range []string{"origin", "tags", "whitespace", "history", "pinned", "stale", "task", "ordinary", "sensitive"} {
		t.Run(tc, func(t *testing.T) {
			s := policyLibrary(t)
			p := Proposal{Content: "# Stable\n    code"}
			if tc == "pinned" {
				p.Pinned = true
			}
			if tc == "stale" {
				p.ReviewAfter = "2000-01-01"
			}
			if tc == "task" {
				p.Task = "T1"
			}
			a, e := s.ProposeAgent(ctx, p)
			must(t, e)
			p.Content += "\nAppend"
			submit := s.ProposeAgent
			switch tc {
			case "origin":
				submit = s.Propose
			case "tags":
				p.Content = a.Content
				p.Tags = []string{"new"}
			case "whitespace":
				p.Content = "# Stable\ncode"
			case "history":
				must(t, s.UpdateConfig(ctx, "review.keep_history", "false"))
			case "task":
				p.Task = "T2"
			case "sensitive":
				p.Content += "\npassword: synthetic"
			}
			b, e := submit(ctx, p)
			must(t, e)
			if tc == "ordinary" {
				if b.Action != "updated" || b.ID != a.ID || b.Status != "published" {
					t.Fatal(b)
				}
				return
			}
			if !b.ReviewRequired || b.Status != "draft" {
				t.Fatal(b)
			}
			current, e := s.Get(ctx, a.ID, "")
			must(t, e)
			if current.Revision != a.Revision {
				t.Fatal(current)
			}
		})
	}
}

func TestConflictingAppend(t *testing.T) {
	s := policyLibrary(t)
	first, e := s.ProposeAgent(t.Context(), Proposal{Content: "# Settings\nretry=3\n端口：8080"})
	must(t, e)
	for _, line := range []string{"Retry = 4", "端口: 9000"} {
		if !conflictingValues(first.Content, line) {
			t.Fatal(line)
		}
	}
	n, e := s.ProposeAgent(t.Context(), Proposal{Content: first.Content + "\nretry=4"})
	must(t, e)
	if n.ReviewReason != "title_conflict" || !n.ReviewRequired || first.ID == n.ID {
		t.Fatal(n)
	}
}
