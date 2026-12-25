package search

import (
	"strings"

	"github.com/sanm00/dayKnow/internal/privacy"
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

func Sensitive(text string) bool { return privacy.Sensitive(text) }
