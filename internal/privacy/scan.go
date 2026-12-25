// Package privacy detects and masks sensitive values locally, before excerpting.
package privacy

import (
	"crypto/sha256"
	"math"
	"net/netip"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"
)

// Bump whenever the detection or rendering rules change.
const Version = "2"

// Finding indexes Unicode code points in a single original field, [Start, End).
// It never stores the matched text.
type Finding struct {
	Type  string `json:"type"`
	Field string `json:"field"`
	Start int    `json:"start"`
	End   int    `json:"end"`
}

type Report struct {
	Revision     string    `json:"revision"`
	RulesVersion string    `json:"rules_version"`
	Status       string    `json:"status"`
	HasSensitive bool      `json:"has_sensitive"`
	Findings     []Finding `json:"findings"`
}

var (
	assignments = regexp.MustCompile(`(?i)(password|passwd|pwd|密码|口令|api[ _-]?key|secret|密钥|private[ _-]?key|私钥|token|令牌|authorization|验证码|身份证(?:号)?|银行卡(?:号)?|cookie|sessionid|session_id|session-id)["'\s]*(?:[:=：]|(?:是|为|\bis\b)[ \t]*[:=：]?)\s*`)
	bearer      = regexp.MustCompile(`(?i)\bbearer\s+(\S+)`)
	pem         = regexp.MustCompile(`(?is)-----BEGIN (?:[A-Z0-9]+ )*PRIVATE KEY-----.*?(?:-----END (?:[A-Z0-9]+ )*PRIVATE KEY-----|\z)`)
	knownKey    = regexp.MustCompile(`(?i)\b(?:sk-[a-z0-9_-]{8,}|gh[pousr]_[a-z0-9_]{8,}|github_pat_[a-z0-9_]{8,}|AKIA[A-Z0-9]{16}|eyJ[a-z0-9_-]+\.[a-z0-9_-]+\.[a-z0-9_-]+)`)
	email       = regexp.MustCompile(`(?i)[a-z0-9._%+-]+@[a-z0-9.-]+\.[a-z]{2,}`)
	userinfo    = regexp.MustCompile(`://([^/\s]+)@`)
	phone       = regexp.MustCompile(`\b(?:\+?86[ -]?)?1[3-9][0-9][ -]?[0-9]{4}[ -]?[0-9]{4}\b`)
	identity    = regexp.MustCompile(`\b[0-9]{6}(?:18|19|20)[0-9]{2}(?:0[1-9]|1[0-2])(?:0[1-9]|[12][0-9]|3[01])[0-9]{3}[0-9Xx]\b`)
	card        = regexp.MustCompile(`\b[0-9](?:[ -]?[0-9]){12,18}\b`)
	ip          = regexp.MustCompile(`\b(?:10|192|172)(?:\.[0-9]{1,3}){3}\b`)
	random      = regexp.MustCompile(`[A-Za-z0-9_+/=-]{24,}`)
)

