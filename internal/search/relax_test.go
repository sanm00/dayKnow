package search

import (
	"strings"
	"testing"
)

func TestRelaxed(t *testing.T) {
	for _, v := range []string{"记忆长期", "missing_key", "sqlite", "\"exact phrase\"", "how do I"} {
		if len(Relaxed(v)) != 0 {
			t.Fatal(v)
		}
	}
	for _, v := range []string{"数据库如何备份", "how to create a backup", "HTTP 429 重试策略"} {
		q := Relaxed(v)
		if len(q) == 0 || !strings.Contains(q[len(q)-1], " OR ") {
			t.Fatal(q)
		}
	}
}
