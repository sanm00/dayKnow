package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSyntheticIsolation(t *testing.T) {
	for _, o := range []options{
		{synthetic: true, size: 100, live: true}, {synthetic: true, size: 100, space: "unavailable"}, {synthetic: true, size: 100, keep: true},
		{synthetic: true, size: 100, manuals: true}, {synthetic: true, size: 100, extended: true}, {synthetic: true, size: 100, cases: "invalid"}, {synthetic: true, size: 101}, {size: 100},
	} {
		if o.validateSynthetic() == nil {
			t.Fatalf("accepted %+v", o)
		}
	}
}

func TestSyntheticRegression(t *testing.T) {
	t.Chdir("../..")
	o := options{synthetic: true, k: 10, size: 100, home: filepath.Join(t.TempDir(), "untouched")}
	r, e := run(t.Context(), o)
	artifact(t, "synthetic", r)
	if e != nil || !r.Passed || r.Dataset != "v7" || r.Notes != 100 || r.Questions != 312 || r.Usage != nil || len(r.Modes) != 2 || r.RebuildMS <= 0 {
		t.Fatal(e, r)
	}
	if _, err := os.Stat(o.home); !os.IsNotExist(err) {
		t.Fatal("v7 touched supplied home", err)
	}
	for name, m := range r.Modes {
		v := m.V7
		if v == nil || m.Valid != 312 || v.Groups["legacy"].Count != 120 || v.NegativeCases != 24 || v.AllocBytesPerQuery == 0 {
			t.Fatal(name, v)
		}
		for _, g := range syntheticGroups {
			if v.Groups[g].Count != 48 {
				t.Fatal(g, v)
			}
		}
	}
	path := filepath.Join(t.TempDir(), "v7.json")
	if err := saveReport(path, r); err != nil {
		t.Fatal(err)
	}
	r.Modes["guided"].V7.FalsePositiveRate += 1.0 / 24
	if r.checkSynthetic() == nil {
		t.Fatal("synthetic false positive limit ignored")
	}
	if err := r.compare(path); err != nil {
		t.Fatal(err)
	}
	if r.checkRegression(true, -1) == nil {
		t.Fatal("false positive regression accepted")
	}
}

func TestDocumentIsolation(t *testing.T) {
	if len(strings.Fields(documentFiles)) != 28 {
		t.Fatal(strings.Fields(documentFiles))
	}
	for _, path := range strings.Fields(documentFiles) {
		if !strings.HasSuffix(path, ".md") {
			t.Fatal(path)
		}
	}
	seen := map[string]bool{}
	for _, set := range []string{documentLabels, verificationLabels} {
		for i, line := range strings.Split(strings.TrimSpace(set), "\n")[1:] {
			fields := strings.Split(line, "\t")
			if len(fields) != 6 {
				t.Fatal(i)
			}
			for _, value := range fields[3:5] {
				if seen[value] {
					t.Fatal("repeated question", value)
				}
				seen[value] = true
			}
		}
	}
}

// CI collects only the public Markdown and synthetic fixtures. Do not write
// real-library or provider reports to this directory.
func artifact(t *testing.T, name string, result any) {
	t.Helper()
	dir := os.Getenv("DK_BENCHMARK_DIR")
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := saveReport(filepath.Join(dir, name+".json"), result); err != nil {
		t.Fatal(err)
	}
}

func TestDocuments(t *testing.T) {
	t.Chdir("../..")
	for _, mode := range []string{"guided", "smart"} {
		for _, tc := range []struct {
			split    string
			pos, neg int
		}{{"dev", 56, 10}, {"accept", 80, 20}, {"verify", 40, 10}} {
			name := mode + "-" + tc.split
			t.Run(name, func(t *testing.T) {
				r, err := documents(mode == "smart").run(t.Context(), tc.split)
				if err != nil {
					t.Fatal(err)
				}
				artifact(t, name, r)
				t.Logf("Top1 %.4f Recall@10 %.4f Section@10 %.4f evidence %.4f false positives %d/%d context %d/%d outbound %d", r.Guided.Top1, r.Guided.Recall10, r.Guided.Section10, r.Context.Coverage, r.Guided.FalsePositives, r.Negative, r.Context.FalsePositives, r.Negative, r.BlockedRequests)
				if !r.Passed || r.Documents != 28 || r.Positive != tc.pos || r.Negative != tc.neg || r.Split != tc.split {
					t.Errorf("document regression: %v, counts %d/%d/%d", r.Failures, r.Documents, r.Positive, r.Negative)
				}
				if mode == "smart" && tc.split == "accept" {
					routes, err := evaluateRouting(t.Context(), r)
					if err != nil {
						t.Fatal(err)
					}
					artifact(t, "routing", routes)
					if !routes.Passed || routes.Questions != 120 || len(routes.Modes) != 6 {
						t.Fatalf("routing regression: %v", routes.Failures)
					}
				}
			})
		}
	}
}

func TestOfflineFlags(t *testing.T) {
	flags := map[string]bool{"documents": true, "mode": true, "output": true}
	if !validOfflineFlags(flags, false, "verify", "smart") {
		t.Fatal("verify rejected")
	}
	for _, key := range []string{"live", "home", "space", "cases", "providers", "synthetic", "routing", "v9", "v8"} {
		flags[key] = true
		if validOfflineFlags(flags, false, "dev", "guided") {
			t.Error("unexpected flag", key)
		}
		delete(flags, key)
	}
	if validOfflineFlags(flags, false, "accept", "unknown") || validOfflineFlags(flags, false, "unknown", "smart") || validOfflineFlags(flags, true, "", "guided") {
		t.Fatal("invalid offline selection")
	}
}
