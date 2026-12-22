package config

import (
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

func (a Agent) Valid() bool {
	return a.Retrieval == "keyword" || a.Retrieval == "hybrid" || a.Retrieval == "rerank"
}
func (a Agent) Modes() (hybrid, rerank bool) {
	return a.Retrieval == "hybrid" || a.Retrieval == "rerank", a.Retrieval == "rerank"
}
func (c Config) Values() map[string]any {
	r := c.Remote
	return map[string]any{"agent.retrieval": c.Agent.Retrieval, "version": c.Version, "limit": c.Limit, "budget": c.Budget, "remote.enabled": r.Enabled, "remote.base_url": r.BaseURL, "remote.api_key_env": r.KeyEnv, "remote.embedding": r.Embedding, "remote.rerank": r.Rerank, "remote.timeout_seconds": r.Timeout}
}

func (c Config) Validate() error {
	if !c.Agent.Valid() {
		return errors.New("agent.retrieval must be keyword, hybrid or rerank")
	}
	r := c.Remote
	if c.Limit < 1 || c.Limit > 10000 || c.Budget < 1 || r.Timeout < 1 || r.Timeout > 86400 {
		return errors.New("limit 1..10000, budget > 0, timeout_seconds 1..86400")
	}
	if !regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`).MatchString(r.KeyEnv) {
		return errors.New("remote.api_key_env must be an environment variable name")
	}
	u, e := url.Parse(r.BaseURL)
	if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || strings.ContainsAny(r.BaseURL, "?#") {
		return errors.New("remote.base_url requires HTTPS without credentials, query or fragment")
	}
	for _, model := range []string{r.Embedding, r.Rerank} {
		if strings.TrimSpace(model) == "" || strings.IndexFunc(model, unicode.IsControl) >= 0 {
			return errors.New("invalid model name")
		}
	}
	return nil
}
func (c *Config) Set(key, value string) error {
	next := *c
	var err error
	switch key {
	case "agent.retrieval":
		next.Agent.Retrieval = value
	case "limit":
		next.Limit, err = strconv.Atoi(value)
	case "budget":
		next.Budget, err = strconv.Atoi(value)
	case "remote.enabled":
		if value != "true" && value != "false" {
			return errors.New("use true or false")
		}
		next.Remote.Enabled = value == "true"
	case "remote.timeout_seconds":
		next.Remote.Timeout, err = strconv.Atoi(value)
	case "remote.embedding":
		next.Remote.Embedding = value
	case "remote.rerank":
		next.Remote.Rerank = value
	case "remote.base_url":
		next.Remote.BaseURL = value
	case "remote.api_key_env":
		next.Remote.KeyEnv = value
	default:
		return errors.New("unknown or read-only setting")
	}
	if err != nil {
		return errors.New("expected integer")
	}
	if err = next.Validate(); err != nil {
		return err
	}
	*c = next
	return nil
}
