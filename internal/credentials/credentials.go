// Package credentials resolves remote credentials for one library. Never cache a
// secret in Config, the process environment, or a long-lived MCP/TUI client.
package credentials

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/sanm00/dayKnow/internal/config"
	"golang.org/x/sys/unix"
)

const (
	Filename = "auth.json"
	MaxKey   = 8192
	maxFile  = 64 << 10
	format   = "dayknow-auth-v1"
)

type record struct {
	Format  string `json:"format"`
	BaseURL string `json:"base_url"`
	KeyEnv  string `json:"api_key_env"`
	Key     string `json:"api_key"`
}

// Status is the only form suitable for diagnostics.
type Status struct {
	Source string `json:"source"`
	File   string `json:"file_status"`
}

func valid(key string) bool {
	if len(key) == 0 || len(key) > MaxKey {
		return false
	}
	for i := range len(key) {
		if key[i] < 33 || key[i] > 126 {
			return false
		}
	}
	return true
}

func encode(cfg config.Remote, key string) record {
	// Match the URL construction in remote.Client.post, including the path.
	return record{format, strings.TrimRight(cfg.BaseURL, "/"), cfg.KeyEnv, key}
}

func Marshal(cfg config.Remote, key string) ([]byte, bool) {
	if !valid(key) {
		return nil, false
	}
	b, err := json.Marshal(encode(cfg, key))
	return b, err == nil && len(b) <= maxFile
}

// Prevent accidental ingestion via dk add, editor input or a renamed export.
func IsCredential(content string) bool {
	return strings.Contains(content, format) && strings.Contains(content, `"api_key"`)
}

func owned(info os.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && st.Uid == uint32(os.Geteuid())
}

func read(home string, cfg config.Remote) (string, string) {
	if home == "" {
		// Standalone clients (e.g. benchmarks) never consult the working directory.
		return "", "missing"
	}
	dir, err := os.Stat(home)
	if err != nil || !dir.IsDir() || !owned(dir) || dir.Mode().Perm()&0022 != 0 {
		return "", "unsafe"
	}
	path := filepath.Join(home, Filename)
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return "", "missing"
	}
	if err != nil || !info.Mode().IsRegular() {
		return "", "unsafe"
	}
	f, err := os.OpenFile(path, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return "", "unsafe"
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || !os.SameFile(info, fi) || !fi.Mode().IsRegular() || !owned(fi) ||
		fi.Sys().(*syscall.Stat_t).Nlink != 1 || fi.Mode().Perm() != 0600 {
		return "", "unsafe"
	}
	b, err := io.ReadAll(io.LimitReader(f, maxFile+1))
	defer clear(b)
	var r record
	if err != nil || len(b) > maxFile || json.Unmarshal(b, &r) != nil || r.Format != format || !valid(r.Key) {
		return "", "invalid"
	}
	if r != encode(cfg, r.Key) {
		return "", "mismatch"
	}
	return r.Key, "ready"
}

// Lookup runs for each outbound request, including retries. A nonempty
// environment override is authoritative even when the file is unusable.
func Lookup(home string, cfg config.Remote) string {
	if key := os.Getenv(cfg.KeyEnv); key != "" {
		return key
	}
	key, _ := read(home, cfg)
	return key
}

func Inspect(home string, cfg config.Remote) Status {
	_, state := read(home, cfg)
	source := "none"
	if os.Getenv(cfg.KeyEnv) != "" {
		source = "environment"
	} else if state == "ready" {
		source = "file"
	}
	return Status{Source: source, File: state}
}
