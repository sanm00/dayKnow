package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/sanm00/dayKnow/internal/config"
	"gopkg.in/yaml.v3"
)

type profile struct {
	BaseURL   string `yaml:"base_url"`
	KeyEnv    string `yaml:"api_key_env"`
	Embedding string
	Rerank    string
}

func profiles(o options) (map[string]config.Remote, error) {
	f, err := os.Open(o.file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	d := yaml.NewDecoder(f)
	d.KnownFields(true)
	var all map[string]profile
	if d.Decode(&all) != nil || d.Decode(new(any)) != io.EOF {
		return nil, errors.New("invalid provider YAML")
	}
	selected := map[string]config.Remote{}
	for _, name := range strings.Split(o.names, ",") {
		p, ok := all[name]
		u, err := url.Parse(p.BaseURL)
		if !ok || !regexp.MustCompile(`^[a-zA-Z0-9_-]+$`).MatchString(name) || selected[name].Enabled || err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery || !regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`).MatchString(p.KeyEnv) || strings.TrimSpace(p.Embedding) == "" || o.rerank && strings.TrimSpace(p.Rerank) == "" {
			return nil, errors.New("unknown, duplicate or invalid provider; check HTTPS URL, key variable and requested models")
		}
		selected[name] = config.Remote{Enabled: true, BaseURL: p.BaseURL, KeyEnv: p.KeyEnv, Embedding: p.Embedding, Rerank: p.Rerank, Timeout: 30}
	}
	return selected, nil
}

type comparison struct {
	Comparable bool
	Providers  map[string]report
}

func compare(ctx context.Context, o options) (comparison, error) {
	c := comparison{Providers: map[string]report{}}
	choices, err := profiles(o)
	if err != nil {
		return c, err
	}
	var ref report
	var failures []error
	for i, name := range strings.Split(o.names, ",") {
		o.remote = choices[name]
		r, e := run(ctx, o)
		c.Providers[name] = r
		if e != nil {
			failures = append(failures, fmt.Errorf("%s: %w", name, e))
		}
		if i == 0 {
			ref = r
			continue
		}
		if r.Baseline != ref.Baseline || r.Coverage != ref.Coverage || !slices.Equal(r.Modes["keyword"].Ranks, ref.Modes["keyword"].Ranks) {
			failures = append(failures, errors.New("baseline, keyword ranks or authorized coverage differ"))
		}
	}
	c.Comparable = len(failures) == 0 && len(c.Providers) > 1
	return c, errors.Join(failures...)
}
