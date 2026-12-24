package config

import (
	"encoding/json"
	"errors"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

func (a Agent) Valid() bool {
	return a.Retrieval == "smart" || a.Retrieval == "keyword" || a.Retrieval == "hybrid" || a.Retrieval == "rerank"
}
func (a Agent) Modes() (hybrid, rerank bool) {
	// Report the maximum permissions a configured policy could use.
	if a.Retrieval == "smart" {
		return true, true
	}
	return a.Retrieval == "hybrid" || a.Retrieval == "rerank", a.Retrieval == "rerank"
}
func (c Config) Values() map[string]any {
	r := c.Remote
	return map[string]any{
		"index.embedding.mode":              c.Index.Embedding.Mode,
		"index.embedding.async":             c.Index.Embedding.Async,
		"index.embedding.retry":             c.Index.Embedding.Retry,
		"review.mode":                       c.Review.Mode,
		"review.detect_sensitive":           c.Review.DetectSensitive,
		"review.detect_conflict":            c.Review.DetectConflict,
		"review.keep_history":               c.Review.KeepHistory,
		"review.required_tags":              append([]string{}, c.Review.RequiredTags...),
		"agent.tokens":                      c.Agent.Tokens,
		"search.mode":                       c.Search.Mode,
		"search.smart.confidence_threshold": c.Search.Smart.ConfidenceThreshold,
		"search.smart.minimum_similarity":   c.Search.Smart.MinimumSimilarity,
		"search.smart.auto_rerank":          c.Search.Smart.AutoRerank,
		"search.synonyms":                   append([][]string{}, c.Search.Synonyms...),
		"search.typo":                       c.Search.Typo,
		"search.highlight":                  c.Search.Highlight,
		"search.snippet_length":             c.Search.SnippetLength,
		"search.rerank_candidates":          c.Search.Candidates,
		"display.language":                  c.Display.Language,
		"display.color":                     c.Display.Color,
		"display.short_id":                  c.Display.ShortID,
		"display.markdown":                  c.Display.Markdown,
		"agent.retrieval":                   c.Agent.Retrieval, "version": c.Version, "limit": c.Limit, "budget": c.Budget, "remote.enabled": r.Enabled, "remote.base_url": r.BaseURL, "remote.api_key_env": r.KeyEnv, "remote.embedding": r.Embedding, "remote.rerank": r.Rerank, "remote.timeout_seconds": r.Timeout}
}

var synonymTerm = regexp.MustCompile(`^(?:[a-zA-Z][a-zA-Z0-9]{1,47}|[\p{Han}]{2,48})$`)

func (c Config) validateDisplaySearch() error {
	switch c.Index.Embedding.Mode {
	case "manual", "smart", "auto":
	default:
		return errors.New("index.embedding.mode must be manual, smart or auto")
	}
	if c.Index.Embedding.Retry < 0 || c.Index.Embedding.Retry > 5 {
		return errors.New("index.embedding.retry must be 0..5")
	}
	if len(c.Search.Synonyms) > 128 {
		return errors.New("search.synonyms accepts up to 128 groups")
	}
	for _, group := range c.Search.Synonyms {
		if len(group) < 2 || len(group) > 8 {
			return errors.New("search.synonyms requires 2..8 terms per group")
		}
		for _, term := range group {
			if !synonymTerm.MatchString(term) {
				return errors.New("search.synonyms expects English words or Chinese terms (2..48 characters)")
			}
		}
	}
	switch c.Search.Mode {
	case "keyword", "hybrid", "vector", "rerank", "auto", "smart":
	default:
		return errors.New("invalid search.mode")
	}
	for _, n := range []float64{c.Search.Smart.ConfidenceThreshold, c.Search.Smart.MinimumSimilarity} {
		if math.IsNaN(n) || n < 0 || n > 1 {
			return errors.New("smart thresholds must be between 0 and 1")
		}
	}
	if c.Search.SnippetLength < 1 || c.Search.SnippetLength > 4000 || c.Search.Candidates < 2 || c.Search.Candidates > 100 || c.Agent.Tokens < 1 {
		return errors.New("snippet_length 1..4000, rerank_candidates 2..100, agent.tokens > 0")
	}
	if c.Display.Language != "zh" && c.Display.Language != "en" || c.Display.Color != "auto" && c.Display.Color != "never" {
		return errors.New("display.language zh|en, display.color auto|never")
	}
	return nil
}
func (r Review) validate() error {
	switch r.Mode {
	case "manual", "smart", "auto":
	default:
		return errors.New("review.mode must be manual, smart or auto")
	}
	if len(r.RequiredTags) > 128 {
		return errors.New("review.required_tags accepts at most 128 tags")
	}
	for _, tag := range r.RequiredTags {
		if len(tag) > 128 || strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(tag), "#")) == "" || strings.IndexFunc(tag, unicode.IsControl) >= 0 {
			return errors.New("invalid review.required_tags entry")
		}
	}
	return nil
}

func (c Config) Validate() error {
	if err := c.Review.validate(); err != nil {
		return err
	}
	if err := c.validateDisplaySearch(); err != nil {
		return err
	}
	if !c.Agent.Valid() {
		return errors.New("agent.retrieval must be keyword, hybrid, rerank or smart")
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
	case "index.embedding.mode":
		next.Index.Embedding.Mode = value
	case "index.embedding.async":
		next.Index.Embedding.Async, err = strconv.ParseBool(value)
	case "index.embedding.retry":
		next.Index.Embedding.Retry, err = strconv.Atoi(value)
	case "review.mode":
		next.Review.Mode = value
	case "review.detect_sensitive":
		next.Review.DetectSensitive, err = strconv.ParseBool(value)
	case "review.detect_conflict":
		next.Review.DetectConflict, err = strconv.ParseBool(value)
	case "review.keep_history":
		next.Review.KeepHistory, err = strconv.ParseBool(value)
	case "review.required_tags":
		var tags []string
		if json.Unmarshal([]byte(value), &tags) != nil || tags == nil {
			return errors.New("review.required_tags expects a JSON string array")
		}
		next.Review.RequiredTags = tags
	case "agent.tokens":
		next.Agent.Tokens, err = strconv.Atoi(value)
	case "search.synonyms":
		var groups [][]string
		if json.Unmarshal([]byte(value), &groups) != nil || groups == nil {
			return errors.New("search.synonyms expects a JSON array of word groups")
		}
		next.Search.Synonyms = groups
	case "search.smart.confidence_threshold":
		next.Search.Smart.ConfidenceThreshold, err = strconv.ParseFloat(value, 64)
	case "search.smart.minimum_similarity":
		next.Search.Smart.MinimumSimilarity, err = strconv.ParseFloat(value, 64)
	case "search.smart.auto_rerank":
		next.Search.Smart.AutoRerank, err = strconv.ParseBool(value)
	case "search.mode":
		next.Search.Mode = value
	case "search.typo":
		next.Search.Typo, err = strconv.ParseBool(value)
	case "search.highlight":
		next.Search.Highlight, err = strconv.ParseBool(value)
	case "search.snippet_length":
		next.Search.SnippetLength, err = strconv.Atoi(value)
	case "search.rerank_candidates":
		next.Search.Candidates, err = strconv.Atoi(value)
	case "display.language":
		next.Display.Language = value
	case "display.color":
		next.Display.Color = value
	case "display.short_id":
		next.Display.ShortID, err = strconv.ParseBool(value)
	case "display.markdown":
		next.Display.Markdown, err = strconv.ParseBool(value)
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
		return errors.New("invalid setting value")
	}
	if err = next.Validate(); err != nil {
		return err
	}
	*c = next
	return nil
}
