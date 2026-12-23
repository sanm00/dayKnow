package search

import (
	"regexp"
	"strings"
)

// ProtectedTags gives an explicit opt-out priority over model grants.
func ProtectedTags(tags []string) bool {
	for _, tag := range tags {
		switch strings.TrimPrefix(strings.ToLower(strings.TrimSpace(tag)), "#") {
		case "sensitive", "private", "secret", "confidential", "local-only",
			"敏感", "隐私", "私人", "私密", "机密", "仅本地":
			return true
		}
	}
	return false
}

// Detect likely values, not general documentation about rotating credentials.
// Scan the whole record before chunking. No captured text leaves the matcher.
var sensitiveValue = regexp.MustCompile(`(?i)` +
	`(?:password|passwd|pwd|secret|api[ _-]?key|token|authorization|private[ _-]?key|密码|口令|密钥|私钥|令牌|验证码|身份证)["'\s]*[:=：]\s*\S` +
	`|\bbearer\s+\S+|-----BEGIN (?:[A-Z0-9]+ )*PRIVATE KEY-----` +
	`|\b(?:sk-[a-z0-9_-]{8,}|gh[pousr]_[a-z0-9_]{8,}|github_pat_[a-z0-9_]{8,}|AKIA[A-Z0-9]{16})` +
	`|://[^/\s]+@|[a-z0-9._%+-]+@[a-z0-9.-]+\.[a-z]{2,}` +
	`|\b(?:1[3-9][0-9]{9}|[0-9]{17}[0-9X])\b`)

func Sensitive(text string) bool { return sensitiveValue.MatchString(text) }
