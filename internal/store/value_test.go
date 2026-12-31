package store

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"sync/atomic"
	"testing"
)

func fixtureAssessment() *ValueAssessment {
	return &ValueAssessment{
		Scenario: "Choose the transaction order in the next schema migration",
		Reuse:    "recurring", Gain: "non_obvious", Impact: "decision", Durability: "lasting", Evidence: "verified",
	}
}

func TestValuePrerequisites(t *testing.T) {
	for _, tc := range []struct {
		name          string
		change        func(*ValueAssessment)
		level, reason string
	}{
		{"recurring decision", func(a *ValueAssessment) {}, "high", ""},
		{"saves work", func(a *ValueAssessment) { a.Impact = "saves_work" }, "standard", ""},
		{"isolated data discrepancy", func(a *ValueAssessment) { a.Reuse = "one_off" }, "none", "no_reuse_scenario"},
		{"no clear reuse", func(a *ValueAssessment) { a.Reuse = "uncertain" }, "none", "no_reuse_scenario"},
		{"empty scenario", func(a *ValueAssessment) { a.Scenario = "  "; a.Impact = "serious_risk" }, "none", "no_reuse_scenario"},
		{"simple lookup", func(a *ValueAssessment) { a.Gain = "obvious" }, "low", "easy_to_recover"},
		{"documented procedure", func(a *ValueAssessment) { a.Gain = "documented"; a.Impact = "serious_risk" }, "low", "already_documented"},
		{"no effect", func(a *ValueAssessment) { a.Impact = "none" }, "low", "no_impact"},
		{"temporary", func(a *ValueAssessment) { a.Durability = "temporary"; a.Impact = "serious_risk" }, "none", "temporary"},
		{"unverified", func(a *ValueAssessment) { a.Evidence = "unverified" }, "none", "unverified"},
		{"rare", func(a *ValueAssessment) { a.Reuse = "rare" }, "low", "unlikely_reuse"},
		{"rare serious risk", func(a *ValueAssessment) { a.Reuse = "rare"; a.Impact = "serious_risk"; a.Gain = "obvious" }, "high", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := fixtureAssessment()
			tc.change(a)
			d, err := a.Evaluate()
			must(t, err)
			if d.Level != tc.level || d.SkipReason != tc.reason {
				t.Fatal(d)
			}
		})
	}
}

func TestAssessmentBeforeAutomaticSave(t *testing.T) {
	ctx := t.Context()
	s := policyLibrary(t)
	p := Proposal{Owner: OwnerAgent, Content: "# IsolatedFixture\nPrivate candidate text", Task: "case", Tags: []string{"critical"}}
	for _, mode := range []string{"smart", "auto", "manual"} {
		must(t, s.UpdateConfig(ctx, "review.mode", mode))
		for _, submit := range []func(Proposal) (Note, error){
			func(p Proposal) (Note, error) { return s.ProposeAgent(ctx, p) },
			func(p Proposal) (Note, error) { return s.ProposeTask(ctx, p) },
		} {
			for _, bad := range []*ValueAssessment{nil, {}, {Reuse: "alien"}} {
				p.ValueAssessment = bad
				if _, err := submit(p); !errors.Is(err, ErrInvalid) {
					t.Fatal(mode, err)
				}
			}
			p.ValueAssessment = fixtureAssessment()
			p.ValueAssessment.Reuse = "one_off"
			n, err := submit(p)
			must(t, err)
			if n.Status != "skipped" || n.Action != "skipped" || n.SkipReason != "no_reuse_scenario" || n.ReviewRequired || n.ID != "" || n.Revision != "" || n.NextAction != "none" {
				t.Fatal(n)
			}
			raw, err := json.Marshal(n)
			must(t, err)
			if strings.Contains(string(raw), "IsolatedFixture") || strings.Contains(string(raw), p.ValueAssessment.Scenario) {
				t.Fatal(string(raw))
			}
		}
	}
	for _, draft := range []bool{false, true} {
		notes, err := s.List(ctx, "", draft)
		must(t, err)
		if len(notes) != 0 {
			t.Fatal(notes)
		}
	}
	hits, err := s.Search(ctx, SearchOptions{Query: "IsolatedFixture"})
	must(t, err)
	if len(hits) != 0 {
		t.Fatal(hits)
	}
	must(t, s.UpdateConfig(ctx, "review.mode", "smart"))
	p.ValueAssessment = fixtureAssessment()
	d, err := s.ProposeTask(ctx, p)
	must(t, err)
	if d.ValueLevel != "high" || d.Status != "draft" || d.ReviewReason != "required_tag" {
		t.Fatal(d)
	}
}

