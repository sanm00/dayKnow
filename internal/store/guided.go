package store

import (
	"context"
	"regexp"
	"slices"
	"strings"
)

var word = regexp.MustCompile(`[A-Za-z][A-Za-z0-9_]*`)

// Only correct a unique near match in visible titles or tags. Never change a
// remote query, or rewrite an identifier already present in a visible note.
func suggest(ctx context.Context, s *Store, o SearchOptions) string {
	q := o.Query
	if strings.ContainsAny(q, "\"\x60_") || len(q) > 512 {
		return ""
	}
	tokens := word.FindAllString(q, -1)
	if len(tokens) != 1 || len(tokens[0]) < 5 || len(tokens[0]) > 40 {
		return ""
	}
	token := strings.ToLower(tokens[0])
	if hits, err := s.Strict(ctx, SearchOptions{Scope: o.Scope, Filter: o.Filter, Query: token, Limit: 1}); err != nil || len(hits) > 0 {
		return ""
	}
	notes, e := s.List(ctx, o.Scope, false)
	if e != nil {
		return ""
	}
	vocab := map[string]string{}
	for _, n := range o.Filter.Select(notes) {
		for _, w := range word.FindAllString(n.Title+" "+strings.Join(n.Tags, " "), 64) {
			vocab[strings.ToLower(w)] = w
		}
	}
	match := ""
	for candidate, original := range vocab {
		if !nearWord(token, candidate) {
			continue
		}
		if match != "" && match != original {
			return ""
		}
		match = original
	}
	return match
}
func movedLetter(a, b string) bool {
	if len(a) != len(b) || a == b {
		return false
	}
	for len(a) > 0 && a[0] == b[0] {
		a = a[1:]
		b = b[1:]
	}
	for len(a) > 0 && a[len(a)-1] == b[len(b)-1] {
		a = a[:len(a)-1]
		b = b[:len(b)-1]
	}
	return len(a) >= 2 && (a[1:]+a[:1] == b || b[1:]+b[:1] == a)
}

func nearWord(a, b string) bool {
	if movedLetter(a, b) {
		return true
	}
	if len(a) > len(b) {
		a, b = b, a
	}
	if len(b)-len(a) > 1 || a == b {
		return false
	}
	for len(a) > 0 && a[0] == b[0] {
		a, b = a[1:], b[1:]
	}
	if len(a) == len(b) {
		a = a[1:]
	}
	return a == b[1:]
}

var howTo = regexp.MustCompile(`(?i)^(?:请问)?(?:如何使用|怎样使用|怎么使用|怎么用|如何用|how (?:do i|to) use )\s*(.+?)[？?。]*$`)
var guideHeading = regexp.MustCompile(`(?i)^#{1,6}\s+.*(上手|入门|快速开始|使用方法|quick ?start|getting started|usage$)`)

// Guided is local only. Keep remote requests and benchmark queries untouched.
func (s *Store) Guided(ctx context.Context, o SearchOptions, typo bool) ([]Hit, string, string, error) {
	original := o.Query
	subject := howTo.FindStringSubmatch(strings.TrimSpace(original))
	if o.Limit < 0 {
		return nil, "", original, ErrInvalid
	}
	if subject != nil {
		o.Query = strings.TrimSpace(subject[1])
	}
	correction := ""
	if typo {
		correction = suggest(ctx, s, o)
		if correction != "" {
			o.Query = word.ReplaceAllString(o.Query, correction)
		}
	}
	if subject == nil {
		hits, e := s.Search(ctx, o)
		return hits, correction, o.Query, e
	}
	limit := o.Limit
	if limit == 0 {
		limit = s.Config.Limit
	}
	o.Limit = max(limit, 40)
	hits, e := s.Search(ctx, o)
	if e != nil {
		return nil, "", original, e
	}
	if len(hits) == 0 {
		o.Query = original
		o.Limit = limit
		hits, e = s.Search(ctx, o)
		return hits, "", original, e
	}
	var preferred, guides, others []Hit
	for _, h := range hits {
		owner, err := s.Owner(h.Note)
		if err != nil {
			return nil, "", original, err
		}
		n, err := owner.Get(ctx, h.ID, h.Scope)
		if err != nil || n.Revision != h.Revision {
			continue
		}
		found := false
		fenced := false
		for line := range strings.SplitSeq(n.Content, "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~") {
				fenced = !fenced
				continue
			}
			if !fenced && guideHeading.MatchString(line) {
				h.Snippet = line
				if strings.Contains(strings.ToLower(h.Title), strings.ToLower(o.Query)) && (strings.ContainsAny(original, "如怎样") == strings.ContainsAny(line, "上入快使")) {
					preferred = append(preferred, h)
				} else {
					guides = append(guides, h)
				}
				found = true
				break
			}
		}
		if !found {
			others = append(others, h)
		}
	}
	hits = slices.Concat(preferred, guides, others)
	return hits[:min(limit, len(hits))], correction, o.Query, nil
}
