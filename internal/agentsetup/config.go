// Package agentsetup manages user-level MCP registrations, never client permissions.
package agentsetup

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/pelletier/go-toml/v2"
	"github.com/tidwall/pretty"
)

type Server struct {
	Command string   `json:"command" toml:"command"`
	Args    []string `json:"args" toml:"args"`
	Type    string   `json:"type,omitempty" toml:"-"`
}

var invalid = errors.New("invalid or ambiguous client configuration")

// Read just one object level. Retain byte positions to insert a member without
// round-tripping unrelated settings, comments, credentials or large integers.
type member struct {
	raw    json.RawMessage
	offset int
}

func members(data []byte) (map[string]member, int, error) {
	d := json.NewDecoder(bytes.NewReader(data))
	if t, err := d.Token(); err != nil || t != json.Delim('{') {
		return nil, 0, invalid
	}
	start := int(d.InputOffset())
	out := map[string]member{}
	for d.More() {
		t, err := d.Token()
		key, ok := t.(string)
		if err != nil || !ok || out[key].raw != nil {
			return nil, 0, invalid
		}
		var v json.RawMessage
		if d.Decode(&v) != nil {
			return nil, 0, invalid
		}
		out[key] = member{v, int(d.InputOffset()) - len(v)}
	}
	return out, start, nil
}

func (c Client) jsonConfig(raw []byte, desired Server) (map[string]any, []byte, error) {
	data := raw
	if c.Name != "claude" {
		data = pretty.Spec(raw)
	}
	if !json.Valid(data) {
		return nil, nil, invalid
	}
	root, start, err := members(data)
	if err != nil {
		return nil, nil, err
	}
	key := "mcpServers"
	if c.Name == "vscode" {
		key = "servers"
	}
	value := any(map[string]Server{"dayknow": desired})
	count := len(root)
	if servers, exists := root[key]; exists {
		group, offset, err := members(servers.raw)
		if err != nil {
			return nil, nil, err
		}
		if entry, ok := group["dayknow"]; ok {
			if _, _, err := members(entry.raw); err != nil {
				return nil, nil, invalid
			}
			var m map[string]any
			if json.Unmarshal(entry.raw, &m) != nil {
				return nil, nil, invalid
			}
			return m, nil, nil
		}
		start = servers.offset + offset
		key, value, count = "dayknow", desired, len(group)
	}
	prefix := "  "
	if key == "dayknow" {
		prefix += "  "
	}
	valueJSON, err := json.MarshalIndent(value, prefix, "  ")
	if err != nil {
		return nil, nil, invalid
	}
	field := append([]byte("\n"+prefix+`"`+key+`": `), valueJSON...)
	if count > 0 {
		field = append(field, ',')
	}
	if raw[start] != '\n' && raw[start] != '\r' {
		field = append(field, '\n')
		if count == 0 && key == "dayknow" {
			field = append(field, ' ', ' ')
		}
	}
	next := bytes.Join([][]byte{raw[:start], field, raw[start:]}, nil)
	return nil, next, nil
}

func (c Client) config(raw []byte, desired Server) (map[string]any, []byte, error) {
	if !utf8.Valid(raw) {
		return nil, nil, invalid
	}
	if c.Name != "codex" {
		return c.jsonConfig(raw, desired)
	}
	var root map[string]any
	if toml.Unmarshal(raw, &root) != nil {
		return nil, nil, invalid
	}
	if x, ok := root["mcp_servers"]; ok {
		servers, ok := x.(map[string]any)
		if !ok {
			return nil, nil, invalid
		}
		if v, exists := servers["dayknow"]; exists {
			entry, ok := v.(map[string]any)
			if !ok {
				return nil, nil, invalid
			}
			return entry, nil, nil
		}
	}
	fields, err := toml.Marshal(desired)
	if err != nil {
		return nil, nil, invalid
	}
	// A new table avoids rewriting a user's TOML, including multiline strings.
	return nil, bytes.Join([][]byte{raw, []byte("\n[mcp_servers.dayknow]\n"), fields}, nil), nil
}

// Unknown options (including alternate transports, tool filters, environment
// or trust settings) must not be silently treated as our registration.
func matches(entry map[string]any, s Server) bool {
	for k := range entry {
		switch k {
		case "type", "command", "args", "enabled", "disabled":
		default:
			return false
		}
	}
	if v, ok := entry["enabled"]; ok && v != true {
		return false
	}
	if v, ok := entry["disabled"]; ok && v != false {
		return false
	}
	if v, ok := entry["type"]; ok && v != "stdio" {
		return false
	}
	if entry["command"] != s.Command {
		return false
	}
	args, ok := entry["args"].([]any)
	if !ok || len(args) != len(s.Args) {
		return false
	}
	for i, arg := range args {
		if arg != s.Args[i] {
			return false
		}
	}
	return true
}

func (s Server) valid() bool {
	for _, v := range append([]string{s.Command}, s.Args...) {
		// Multiple clients expand variables in stdio fields before launching.
		if !utf8.ValidString(v) || strings.ContainsAny(v, "\x00\r\n") || strings.Contains(v, "${") {
			return false
		}
	}
	return true
}
