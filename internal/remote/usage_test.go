package remote

import "testing"

func TestUsageCounters(t *testing.T) {
	for _, c := range []struct {
		raw, field string
		n          int
	}{
		{`{"promptTokens":4,"totalTokens":7,"input_tokens":5}`, "totalTokens", 7},
		{`{"total_tokens":0,"totalTokens":7}`, "total_tokens", 0},
		{`{"inputTokens":4,"prompt_tokens":2}`, "inputTokens", 4},
		{`{"promptTokens":2}`, "promptTokens", 2},
		{`{"totalTokens":-1}`, "invalid", 0},
		{`{"totalTokens":null}`, "invalid", 0},
		{`{"total_tokens":0,"prompt_tokens":22}`, "total_tokens", 0},
		{`{"prompt_tokens":2}`, "prompt_tokens", 2},
		{`{"input_tokens":4}`, "input_tokens", 4},
		{`{"total_tokens":"x"}`, "invalid", 0},
		{`{}`, "unknown", 0}, {"null", "missing", 0},
	} {
		if n, f := Tokens([]byte(c.raw)); f != c.field || n != c.n {
			t.Fatal(c, n, f)
		}
	}
}
