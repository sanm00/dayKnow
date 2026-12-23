package agentsetup

import (
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

type Client struct {
	Name       string `json:"name"`
	Path       string `json:"config_path"`
	DetectedBy string `json:"detected_by,omitempty"`
}

type Result struct {
	Client
	Status string `json:"status"`
	Next   string `json:"next_action"`
}

func Discover() ([]Client, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	cfg, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	codex := os.Getenv("CODEX_HOME")
	if codex == "" {
		codex = filepath.Join(home, ".codex")
	}
	claude := home
	if dir := os.Getenv("CLAUDE_CONFIG_DIR"); dir != "" {
		claude = dir
	}
	clients := []Client{
		{Name: "codex", Path: filepath.Join(codex, "config.toml")},
		{Name: "claude", Path: filepath.Join(claude, ".claude.json")},
		{Name: "cursor", Path: filepath.Join(home, ".cursor", "mcp.json")},
		{Name: "vscode", Path: filepath.Join(cfg, "Code", "User", "mcp.json")},
		{Name: "gemini", Path: filepath.Join(home, ".gemini", "settings.json")},
	}
	for i := range clients {
		c := &clients[i]
		if !filepath.IsAbs(c.Path) {
			return nil, errors.New("agent configuration directories must be absolute")
		}
		command := c.Name
		if command == "vscode" {
			command = "code"
		}
		if _, err := exec.LookPath(command); err == nil {
			c.DetectedBy = "executable"
			continue
		}
		if runtime.GOOS == "darwin" {
			app := map[string]string{"vscode": "Visual Studio Code.app", "cursor": "Cursor.app", "codex": "Codex.app"}[c.Name]
			if app != "" && (isDir(filepath.Join("/Applications", app)) || isDir(filepath.Join(home, "Applications", app))) {
				c.DetectedBy = "application"
				continue
			}
		}
		if _, err := os.Lstat(c.Path); !errors.Is(err, os.ErrNotExist) {
			c.DetectedBy = "config"
			continue
		}
		// A settings directory can survive uninstall. Report it as a hint,
		// but don't create registrations there during automatic installation.
		dir := filepath.Dir(c.Path)
		if c.Name == "claude" && dir == home {
			dir = filepath.Join(home, ".claude")
		}
		if isDir(dir) {
			c.DetectedBy = "directory"
		}
	}
	return clients, nil
}

func isDir(path string) bool { info, e := os.Stat(path); return e == nil && info.IsDir() }

// Select validates the entire selection before the first write. Unknown names
// never fall back to an implicit batch install.
func Select(all []Client, names []string) ([]Client, error) {
	if len(names) == 0 {
		return all, nil
	}
	var selected []Client
	for _, name := range names {
		name = strings.ToLower(name)
		switch name {
		case "copilot":
			name = "vscode"
		case "claude-code":
			name = "claude"
		case "gemini-cli":
			name = "gemini"
		}
		i := slices.IndexFunc(all, func(c Client) bool { return c.Name == name })
		if i < 0 {
			return nil, errors.New("expected codex, claude, cursor, vscode (copilot) or gemini")
		}
		if !slices.Contains(selected, all[i]) {
			selected = append(selected, all[i])
		}
	}
	return selected, nil
}

func (c Client) Inspect(desired Server, install, dry bool) Result {
	res := func(status, next string) Result { return Result{c, status, next} }
	if c.Name == "claude" || c.Name == "vscode" {
		desired.Type = "stdio"
	}
	if !desired.valid() {
		return res("invalid_target", "check_home_and_space")
	}
	raw, err := read(c.Path)
	missing := errors.Is(err, os.ErrNotExist)
	if err != nil && !missing {
		return res("unreadable", "check_file_and_permissions")
	}
	data := raw
	if len(bytes.TrimSpace(data)) == 0 && c.Name != "codex" {
		data = []byte("{}\n")
	}
	entry, next, err := c.config(data, desired)
	if err != nil {
		return res("invalid_config", "repair_config")
	}
	if entry != nil {
		if entry["enabled"] == false || entry["disabled"] == true {
			return res("disabled", "check_client_settings")
		}
		if !matches(entry, desired) {
			return res("conflict", "check_command_home_space_and_options")
		}
		return res("configured", "none")
	}
	if !install {
		return res("missing", "run_install")
	}
	// Verify the candidate also parses as a real registration before publishing it.
	entry, _, err = c.config(next, desired)
	if err != nil || !matches(entry, desired) {
		return res("invalid_config", "repair_config")
	}
	if dry {
		return res("would_install", "run_install")
	}
	if err := replace(c.Path, raw, next, missing); err != nil {
		return res("write_failed", "check_permissions_and_retry")
	}
	return res("installed", "restart_client")
}

func read(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	const limit = 16 << 20
	if !info.Mode().IsRegular() || info.Size() > limit || info.Mode().Perm()&0200 == 0 {
		return nil, invalid
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if opened, e := f.Stat(); e != nil || !os.SameFile(info, opened) {
		return nil, invalid
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if len(data) > limit {
		return nil, invalid
	}
	return data, err
}

// Change just one file atomically and fail closed on a concurrent edit. Client
// files can contain tokens, so both temporary and final files are private.
func replace(path string, before, after []byte, missing bool) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".dk-mcp-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(after); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if missing {
		return os.Link(f.Name(), path)
	}
	now, err := read(path)
	if err != nil || !bytes.Equal(before, now) {
		return invalid
	}
	return os.Rename(f.Name(), path)
}
