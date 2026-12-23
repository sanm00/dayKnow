package search

import "testing"

func TestSmartIntent(t *testing.T) {
	for q, want := range map[string]string{
		"how to change my password?": "sensitive", "密码对比": "sensitive",
		"“精确短语”": "literal", "--limit": "literal", "remote.enabled": "literal",
		"how do I compare two tools?": "comparison", "如何安装": "question", "SQLite": "keywords",
	} {
		if got := Intent(q); got != want {
			t.Errorf("Intent(%q)=%q, want %q", q, got, want)
		}
	}
}
func TestSmartConfidence(t *testing.T) {
	if Confidence("Alpha", "alpha", "", nil) != 1 || Confidence("Alpha", "beta", "sample", nil) != 0 {
		t.Fatal("unexpected lexical scores")
	}
	aliases := [][]string{{"alphaword", "betaword"}}
	if v := Confidence("alphaword delta gamma", "", "alphaword betaword", aliases); v >= .85 {
		t.Fatalf("double counted alias: %v", v)
	}
	if v := Confidence("alphaword delta gamma", "", "betaword delta", aliases); v < .85 {
		t.Fatalf("missed independent alias: %v", v)
	}
}
