package store

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// ValueAssessment is a caller's assessment of a proposed automatic save.
// Scenario describes a future task, not the current conversation. None of
// these fields are persisted, echoed, indexed or used as retrieval signals.
type ValueAssessment struct {
	Scenario   string `json:"scenario"`
	Reuse      string `json:"reuse"`
	Gain       string `json:"gain"`
	Impact     string `json:"impact"`
	Durability string `json:"durability"`
	Evidence   string `json:"evidence"`
}

// Reject malformed input rather than accidentally treating it as a legacy
// request. Never put caller-supplied data in validation errors.
func (v *ValueAssessment) UnmarshalJSON(data []byte) error {
	var a ValueAssessment
	var fields map[string]json.RawMessage
	if json.Unmarshal(data, &fields) != nil || len(fields) != 6 {
		return ErrInvalid
	}
	for k, p := range map[string]*string{"scenario": &a.Scenario, "reuse": &a.Reuse, "gain": &a.Gain, "impact": &a.Impact, "durability": &a.Durability, "evidence": &a.Evidence} {
		raw := fields[k]
		if len(raw) == 0 || raw[0] != '"' || json.Unmarshal(raw, p) != nil {
			return ErrInvalid
		}
	}
	*v = a
	return nil
}

// ValueDecision is independent of publication review, validity and Git.
type ValueDecision struct {
	Level      string `json:"value_level"`
	SkipReason string `json:"skip_reason,omitempty"`
}

// Evaluate uses prerequisites, not a score. High impact can justify a rare
// task or a simple safeguard, never a one-off finding or a documentation copy.
func (a ValueAssessment) Evaluate() (ValueDecision, error) {
	if !utf8.ValidString(a.Scenario) || utf8.RuneCountInString(a.Scenario) > 240 ||
		!oneOf(a.Reuse, "recurring", "rare", "one_off", "uncertain") ||
		!oneOf(a.Gain, "non_obvious", "obvious", "documented") ||
		!oneOf(a.Impact, "decision", "saves_work", "serious_risk", "none") ||
		!oneOf(a.Durability, "lasting", "temporary") ||
		!oneOf(a.Evidence, "verified", "unverified") {
		return ValueDecision{}, fmt.Errorf("%w: invalid value_assessment", ErrInvalid)
	}
	switch {
	case a.Evidence != "verified":
		return ValueDecision{"none", "unverified"}, nil
	case a.Durability != "lasting":
		return ValueDecision{"none", "temporary"}, nil
	case a.Reuse == "one_off" || a.Reuse == "uncertain" || strings.TrimSpace(a.Scenario) == "":
		return ValueDecision{"none", "no_reuse_scenario"}, nil
	case a.Gain == "documented":
		return ValueDecision{"low", "already_documented"}, nil
	case a.Impact == "none":
		return ValueDecision{"low", "no_impact"}, nil
	case a.Impact == "serious_risk":
		return ValueDecision{Level: "high"}, nil
	case a.Reuse == "rare":
		return ValueDecision{"low", "unlikely_reuse"}, nil
	case a.Gain == "obvious":
		return ValueDecision{"low", "easy_to_recover"}, nil
	case a.Impact == "decision":
		return ValueDecision{Level: "high"}, nil
	default:
		return ValueDecision{Level: "standard"}, nil
	}
}

func oneOf(value string, choices ...string) bool {
	return slices.Contains(choices, value)
}
