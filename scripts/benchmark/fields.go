package main

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strings"
)

// Inspect only usage metadata. Do not retain payloads, strings or field values.
var fieldName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,47}$`)

func usageShape(raw json.RawMessage) map[string]string {
	fields := map[string]string{}
	var walk func(string, json.RawMessage, int)
	walk = func(prefix string, data json.RawMessage, depth int) {
		var obj map[string]json.RawMessage
		if depth > 2 || json.Unmarshal(data, &obj) != nil {
			return
		}
		for k, v := range obj {
			if len(fields) >= 48 {
				return
			}
			if !fieldName.MatchString(k) {
				continue
			}
			path := prefix + k
			switch v[0] {
			case '{':
				fields[path] = "object"
				walk(path+".", v, depth+1)
			case '[':
				fields[path] = "array"
			case '"':
				fields[path] = "string"
			case 'n':
				fields[path] = "null"
			case 't', 'f':
				fields[path] = "boolean"
			default:
				fields[path] = "integer"
				if bytes.ContainsAny(v, ".eE") {
					fields[path] = "decimal"
				} else if strings.TrimSpace(string(v)) == "0" {
					fields[path] = "integer_zero"
				}
			}
		}
	}
	walk("", raw, 0)
	return fields
}
