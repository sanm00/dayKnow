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
type Search struct {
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
type Config struct {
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
		Search:  Search{"keyword", true, true, 240, 20},
		Display: Display{"zh", "auto", true, true},
		Agent:   Agent{Tokens: 2000, Retrieval: "keyword"}, Version: 1, Limit: 10, Budget: 1500, Remote: Remote{false, "https://api.moark.com/v1", "MOARK_API_KEY", "Qwen3-Embedding-4B", "Qwen3-Reranker-4B", 5}}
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
		return c, fmt.Errorf("agent.retrieval must be keyword, hybrid or rerank")
	}
	if c.Version != 1 || c.Limit < 1 || c.Budget < 1 || c.Remote.Timeout < 1 {
		return c, fmt.Errorf("invalid config.yaml version, limit, budget or timeout_seconds")
	}
	return c, c.validateDisplaySearch()
}
