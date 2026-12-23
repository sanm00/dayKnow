package search

import (
	"slices"
	"strings"
	"testing"
)

func TestIdentifierAlternative(t *testing.T) {
	for in, want := range map[string]string{
		"readHTTPStatus": "read HTTP Status", "HTTPRequest": "HTTP Request",
		"parse_json_body": "parsejsonbody", "TLS": "", "hello world": "", "_private": "",
		"plain": "", "a__b": "", "a_": "", "abc中文": "", "\"parseKey\"": "",
	} {
		if got := IdentifierAlternative(in); got != want {
			t.Errorf("%s: %q, want %q", in, got, want)
		}
	}
}

func TestBoundedExpansion(t *testing.T) {
	for q, want := range map[string]string{
		"如何配置证书": "certificate", "transactions": "事务", "libraries": "library",
		"merging": "merge", "rotated": "rotate", "indexed": "index", "files": "文件",
		"TRACING": "追踪", "重新编排": "orchestration",
	} {
		terms := Expand(q, [][]string{{"编排", "Orchestration"}})
		if !slices.Contains(terms, want) {
			t.Errorf("%q: %v", q, terms)
		}
	}
	for _, q := range []string{"\"database\"", "\x60database\x60", "api_key", strings.Repeat("service ", 65)} {
		if len(Expand(q, nil)) != 0 {
			t.Errorf("unexpected rewrite %s", q)
		}
	}
	if n := len(Expand("backup restore cache index server query version rollback configuration routing job token refresh file", nil)); n != 32 {
		t.Fatalf("aliases: %d", n)
	}
	seen := map[string]bool{}
	for line := range strings.SplitSeq(technical, "\n") {
		for w := range strings.FieldsSeq(line) {
			if seen[w] {
				t.Errorf("duplicate concept %s", w)
			}
			seen[w] = true
		}
	}
}