func TestValueIdentityAndReviewIsolation(t *testing.T) {
	s := policyLibrary(t)
	ctx := t.Context()
	a := fixtureAssessment()
	p := Proposal{Content: "# MigrationFixture\nFixture runbook", Owner: OwnerAgent, ValueAssessment: a, Task: "T"}
	n, err := s.ProposeTask(ctx, p)
	must(t, err)
	if n.Status != "published" || n.ValueLevel != "high" || n.ValueAssessment != nil {
		t.Fatal(n)
	}
	read, err := os.ReadFile(s.path("notes", n.owner, n.ID))
	must(t, err)
	if strings.Contains(string(read), a.Scenario) || strings.Contains(string(read), "value_assessment") {
		t.Fatal("assessment text persisted")
	}
	a.Impact = "saves_work"
	a.Scenario = "Plan a later migration"
	dupe, err := s.ProposeTask(ctx, p)
	must(t, err)
	if dupe.Action != "duplicate" || dupe.ID != n.ID || dupe.Revision != n.Revision || dupe.ValueLevel != "high" {
		t.Fatal(dupe)
	}
	a.Reuse = "one_off"
	p.Content += "\nUnnecessary local detail"
	skipped, err := s.ProposeTask(ctx, p)
	must(t, err)
	if skipped.Status != "skipped" {
		t.Fatal(skipped)
	}
	same, err := s.Get(ctx, n.ID, "")
	must(t, err)
	if same.Revision != n.Revision || same.ValueLevel != "high" {
		t.Fatal(same)
	}
	p.Owner = OwnerUser
	user, err := s.ProposeAgent(ctx, p)
	must(t, err)
	if user.Status != "published" || user.ValueLevel != "" || user.Owner != OwnerUser || user.ValueAssessment != nil {
		t.Fatal(user)
	}
	p.Owner = OwnerAgent
	p.ValueAssessment = fixtureAssessment()
	p.ValueAssessment.Impact = "saves_work"
	p.ReviewAfter = "2000-01-01"
	p.Content = "# OldFixture\nPrevious procedure"
	old, err := s.ProposeAgent(ctx, p)
	must(t, err)
	brief, err := s.AgentView().BuildContext(ctx, ContextOptions{Task: "OldFixture"})
	must(t, err)
	if len(brief.Sources) != 0 || len(brief.ReferenceCandidates) != 1 || old.ValueLevel != "standard" {
		t.Fatal(brief, old)
	}
	ref := brief.ReferenceCandidates[0].ReviewTarget()
	ref.ReviewID = strings.Repeat("b", 32)
	current, err := s.RecheckAgent(ctx, old.ID, old.Revision, old.Content, Recheck{Reason: "replayed fixture", ReviewAfter: "2099-03-01"})
	must(t, err)
	ref.SubmittedID, ref.SubmittedRevision = current.ID, current.Revision
	status, err := s.CheckReview(ctx, ref)
	must(t, err)
	if status.Status != "confirmed" || current.ValueLevel != "standard" {
		t.Fatal(status, current)
	}
}

func TestSkippedValueNeverEnqueuesEmbedding(t *testing.T) {
	ctx := t.Context()
	var calls atomic.Int32
	s := automaticStore(t, func() int { calls.Add(1); return 200 })
	must(t, s.UpdateConfig(ctx, "review.mode", "auto"))
	must(t, s.UpdateConfig(ctx, "index.embedding.mode", "auto"))
	must(t, s.AuthorizeSpace(ctx, false))
	p := Proposal{Owner: OwnerAgent, Content: "# RecoveryFixture\nPause consumers before restoring", ValueAssessment: fixtureAssessment()}
	p.ValueAssessment.Gain = "documented"
	skip, err := s.ProposeAgent(ctx, p)
	must(t, err)
	s.background.wait.Wait()
	if skip.Status != "skipped" || calls.Load() != 0 {
		t.Fatal(skip, calls.Load())
	}
	p.ValueAssessment.Gain = "non_obvious"
	saved, err := s.ProposeAgent(ctx, p)
	must(t, err)
	s.background.wait.Wait()
	if saved.Status != "published" || calls.Load() != 1 {
		t.Fatal(saved, calls.Load())
	}
}

func TestUnratedNoteReviewRemainsIndependent(t *testing.T) {
	ctx := t.Context()
	s := policyLibrary(t)
	// Existing notes have no stored value or input assessment.
	n, err := s.Propose(ctx, Proposal{Owner: OwnerAgent, Content: "# ExistingFixture\nEarlier result", ReviewAfter: "2000-01-01"})
	must(t, err)
	c, err := s.AgentView().BuildContext(ctx, ContextOptions{Task: "ExistingFixture"})
	must(t, err)
	if len(c.ReferenceCandidates) != 1 || c.ReferenceCandidates[0].ID != n.ID || n.ValueLevel != "" {
		t.Fatal(n, c)
	}
	next, err := s.RecheckAgent(ctx, n.ID, n.Revision, n.Content, Recheck{Reason: "checked synthetic result", ReviewAfter: "2099-01-01"})
	must(t, err)
	if next.Status == "draft" {
		must(t, s.Approve(ctx, next))
	}
	c, err = s.AgentView().BuildContext(ctx, ContextOptions{Task: "ExistingFixture"})
	must(t, err)
	if len(c.ReferenceCandidates) != 0 || len(c.Sources) != 1 || c.Sources[0].Revision != next.Revision || next.ValueLevel != "" {
		t.Fatal(next, c)
	}
}
