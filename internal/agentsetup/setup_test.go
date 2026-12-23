package agentsetup

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var testServer = Server{Command: "/path to/dk", Args: []string{"mcp", "--home", "/library's 数据", "--space", "a \"quoted\" space"}}

func TestInstallPreservesSettings(t *testing.T) {
	for _, tc := range []struct{ name, original, keep string }{
		{"codex", "# keep\nmodel = 'test'\n[mcp_servers.other]\ncommand = 'tool'", "# keep\nmodel = 'test'\n[mcp_servers.other]\ncommand = 'tool'"},
		{"claude", `{"projects": {"web": {"mcpServers": {}}},"mcpServers":{"other":{"command":"test"}},"id":9007199254740993}`, `"other":{"command":"test"}},"id":9007199254740993`},
		{"cursor", `{"nested":{},"mcpServers":{},"extra":{}}`, `"nested":{}`},
		{"vscode", "{\n// existing\n\"servers\":{\"a\":{},},\n\"inputs\":[],\n}", "// existing"},
		{"vscode", "", ""},
		{"gemini", `{"theme":"dark", "mcpServers": { /* local */ }}`, "/* local */"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := Client{Name: tc.name, Path: filepath.Join(t.TempDir(), "settings")}
			if err := os.WriteFile(c.Path, []byte(tc.original), 0600); err != nil {
				t.Fatal(err)
			}
			if r := c.Inspect(testServer, false, false); r.Status != "missing" {
				t.Fatal(r)
			}
			if r := c.Inspect(testServer, true, true); r.Status != "would_install" {
				t.Fatal(r)
			}
			if b, _ := os.ReadFile(c.Path); string(b) != tc.original {
				t.Fatal("preview edited settings")
			}
			if r := c.Inspect(testServer, true, false); r.Status != "installed" {
				t.Fatal(r)
			}
			before, _ := os.ReadFile(c.Path)
			if !bytes.Contains(before, []byte(tc.keep)) {
				t.Fatal("lost user settings")
			}
			info, _ := os.Stat(c.Path)
			if r := c.Inspect(testServer, true, false); r.Status != "configured" {
				t.Fatal(r)
			}
			after, _ := os.ReadFile(c.Path)
			now, _ := os.Stat(c.Path)
			if !bytes.Equal(before, after) || !os.SameFile(info, now) || now.Mode().Perm() != 0600 {
				t.Fatal("rewrote or exposed settings")
			}
			diff := testServer
			diff.Command = "/moved/dk"
			if r := c.Inspect(diff, true, false); r.Status != "conflict" {
				t.Fatal(r)
			}
			if b, _ := os.ReadFile(c.Path); !bytes.Equal(before, b) {
				t.Fatal("overwrote conflicting registration")
			}
		})
	}
}

func TestRejectUnsafeConfigurations(t *testing.T) {
	for _, tc := range []struct{ name, body, status string }{
		{"codex", "[broken\nkey='private'", "invalid_config"},
		{"codex", "[mcp_servers.dayknow]\nenabled=false", "disabled"},
		{"codex", "mcp_servers = { other = {} }", "invalid_config"},
		{"cursor", `{"mcpServers":null}`, "invalid_config"},
		{"gemini", `{"mcpServers": {}, "mcpServers": {}}`, "invalid_config"},
		{"vscode", `{"servers":{"dayknow":{},"dayknow":{}}}`, "invalid_config"},
		{"claude", `{"mcpServers":{"dayknow":{"command":"private","args":[1]}}}`, "conflict"},
		{"claude", `{"mcpServers":{"dayknow":{"disabled":true}}}`, "disabled"},
		{"cursor", `{"mcpServers":{"dayknow":{"command":"private","command":"other"}}}`, "invalid_config"},
		{"claude", `{"key":"private"`, "invalid_config"},
	} {
		c := Client{Name: tc.name, Path: filepath.Join(t.TempDir(), "config")}
		if err := os.WriteFile(c.Path, []byte(tc.body), 0600); err != nil {
			t.Fatal(err)
		}
		r := c.Inspect(testServer, true, false)
		out, _ := json.Marshal(r)
		if r.Status != tc.status || strings.Contains(string(out), "private") {
			t.Errorf("%s %s want %s", tc.name, out, tc.status)
		}
		if b, _ := os.ReadFile(c.Path); string(b) != tc.body {
			t.Fatal("changed unsafe file")
		}
	}
}

func TestNoIndirectWritesOrStaleReplacement(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "real")
	if err := os.WriteFile(path, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if r := (Client{Name: "claude", Path: link}).Inspect(testServer, true, false); r.Status != "unreadable" {
		t.Fatal(r)
	}
	for _, missing := range []bool{false, true} {
		if err := replace(path, nil, []byte("wrong"), missing); err == nil {
			t.Fatal("replaced concurrent edit")
		}
	}
	if b, _ := os.ReadFile(path); string(b) != "{}" {
		t.Fatal("target changed")
	}
}

func TestClientDiscovery(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CODEX_HOME", filepath.Join(home, "custom-code"))
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "custom-claude"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "cfg"))
	t.Setenv("PATH", home)
	for _, name := range []string{"codex", "claude", "code", "cursor", "gemini"} {
		if err := os.WriteFile(filepath.Join(home, name), []byte("invalid but executable"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	all, err := Discover()
	if err != nil || len(all) != 5 {
		t.Fatal(all, err)
	}
	for _, c := range all {
		if c.DetectedBy != "executable" || !strings.HasPrefix(c.Path, home+"/") {
			t.Fatal(c)
		}
	}
	if filepath.Dir(all[0].Path) != os.Getenv("CODEX_HOME") || filepath.Dir(all[1].Path) != os.Getenv("CLAUDE_CONFIG_DIR") {
		t.Fatal(all)
	}
	if got, err := Select(all, []string{"copilot", "vscode", "gemini-cli"}); err != nil || len(got) != 2 || got[0].Name != "vscode" {
		t.Fatal(got, err)
	}
	if _, err := Select(all, []string{"codex", "typo"}); err == nil {
		t.Fatal("accepted typo")
	}
}
