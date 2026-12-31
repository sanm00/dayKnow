package agent

import (
	"encoding/json"
	"fmt"

	"github.com/mark3labs/mcp-go/mcp"
	dk "github.com/sanm00/dayKnow"
)

func assessmentOption() mcp.ToolOption {
	enum := func(values ...string) map[string]any {
		return map[string]any{"type": "string", "enum": values}
	}
	return mcp.WithObject("value_assessment",
		mcp.Description("Supply on every automatic save. Choose the actual reuse and evidence, even for hard-won findings. Documented means already fully covered. Reserve serious_risk for concrete harm such as data loss."),
		mcp.Properties(map[string]any{
			"scenario":   map[string]any{"type": "string", "maxLength": 240, "description": "One specific future task and how this changes the next action. No secrets or chat text. Empty if none."},
			"reuse":      enum("recurring", "rare", "one_off", "uncertain"),
			"gain":       enum("non_obvious", "obvious", "documented"),
			"impact":     enum("decision", "saves_work", "serious_risk", "none"),
			"durability": enum("lasting", "temporary"),
			"evidence":   enum("verified", "unverified"),
		}),
		mcp.AdditionalProperties(false),
		func(schema map[string]any) {
			schema["required"] = []string{"scenario", "reuse", "gain", "impact", "durability", "evidence"}
		},
	)
}

func proposalAssessment(r request) (*dk.ValueAssessment, error) {
	raw, present := r.GetArguments()["value_assessment"]
	if !present {
		return nil, nil
	}
	var a dk.ValueAssessment
	b, err := json.Marshal(raw)
	if err != nil || json.Unmarshal(b, &a) != nil {
		return nil, fmt.Errorf("%w: expected a complete value_assessment object", dk.ErrInvalid)
	}
	return &a, nil
}
