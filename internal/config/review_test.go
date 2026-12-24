package config

import (
	"testing"

	"gopkg.in/yaml.v3"
)

func TestReviewConfig(t *testing.T) {
	fresh := Default()
	raw, err := yaml.Marshal(fresh)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := Parse(raw)
	if err != nil || cfg.Review.Mode != "smart" || !cfg.Review.KeepHistory || !cfg.Review.DetectConflict || !cfg.Review.DetectSensitive || len(cfg.Review.RequiredTags) != 2 {
		t.Fatal(cfg.Review, err)
	}
	legacy, err := Parse([]byte("version: 1\n"))
	if err != nil || legacy.Review.Mode != "smart" || legacy.Search.Mode != "smart" || legacy.Agent.Retrieval != "smart" {
		t.Fatal(legacy.Review, err)
	}
	explicit, err := Parse([]byte("version: 1\nreview: {mode: manual}\nsearch: {mode: keyword}\nagent: {retrieval: keyword}\n"))
	if err != nil || explicit.Review.Mode != "manual" || explicit.Search.Mode != "keyword" || explicit.Agent.Retrieval != "keyword" {
		t.Fatal(explicit, err)
	}
	for _, mode := range []string{"manual", "smart", "auto"} {
		if err := legacy.Set("review.mode", mode); err != nil || legacy.Values()["review.mode"] != mode {
			t.Fatal(mode, err)
		}
	}
	for _, key := range []string{"review.detect_sensitive", "review.detect_conflict", "review.keep_history"} {
		if err := cfg.Set(key, "false"); err != nil || cfg.Values()[key] != false {
			t.Fatal(key, err)
		}
	}
	for _, invalid := range []string{`[" "]`, `[3]`, `null`, `"invalid"`} {
		if cfg.Set("review.required_tags", invalid) == nil {
			t.Fatal(invalid)
		}
	}
	if cfg.Set("review.mode", "unknown") == nil || cfg.Review.Mode != "smart" {
		t.Fatal(cfg.Review)
	}
	if _, err := Parse([]byte("version: 1\nreview:\n  mode: unknown")); err == nil {
		t.Fatal("invalid mode was accepted")
	}
}

func TestIndexConfig(t *testing.T) {
	c, e := Parse([]byte("version: 1\n"))
	if e != nil || c.Index.Embedding != (Embedding{Mode: "smart", Async: true, Retry: 3}) {
		t.Fatal(c, e)
	}
	for k, v := range map[string]string{"index.embedding.mode": "invalid", "index.embedding.retry": "6", "index.embedding.async": "maybe"} {
		if c.Set(k, v) == nil {
			t.Fatal(k, v)
		}
	}
	for _, mode := range []string{"manual", "auto", "smart"} {
		if c.Set("index.embedding.mode", mode) != nil || c.Values()["index.embedding.mode"] != mode {
			t.Fatal(mode)
		}
	}
}
