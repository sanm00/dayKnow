package search

import "testing"

func TestSensitiveValues(t *testing.T) {
	for _, s := range []string{`{"api_key": "synthetic"}`, "密码：示例", "auth Bearer synthetic", "-----BEGIN RSA PRIVATE KEY-----", "synthetic@example.invalid", "https://user:pass@example.invalid", "手机号13800000000", "11000020000101000X", "sk-testvalue"} {
		if !Sensitive(s) {
			t.Error("missed synthetic value", s)
		}
	}
	for _, s := range []string{"API key rotation", "令牌过期如何更新", "connection timeout", "account@localhost"} {
		if Sensitive(s) {
			t.Error("unexpected sensitive match", s)
		}
	}
	for _, tag := range []string{" #Private ", "Sensitive", "secret", "confidential", "local-only", "敏感", "私密", "仅本地"} {
		if !ProtectedTags([]string{"other", tag}) {
			t.Error(tag)
		}
	}
	if ProtectedTags([]string{"private-cloud", "public"}) {
		t.Fatal("tag match must be exact")
	}
}
