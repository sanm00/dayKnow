package search

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestChunks(t *testing.T) {
	parts := Chunks("# heading\nhello\n~~~go\n# code\n~~~\n# test\n" + strings.Repeat("文", 1800))
	for _, p := range parts {
		if !utf8.ValidString(p) || utf8.RuneCountInString(p) > 800 {
			t.Fatal(len(p))
		}
	}
	if len(parts) < 5 || !strings.Contains(parts[1], "# code") {
		t.Fatal("bad boundaries")
	}
}
