package main

import (
	"os"
	"strings"
	"testing"
)

// Offline cross-project check against the pinned Cobra module.
// Keep the original ambiguous markers available for comparison.
func TestCobraMarkdown(t *testing.T) {
	dir := os.Getenv("DK_COBRA_DOCS")
	if dir == "" {
		t.Skip("set DK_COBRA_DOCS to the Cobra module directory")
	}
	const folder = "testdata/"
	files, err := os.ReadFile(folder + "cobra-files.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, set := range []string{"original", "unique"} {
		t.Run(set, func(t *testing.T) {
			raw, err := os.ReadFile(folder + "cobra-" + set + ".tsv")
			if err != nil {
				t.Fatal(err)
			}
			t.Chdir(dir)
			s := documents(true)
			s.files, s.labels, s.dev, s.accept = string(files), string(raw), 0, 26
			r, err := s.run(t.Context(), "accept")
			if err != nil {
				t.Fatal(err)
			}
			artifact(t, "cobra-"+set, r)
			if r.Documents != 17 || r.Positive != 20 || r.Negative != 6 {
				t.Fatal("unexpected corpus or case count")
			}
			for _, row := range strings.Split(strings.TrimSpace(s.labels), "\n")[1:] {
				target := strings.Split(row, "\t")[5]
				if target == "-" {
					continue
				}
				path, marker, _ := strings.Cut(target, ":")
				body, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				count := 0
				for _, part := range sections(string(body)) {
					if strings.Contains(part, marker) {
						count++
					}
				}
				if count != 1 {
					t.Logf("%s contains %q in %d sections", path, marker, count)
					if set == "unique" {
						t.Fail()
					}
				}
			}
			t.Logf("corpus %s labels %s Smart %+v evidence %.3f context false positives %d outbound %d", r.CorpusSHA256, r.LabelsSHA256, r.Guided, r.Context.Coverage, r.Context.FalsePositives, r.BlockedRequests)
			if !r.Passed {
				t.Errorf("Cobra %s: %v", set, r.Failures)
			}
		})
	}
}
