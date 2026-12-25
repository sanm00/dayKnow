package privacy

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestPrivacyAcceptance(t *testing.T) {
	data, err := os.ReadFile("testdata/acceptance.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct{ ID, Input, Expected, Type string }
	if err = json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	positives, negatives := 0, 0
	for _, c := range cases {
		if seen[c.ID] || c.ID == "" || c.Input == "" {
			t.Fatal("bad fixture", c.ID)
		}
		seen[c.ID] = true
		if c.Type == "" {
			negatives++
		} else {
			positives++
		}
		t.Run(c.ID, func(t *testing.T) {
			got, spans := Field("content", c.Input)
			if got != c.Expected {
				t.Fatalf("got %q, expected %q", got, c.Expected)
			}
			if c.Type == "" {
				if len(spans) != 0 || got != c.Input {
					t.Fatal("unexpected masking")
				}
				return
			}
			if len(spans) != 1 || spans[0].Type != c.Type || spans[0].Field != "content" {
				t.Fatal(spans)
			}
			s := spans[0]
			r := []rune(c.Input)
			if s.Start < 0 || s.End > len(r) || s.End <= s.Start || string(r[:s.Start])+"["+strings.ToUpper(c.Type)+"]"+string(r[s.End:]) != got {
				t.Fatal("incorrect range", s)
			}
		})
	}
	t.Logf("%d positive, %d negative", positives, negatives)
	if positives < 21 || negatives < 7 {
		t.Fatal("acceptance coverage reduced")
	}
}
