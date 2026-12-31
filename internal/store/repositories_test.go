package store

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRememberRepository(t *testing.T) {
	ctx := t.Context()
	s := policyLibrary(t)
	repo, outside := t.TempDir(), t.TempDir()
	t.Chdir(repo)
	git := func(args ...string) string {
		t.Helper()
		b, e := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=Fixture", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput()
		if e != nil {
			t.Fatal(e, string(b))
		}
		return strings.TrimSpace(string(b))
	}
	git("init", "-q")
	commit := func(body string) string {
		must(t, os.WriteFile(filepath.Join(repo, "test.go"), []byte(body), 0600))
		git("add", "test.go")
		git("commit", "-qm", "example")
		return git("rev-parse", "HEAD")
	}
	base := commit("original")
	if err := s.RememberRepository(ctx, true); !errors.Is(err, ErrSpaceRequired) {
		t.Fatal(err)
	}
	must(t, s.Bind(ctx, repo, "policy"))
	n, e := s.ProposeAgent(ctx, Proposal{ValueAssessment: fixtureAssessment(), Content: "# Local example", Owner: OwnerAgent, Commit: base, Files: []string{"test.go"}})
	must(t, e)
	read := func(want string) {
		t.Helper()
		fresh, e := s.AgentView().Get(ctx, n.ID, "")
		must(t, e)
		if fresh.Freshness != want {
			t.Fatalf("got %s %s want %s", fresh.Freshness, fresh.EvidenceReason, want)
		}
		raw, e := json.Marshal(fresh)
		must(t, e)
		if strings.Contains(string(raw), repo) {
			t.Fatal("path in response")
		}
	}
	t.Chdir(outside)
	read("unknown")
	t.Chdir(repo)
	must(t, s.RememberRepository(ctx, true))
	file := filepath.Join(s.home, repositoryFile)
	info, e := os.Stat(file)
	must(t, e)
	if info.Mode().Perm()&0077 != 0 {
		t.Fatal("readable by others")
	}
	t.Chdir(outside)
	read("current")
	backup := filepath.Join(t.TempDir(), "backup")
	must(t, s.Backup(ctx, backup))
	if _, e = os.Stat(filepath.Join(backup, repositoryFile)); !os.IsNotExist(e) {
		t.Fatal("repository path backed up")
	}
	commit("changed")
	read("changed")
	t.Chdir(repo)
	must(t, s.RememberRepository(ctx, false))
	t.Chdir(outside)
	read("unknown")
	t.Chdir(repo)
	read("changed")
	must(t, s.RememberRepository(ctx, true))
	t.Chdir(outside)
	p, e := s.Project(ctx, repo)
	must(t, e)
	must(t, saveJSON(file, map[string]string{p.Key: outside}))
	read("unknown")
	t.Chdir(repo)
	must(t, s.RememberRepository(ctx, true))
	must(t, s.Bind(ctx, repo, ""))
	roots, e := s.repositories()
	must(t, e)
	if len(roots) != 0 {
		t.Fatal("retained checkout after unbind")
	}
	read("unknown")
}

func TestAmbiguousRepositories(t *testing.T) {
	s := policyLibrary(t)
	a, b := strings.Repeat("1", 64), strings.Repeat("2", 64)
	must(t, saveJSON(filepath.Join(s.home, repositoryFile), map[string]string{a: t.TempDir(), b: t.TempDir()}))
	if s.rememberedRepository(context.Background(), "fixture", map[string]string{a: "fixture", b: "fixture"}) != "" {
		t.Fatal("selected ambiguous repository")
	}
}
