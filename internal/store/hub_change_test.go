package store

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestHubDoesNotClaimLegacyOwners(t *testing.T) {
	home := t.TempDir()
	db := library(t, home)
	for _, dir := range []string{"notes", "grants"} {
		key := "project-name-" + hash([]byte(dir))
		must(t, os.MkdirAll(filepath.Join(home, dir, key), 0700))
		_, err := db.ChangeHubSpace(t.Context(), "create", dir, "", "")
		if !errors.Is(err, ErrConflict) {
			t.Fatal(dir, err)
		}
	}
	if c, err := db.catalog(); err != nil || len(c) != 0 {
		t.Fatal(c, err)
	}
}

func TestHubAuditFailsClosed(t *testing.T) {
	for name, link := range map[string]func(string, string) error{"symlink": os.Symlink, "hardlink": os.Link} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			db := library(t, home)
			config := filepath.Join(home, "config.yaml")
			before, err := os.ReadFile(config)
			must(t, err)
			must(t, link(config, filepath.Join(home, "space-audit.jsonl")))
			if _, err = db.ChangeHubSpace(t.Context(), "create", "team", "", ""); err == nil {
				t.Fatal("unsafe audit target accepted")
			}
			after, err := os.ReadFile(config)
			must(t, err)
			if !bytes.Equal(before, after) {
				t.Fatal("config changed")
			}
			if c, err := db.catalog(); err != nil || len(c) != 0 {
				t.Fatal(c, err)
			}
		})
	}
}
