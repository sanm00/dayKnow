package config

import "testing"

func TestSynonyms(t *testing.T) {
	c := Default()
	for _, v := range []string{`[]`, `[["CI","集成"]]`} {
		if err := c.Set("search.synonyms", v); err != nil {
			t.Fatal(err)
		}
	}
	for _, v := range []string{`null`, `["foo"]`, `[["only"]]`, `[["valid","bad*"]]`, `[["valid","a b"]]`, `[["valid",""],["a","b"]]`} {
		if c.Set("search.synonyms", v) == nil {
			t.Fatal(v)
		}
		if c.Search.Synonyms[0][0] != "CI" {
			t.Fatal("failed update changed settings")
		}
	}
	if _, err := Parse([]byte("version: 1\nsearch:\n  synonyms: [[good, 'bad*']]")); err == nil {
		t.Fatal("invalid settings accepted")
	}
}