// Classify a key and consume the whole value, including spaces inside quotes.
// For headers, masking only the scheme would disclose the actual credential.
func assignment(key, tail string, indent int, yamlValue bool) (kind string, start, end int) {
	switch strings.ToLower(key) {
	case "password", "passwd", "pwd", "密码", "口令":
		kind = "password"
	case "令牌", "token", "authorization":
		kind = "access_token"
	case "验证码":
		kind = "verification_code"
	case "身份证", "身份证号":
		kind = "id_card"
	case "银行卡", "银行卡号":
		kind = "bank_card"
	case "cookie", "sessionid", "session_id", "session-id":
		kind = "cookie"
	case "private key", "private_key", "private-key", "privatekey", "私钥":
		kind = "private_key"
	default:
		kind = "api_key"
	}
	if len(tail) == 0 {
		return kind, 0, 0
	}
	// YAML literal and folded blocks keep credentials on subsequent lines.
	if tail[0] == '|' || tail[0] == '>' {
		head, rest, ok := strings.Cut(tail, "\n")
		marker, _, _ := strings.Cut(head, "#")
		if ok && strings.Trim(marker, "|>+-0123456789 \t\r") == "" {
			start = len(head) + 1
			if size := continuation(rest, indent); size > 0 {
				return kind, start, start + size
			}
		}
	}
	for _, pair := range [][2]string{{"“", "”"}, {"‘", "’"}, {"「", "」"}} {
		if strings.HasPrefix(tail, pair[0]) {
			start = len(pair[0])
			value, _, _ := strings.Cut(tail[start:], pair[1])
			return kind, start, start + len(value)
		}
	}
	if q := tail[0]; q == '"' || q == '\'' || q == 96 {
		for i := 1; i < len(tail); i++ {
			if tail[i] == '\\' {
				i++
				continue
			}
			if tail[i] == q {
				// YAML escapes a literal apostrophe by doubling it.
				if q == '\'' && i+1 < len(tail) && tail[i+1] == q {
					i++
					continue
				}
				return kind, 1, i
			}
		}
		return kind, 1, len(tail)
	}
	// An unquoted credential can contain spaces, commas and semicolons.
	// Keep sentence boundaries in Chinese prose, not in HTTP headers.
	line, rest, more := strings.Cut(tail, "\n")
	end = len(strings.TrimSuffix(line, "\r"))
	if strings.EqualFold(key, "authorization") || strings.EqualFold(key, "cookie") {
		return kind, 0, end
	}
	if boundary := strings.IndexAny(line, "，。；"); boundary >= 0 {
		return kind, 0, boundary
	}
	if yamlValue && more {
		if size := continuation(rest, indent); size > 0 {
			end = len(line) + 1 + size
		}
	}
	return kind, 0, end
}

// A sibling key at the original indentation ends a YAML scalar. Blank
// lines inside a block belong to the value, trailing line breaks do not.
func continuation(rest string, indent int) int {
	end := 0
	for line := range strings.SplitAfterSeq(rest, "\n") {
		if strings.TrimSpace(line) != "" && indentation(line) <= indent {
			break
		}
		end += len(line)
	}
	return len(strings.TrimRight(rest[:end], "\r\n"))
}

func indentation(line string) int {
	return len(line) - len(strings.TrimLeft(line, " \t"))
}

func luhn(s string) bool {
	sum, n := 0, 0
	for i := len(s) - 1; i >= 0; i-- {
		if s[i] == ' ' || s[i] == '-' {
			continue
		}
		d := int(s[i] - '0')
		if n%2 == 1 {
			d *= 2
			if d > 9 {
				d -= 9
			}
		}
		n++
		sum += d
	}
	return sum > 0 && sum%10 == 0
}

// Limit entropy heuristics to nearby credential language. Avoid digests,
// UUIDs and common identifiers without mixed case and digits.
func likelySecret(s string) bool {
	var counts [128]int
	var lower, upper, digit bool
	for i := 0; i < len(s); i++ {
		c := s[i]
		counts[c]++
		lower = lower || c >= 'a' && c <= 'z'
		upper = upper || c >= 'A' && c <= 'Z'
		digit = digit || c >= '0' && c <= '9'
	}
	if !lower || !upper || !digit {
		return false
	}
	var entropy float64
	for _, n := range counts {
		if n > 0 {
			p := float64(n) / float64(len(s))
			entropy -= p * math.Log2(p)
		}
	}
	return entropy >= 3.6
}

// Field detects against the complete input. Byte offsets stay internal until
// after interval merging, so nested matches never expose part of a value.
func Field(name, s string) (string, []Finding) { return (*Cache)(nil).Field(name, s) }

// Cache stores byte intervals, never document text. Its lifetime is one
// open library. Hash the actual field so edits never reuse stale offsets.
type Cache struct {
	mu      sync.Mutex
	entries map[[32]byte][]Finding
}

func (c *Cache) intervals(s string) []Finding {
	if c == nil || len(s) < 256 {
		return detect(s)
	}
	key := sha256.Sum256([]byte(s))
	c.mu.Lock()
	found, ok := c.entries[key]
	c.mu.Unlock()
	if ok {
		return slices.Clone(found)
	}
	spans := detect(s)
	if len(spans) <= 128 {
		c.mu.Lock()
		if c.entries == nil || len(c.entries) >= 1024 {
			c.entries = make(map[[32]byte][]Finding)
		}
		c.entries[key] = slices.Clone(spans)
		c.mu.Unlock()
	}
	return spans
}

