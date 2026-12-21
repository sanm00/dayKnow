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
type Config struct {
	Version int
	Limit   int
	Budget  int
	Remote  Remote
}

func Default() Config {
	return Config{1, 10, 1500, Remote{false, "https://api.moark.com/v1", "MOARK_API_KEY", "Qwen3-Embedding-4B", "Qwen3-Reranker-4B", 5}}
}
func Parse(b []byte) (Config, error) {
	c := Default()
	c.Version = 0
	d := yaml.NewDecoder(bytes.NewReader(b))
	d.KnownFields(true)
	if e := d.Decode(&c); e != nil {
		return c, e
	}
	if c.Version != 1 || c.Limit < 1 || c.Budget < 1 || c.Remote.Timeout < 1 {
		return c, fmt.Errorf("invalid config.yaml version, limit, budget or timeout_seconds")
	}
	return c, nil
}
