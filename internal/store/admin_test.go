package store

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAdmin(t *testing.T) {
	ctx := t.Context()
	home := t.TempDir()
	s := library(t, home)
	a := library(t, home, "web")
	publish(t, s, Proposal{Scope: "global", Content: "# Example\nSQLite"})
	publish(t, a, Proposal{Scope: "project", Content: "# Other\nSQLite"})
	r, e := s.Summary(ctx, true)
	must(t, e)
	if r.Notes != 2 || r.Spaces != 1 || r.Indexed != 2 {
		t.Fatal(r)
	}
	must(t, a.CheckIndex(ctx))
	_, e = a.db.Exec("UPDATE docs SET body='corrupt' WHERE owner=?", a.keys[0])
	must(t, e)
	if a.CheckIndex(ctx) == nil {
		t.Fatal("expected content mismatch")
	}
	must(t, s.CheckIndex(ctx))
	must(t, a.Index(ctx, "", true))
	must(t, a.CheckIndex(ctx))
	must(t, s.UpdateConfig(ctx, "limit", "17"))
	other := library(t, home)
	must(t, s.UpdateConfig(ctx, "budget", "801"))
	must(t, other.UpdateConfig(ctx, "remote.timeout_seconds", "30"))
	if other.Config.Budget != 801 || other.Config.Limit != 17 {
		t.Fatal(other.Config)
	}
	path := filepath.Join(home, "config.yaml")
	before, e := os.ReadFile(path)
	must(t, e)
	for key, v := range map[string]string{"remote.base_url": "https://key@bad", "remote.api_key_env": "not a key", "remote.enabled": "yes", "version": "2", "budget": "0", "limit": "-1", "remote.timeout_seconds": "0", "remote.api_key": "secret"} {
		if s.UpdateConfig(ctx, key, v) == nil {
			t.Fatal(key)
		}
	}
	after, e := os.ReadFile(path)
	must(t, e)
	if string(before) != string(after) {
		t.Fatal("invalid update persisted")
	}
}
