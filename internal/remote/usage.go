package remote

import "encoding/json"

// Tokens preserves explicit zero and never combines overlapping counters.
func Tokens(raw json.RawMessage) (int, string) {
	if len(raw) == 0 || string(raw) == "null" {
		return 0, "missing"
	}
	var u map[string]json.RawMessage
	if json.Unmarshal(raw, &u) != nil {
		return 0, "invalid"
	}
	for _, field := range []string{"total_tokens", "totalTokens", "input_tokens", "inputTokens", "prompt_tokens", "promptTokens"} {
		value, ok := u[field]
		if !ok {
			continue
		}
		var n *int
		if json.Unmarshal(value, &n) != nil || n == nil || *n < 0 {
			return 0, "invalid"
		}
		return *n, field
	}
	return 0, "unknown"
}
