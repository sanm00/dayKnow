package search

import (
	"strings"
	"testing"
)

func passageFor(text string) PassageQuery {
	terms := strings.Fields(strings.ToLower(strings.ReplaceAll(Terms(text, true), "\"", "")))
	return NewPassageQuery(text, terms)
}

func TestPassageSupportDistinctConcepts(t *testing.T) {
	q := "can a backup service migrate tables"
	p := passageFor(q)
	body := strings.Repeat("Manual reference. ", 20)
	aliases := Expand(q, nil)
	if p.Supported("Backup backups 备份", body, aliases) {
		t.Fatal("one translated concept supplied all support")
	}
	if !p.Supported("Backup service", body, aliases) {
		t.Fatal("two independent terms were discarded")
	}
}

func TestPassageEvidence(t *testing.T) {
	for _, tc := range []struct{ query, body, want string }{
		{"终端标识符最短几位", "终端标识符的说明\nID 支持 6 到 12 位数字。", "6 到 12 位"},
		{"how can I disable stale entries", "Old entries are visible.\nUse DisableStaleEntries() to remove them.\n`DisableStaleEntries` is reversible.", "DisableStaleEntries"},
		{"临时目录覆盖环境变量", "目录下可以记录环境变量名。\n--path 优先于 TOOL_PATH。", "TOOL_PATH"},
		{"What does Frame.DropCount indicate", "Frame status overview\n`Frame.DropCount` counts discarded packets.", "discarded packets"},
	} {
		p := passageFor(tc.query)
		_, snippet := p.Best(tc.body, Expand(tc.query, nil))
		if !strings.Contains(snippet, tc.want) || !strings.Contains(tc.body, snippet) {
			t.Errorf("%s: %q", tc.query, snippet)
		}
	}
}

func TestPhraseConstraints(t *testing.T) {
	for _, q := range []string{"Which flag controls TLS settings", "What does --sync reset", "Can I apply cache.size now"} {
		if passageFor(q).BroadenPhrase(q) {
			t.Errorf("broadened identifier in %q", q)
		}
	}
}

func TestEnglishEvidenceSelection(t *testing.T) {
	for _, tc := range []struct{ query, body, want string }{
		{"How many hours can a job wait", "1. Start a job.\nThe maximum wait is 6 hours.\n2. Each job gets 40 credits.", "6 hours"},
		{"How many delayed jobs can the worker accept", "The worker accepts 100 jobs.\nThe worker accepts one delayed job.", "one delayed job"},
		{"How do I change the session token", "You can change your session.\nUse `SetSessionToken` on the client.", "SetSessionToken"},
		{"How can I customize Swift output with a file handler", "The `fileHandler` can customize output.\n```go\nfunc WriteSwiftFile(fileHandler Writer)\n```", "WriteSwiftFile"},
	} {
		p := passageFor(tc.query)
		_, snippet := p.Best(tc.body, Expand(tc.query, nil))
		if !strings.Contains(snippet, tc.want) {
			t.Errorf("%s: %q", tc.query, snippet)
		}
	}
}

func TestCompoundSupportInProse(t *testing.T) {
	body := strings.Repeat("A long reference. ", 32)
	for _, tc := range []struct {
		query, snippet string
		want           bool
	}{
		{"Can SaveUserProfile persist anonymous visitors", "// SaveUserProfile stores account information", true},
		{"Can SaveUserProfile persist anonymous visitors", "// SaveUserProfiles stores account information", false},
		{"Can ExampleApp persist anonymous visitors", "Install ExampleApp today", false},
		{"How can I change the session token", "Call SetSessionToken()", true},
		{"How can I change the session token", "Call SetTokenSession()", false},
	} {
		p := passageFor(tc.query)
		if got := p.Supported(tc.snippet, body, nil); got != tc.want {
			t.Errorf("%q supported %v", tc.snippet, got)
		}
	}
}

func TestRelaxedQuestionRequiresTechnicalAcronyms(t *testing.T) {
	q := passageFor("Which SAML settings control Atlas accounts")
	if q.Supported("Atlas account settings", "Edit your account settings.", nil) {
		t.Fatal("missing protocol")
	}
	if !q.Supported("Atlas account settings", "See SAML settings.", nil) {
		t.Fatal("protocol present")
	}
	if q.Supported("Atlas account settings", "See SAMLite settings.", nil) {
		t.Fatal("partial name")
	}
}
