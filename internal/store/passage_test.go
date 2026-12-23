package store

import (
	"strings"
	"testing"
)

func TestGuidedPassage(t *testing.T) {
	ctx := t.Context()
	s := library(t, t.TempDir(), "web")
	n := publish(t, s, Proposal{Task: "web", Content: "## Terminal options\n" + strings.Repeat("Read this first.\n", 80) + "Set NO_COLOR to disable styling.\nUse --no-cache for a clean build."})
	publish(t, s, Proposal{Task: "server", Content: "NO_COLOR\n--no-cache"})
	for _, tc := range []struct {
		query, excerpt string
		strictCount    int
	}{
		{"NO_COLOR 环境变量在哪里设置", "disable styling", 0},
		{"terminal options --no-cache", "clean build", 1},
	} {
		o := SearchOptions{Query: tc.query, Filter: NoteFilter{Task: "web"}}
		h, e := s.Strict(ctx, o)
		if e != nil || len(h) != tc.strictCount {
			t.Fatal("strict", h, e)
		}
		hits, _, _, e := s.Guided(ctx, o, true)
		if e != nil || len(hits) != 1 || hits[0].ID != n.ID || !strings.Contains(hits[0].Snippet, tc.excerpt) {
			t.Fatal(tc.query, hits, e)
		}
	}
	for _, q := range []string{"\"NO_COLOR\" 环境变量", "`NO_COLOR` 环境变量"} {
		h, _, _, e := s.Guided(ctx, SearchOptions{Query: q}, true)
		if e != nil || len(h) > 0 {
			t.Fatal(q, h, e)
		}
	}
}

func TestGuidedUnansweredQuestion(t *testing.T) {
	ctx := t.Context()
	s := library(t, t.TempDir(), "manual")
	body := "# Operations\n## Database backups\nSchedule database backups every day.\n" + strings.Repeat("Check the last run.\n", 12)
	publish(t, s, Proposal{Content: body})
	publish(t, s, Proposal{Content: "Schedule database backups with Nimbus", Task: "secret"})
	_, err := s.Propose(ctx, Proposal{Content: "Schedule database backups with Nimbus", Task: "public"})
	must(t, err)
	q := "How can I schedule database backups with Nimbus"
	opt := SearchOptions{Query: q, Filter: NoteFilter{Task: "public"}}
	publish(t, s, Proposal{Content: body, Task: "public"})
	hits, err := s.Search(ctx, opt)
	if err != nil || len(hits) == 0 {
		t.Fatal("missing keyword control", hits, err)
	}
	guided, _, _, err := s.Guided(ctx, opt, true)
	if err != nil || len(guided) > 0 {
		t.Fatal("unsupported product", guided, err)
	}
	b, err := s.BuildContext(ctx, ContextOptions{Task: q, Filter: opt.Filter})
	if err != nil || len(b.Sources) != 0 || b.Markdown != "" {
		t.Fatal(b, err)
	}
	n := publish(t, s, Proposal{Content: "Schedule database backups with Nimbus", Task: "public"})
	guided, _, _, err = s.Guided(ctx, opt, true)
	if err != nil || len(guided) == 0 || guided[0].ID != n.ID {
		t.Fatal(guided, err)
	}
}

func TestLocalPassageSummary(t *testing.T) {
	body := "## Delivery\n`ship --preview`\n\nDoes not change files.\n## Billing\nOther chapter."
	if got := passageSummary(body, "`ship --preview`"); got != "`ship --preview`\nDoes not change files." {
		t.Fatal(got)
	}
	if got := passageSummary(body, "Does not change files."); got != "Does not change files." {
		t.Fatal(got)
	}
	if got := passageSummary(body, "unknown"); got != "unknown" {
		t.Fatal(got)
	}
}

func TestLocalParagraphBeatsScatteredMatches(t *testing.T) {
	s := library(t, t.TempDir(), "manual")
	n := publish(t, s, Proposal{Content: "# Monitoring\n## Settings\n`alert.delay` sets the notification delay to 60 seconds."})
	publish(t, s, Proposal{Content: "# Glossary\nWhat is the default notification?\n## Alert\n" + strings.Repeat("More information.\n", 32) + "## Delay\nCheck configuration."})
	o := SearchOptions{Query: "What is the default notification alert.delay"}
	h, err := s.Strict(t.Context(), o)
	if err != nil || len(h) != 1 || h[0].ID == n.ID {
		t.Fatal(h, err)
	}
	hits, _, _, err := s.Guided(t.Context(), o, true)
	if err != nil || len(hits) == 0 || hits[0].ID != n.ID || !strings.Contains(hits[0].Snippet, "60 seconds") {
		t.Fatal(hits, err)
	}
}

func TestExampleContextBoundaries(t *testing.T) {
	body := "# Title\n## Health check\nRun this command:\n\n```sh\n# ignore this comment\nprobe --timeout 10\n```\n## Storage\nOther section."
	if got := passageSummary(body, "Run this command:"); !strings.Contains(got, "probe --timeout 10") || strings.Contains(got, "Storage") {
		t.Fatal(got)
	}
	if got := passageSummary(body, "probe --timeout 10"); !strings.HasPrefix(got, "## Health check\n") || strings.Contains(got, "Storage") {
		t.Fatal(got)
	}
	if got := passageSummary(body, "Other section."); got != "Other section." {
		t.Fatal(got)
	}
	if got := passageSummary("Example:\n~~~\n"+strings.Repeat("q", 620)+"\n~~~", "Example:"); got != "Example:" {
		t.Fatal("oversized example")
	}
}

func TestSmartLinkedExample(t *testing.T) {
	ctx := t.Context()
	s := library(t, t.TempDir(), "plots")
	const primary = "Use `RenderChart` to add custom filters to charts."
	const call = "err := plot.RenderChart(rows)"
	n := publish(t, s, Proposal{Content: "# Plots\n```go\n" + call + "\n```\n## Filters\n" + primary})
	const query = "How do I add custom filters to charts"
	get := func(limit int) []Hit {
		t.Helper()
		r, err := s.Smart(ctx, SearchOptions{Query: query, Limit: limit}, SmartPolicy{})
		must(t, err)
		if len(r.Items) == 0 || r.Items[0].Snippet != primary || r.Items[0].ExampleFor != "" || r.Items[0].ID != n.ID || len(r.Items) > limit {
			t.Fatalf("primary: %+v", r.Items)
		}
		return r.Items
	}
	get(1)
	h := get(2)
	if len(h) != 2 || h[1].ExampleFor != "RenderChart" || h[1].ID != n.ID || h[1].Revision != n.Revision || h[1].Snippet != call || h[1].Content != "" {
		t.Fatal(h)
	}
	c, err := s.BuildContext(ctx, ContextOptions{Task: query, Limit: 2, Smart: &SmartPolicy{}})
	must(t, err)
	if len(c.Sources) != 1 || c.Sources[0].ID != n.ID || !strings.Contains(c.Markdown, primary) {
		t.Fatal(c)
	}
	other := publish(t, s, Proposal{Content: "# Plotting notes\nYou may add custom filters to charts."})
	if h := get(2); len(h) != 2 || h[1].ID != other.ID || h[1].ExampleFor != "" {
		t.Fatal("displaced a distinct document", h)
	}
}

func TestProcedureContext(t *testing.T) {
	const procedure = "To publish a chart:\n1. Choose a theme.\n2. Select a folder.\n3. Click Export."
	if got := passageSummary(procedure+"\n## Undo\n1. Delete the file.", "To publish a chart:"); got != procedure {
		t.Fatal(got)
	}
}
