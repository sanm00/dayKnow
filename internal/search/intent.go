package search

import (
	"regexp"
	"strings"
)

// These checks supplement explicit request permissions. They cannot detect
// every sensitive query. Never log the original query in a routing trace.
var (
	privateText = regexp.MustCompile(`(?i)(?:password|passwd|secret|api[ _-]?key|access[ _-]?token|authorization|bearer|private[ _-]?key|token\s*[:=]|sk-[a-z0-9_-]{8,}|gh[pousr]_[a-z0-9]+|://[^/\s]+@|密码|口令|密钥|私钥|令牌|验证码|身份证|私人|隐私)`)
	literal     = regexp.MustCompile(`^(?:--?[a-zA-Z][\w-]*|[a-zA-Z][\w]*[._/][\w./-]+|[0-9a-fA-F]{8,64})$`)
	comparison  = regexp.MustCompile(`(?i)比较|对比|区别|优缺点|综合|分别|\b(compare|versus|differences?|tradeoffs?)\b`)
	question    = regexp.MustCompile(`(?i)[?？]|为什么|如何|怎样|怎么|什么|哪些|是否|\b(how|why|what|which|where|when|can|does)\b`)
)

func Intent(query string) string {
	q := strings.TrimSpace(query)
	switch {
	case privateText.MatchString(q) || Sensitive(q):
		return "sensitive"
	case strings.ContainsAny(q, "\"\x60“”") || literal.MatchString(q):
		return "literal"
	case comparison.MatchString(q):
		return "comparison"
	case question.MatchString(q):
		return "question"
	default:
		return "keywords"
	}
}