func detect(s string) []Finding {
	var spans []Finding
	add := func(kind string, a, b int) {
		if b > a {
			spans = append(spans, Finding{Type: kind, Start: a, End: b})
		}
	}
	match := func(kind string, re *regexp.Regexp) {
		for _, p := range re.FindAllStringIndex(s, -1) {
			add(kind, p[0], p[1])
		}
	}
	if strings.Contains(s, "-----") {
		match("private_key", pem)
	}
	if strings.ContainsAny(s, ":=：是为") || strings.Contains(strings.ToLower(s), " is ") {
		covered := 0
		for _, p := range assignments.FindAllStringSubmatchIndex(s, -1) {
			if p[0] < covered {
				continue
			}
			line := s[strings.LastIndexByte(s[:p[0]], '\n')+1 : p[0]]
			kind, a, b := assignment(s[p[2]:p[3]], s[p[1]:], indentation(line), strings.Contains(s[p[3]:p[1]], ":"))
			covered = p[1] + b
			add(kind, p[1]+a, p[1]+b)
		}
	}
	if strings.ContainsAny(s, " \t\n\r") {
		for _, p := range bearer.FindAllStringSubmatchIndex(s, -1) {
			add("access_token", p[2], p[3])
		}
	}
	if strings.ContainsAny(s, "-_") || strings.Contains(strings.ToLower(s), "akia") || strings.Contains(s, "eyJ") {
		match("api_key", knownKey)
	}
	if strings.Contains(s, "@") {
		// A hostname following URL credentials is useful context, not
		// part of an email address. Compare only against actual URL spans.
		credentials := userinfo.FindAllStringSubmatchIndex(s, -1)
		for _, p := range credentials {
			add("database_credential", p[2], p[3])
		}
		for _, p := range email.FindAllStringIndex(s, -1) {
			for len(credentials) > 0 && credentials[0][3] <= p[0] {
				credentials = credentials[1:]
			}
			if len(credentials) > 0 && credentials[0][2] <= p[0] {
				continue
			}
			add("email", p[0], p[1])
		}
	}
	if strings.ContainsAny(s, "0123456789") {
		match("phone", phone)
		match("id_card", identity)
		for _, p := range card.FindAllStringIndex(s, -1) {
			if luhn(s[p[0]:p[1]]) {
				add("bank_card", p[0], p[1])
			}
		}
		for _, p := range ip.FindAllStringIndex(s, -1) {
			a, e := netip.ParseAddr(s[p[0]:p[1]])
			if e == nil && a.IsPrivate() {
				add("private_ip", p[0], p[1])
			}
		}
		for _, p := range random.FindAllStringIndex(s, -1) {
			if !likelySecret(s[p[0]:p[1]]) {
				continue
			}
			prefix := strings.ToLower(s[max(0, p[0]-64):p[0]])
			if strings.Contains(prefix, "key") || strings.Contains(prefix, "secret") || strings.Contains(prefix, "token") || strings.Contains(prefix, "凭证") || strings.Contains(prefix, "密钥") {
				add("credential", p[0], p[1])
			}
		}
	}
	if len(spans) == 0 {
		return nil
	}
	sort.SliceStable(spans, func(i, j int) bool { return spans[i].Start < spans[j].Start })
	merged := spans[:0]
	for _, v := range spans {
		if n := len(merged); n > 0 && v.Start < merged[n-1].End {
			merged[n-1].End = max(merged[n-1].End, v.End)
		} else {
			merged = append(merged, v)
		}
	}
	return merged
}

func (c *Cache) Field(name, s string) (string, []Finding) {
	if s == "" {
		return s, nil
	}
	merged := c.intervals(s)
	if len(merged) == 0 {
		return s, nil
	}
	var b strings.Builder
	last, pos := 0, 0
	for i, v := range merged {
		b.WriteString(s[last:v.Start])
		b.WriteString("[" + strings.ToUpper(v.Type) + "]")
		pos += utf8.RuneCountInString(s[last:v.Start])
		merged[i].Field = name
		merged[i].Start = pos
		pos += utf8.RuneCountInString(s[v.Start:v.End])
		merged[i].End = pos
		last = v.End
	}
	b.WriteString(s[last:])
	return b.String(), merged
}

func Sensitive(s string) bool { _, f := Field("", s); return len(f) > 0 }
