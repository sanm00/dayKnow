package config

import (
	"bytes"
	"fmt"
	"gopkg.in/yaml.v3"
)

type Remote struct {
	Enabled   bool
	BaseURL   string `yaml:"base_url"`
	KeyEnv    string `yaml:"api_key_env"`
	Embedding string
	Rerank    string
	Timeout   int `yaml:"timeout_seconds"`
}
type Smart struct {
	ConfidenceThreshold float64 `yaml:"confidence_threshold"`
	MinimumSimilarity   float64 `yaml:"minimum_similarity"`
	AutoRerank          bool    `yaml:"auto_rerank"`
}
type Search struct {
	Smart           Smart
	Synonyms        [][]string `yaml:"synonyms,omitempty"`
	Mode            string
	Typo, Highlight bool
	SnippetLength   int `yaml:"snippet_length"`
	Candidates      int `yaml:"rerank_candidates"`
}
type Display struct {
	Language, Color string
	ShortID         bool `yaml:"short_id"`
	Markdown        bool
}
type Agent struct {
	Tokens    int
	Retrieval string `yaml:"retrieval"`
}
type Review struct {
	Mode            string   `yaml:"mode"`
	DetectSensitive bool     `yaml:"detect_sensitive"`
	DetectConflict  bool     `yaml:"detect_conflict"`
	RequiredTags    []string `yaml:"required_tags"`
	KeepHistory     bool     `yaml:"keep_history"`
}
type Embedding struct {
	Mode  string
	Async bool
	Retry int
}
type Index struct{ Embedding Embedding }
type Config struct {
	Index   Index
	Review  Review
	Search  Search
	Display Display
	Agent   Agent
	Version int
	Limit   int
	Budget  int
	Remote  Remote
}

func Default() Config {
	return Config{
		Index:   Index{Embedding: Embedding{Mode: "smart", Async: true, Retry: 3}},
		Review:  Review{Mode: "smart", DetectSensitive: true, DetectConflict: true, RequiredTags: []string{"review-required", "critical"}, KeepHistory: true},
		Search:  Search{Smart: Smart{ConfidenceThreshold: .85, MinimumSimilarity: .4, AutoRerank: true}, Mode: "smart", Typo: true, Highlight: true, SnippetLength: 240, Candidates: 20},
		Display: Display{"zh", "auto", true, true},
		Agent:   Agent{Tokens: 2000, Retrieval: "smart"}, Version: 1, Limit: 10, Budget: 1500, Remote: Remote{false, "https://api.moark.com/v1", "MOARK_API_KEY", "Qwen3-Embedding-4B", "Qwen3-Reranker-4B", 5}}
}
func Parse(b []byte) (Config, error) {
	c := Default()
	c.Version = 0
	d := yaml.NewDecoder(bytes.NewReader(b))
	d.KnownFields(true)
	if e := d.Decode(&c); e != nil {
		return c, e
	}
	if !c.Agent.Valid() {
		return c, fmt.Errorf("agent.retrieval must be keyword, hybrid, rerank or smart")
	}
	if c.Version != 1 || c.Limit < 1 || c.Budget < 1 || c.Remote.Timeout < 1 {
		return c, fmt.Errorf("invalid config.yaml version, limit, budget or timeout_seconds")
	}
	if err := c.Review.validate(); err != nil {
		return c, err
	}
	return c, c.validateDisplaySearch()
}
