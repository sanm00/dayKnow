package store

import (
	"slices"
	"strings"
	"unicode"
)

const (
	OwnerUser    = "user"
	OwnerAgent   = "agent"
	OwnerUnknown = "unknown"
)

func ValidOwner(owner string) bool { return owner == OwnerUser || owner == OwnerAgent }

// NoteFilter applies before limiting results or sending rerank candidates.
type NoteFilter struct {
	Owner                    string
	IncludeUnassigned        bool
	Tags, Files              []string
	Type, Task, Commit, Lang string
	Stale, CurrentOnly       bool
	referenceOnly            bool
}

func (n Note) matchesCommit(prefix string) bool {
	return strings.HasPrefix(n.Commit, prefix) || slices.ContainsFunc(n.ConfirmedCommits, func(c string) bool {
		return strings.HasPrefix(c, prefix)
	})
}

func (f NoteFilter) Match(n Note) bool {
	if f.Owner != "" && f.Owner != "all" && f.Owner != n.Owner && !(f.IncludeUnassigned && f.Owner == OwnerUser && n.Owner == OwnerUnknown) {
		return false
	}
	if f.CurrentOnly && n.Freshness != "current" || f.referenceOnly && !n.referenceEligible() {
		return false
	}
	if f.Type != "" && f.Type != n.Type || f.Task != "" && f.Task != n.Task || !n.matchesCommit(f.Commit) || f.Stale && n.Freshness == "current" {
		return false
	}
	for _, tag := range f.Tags {
		if !slices.Contains(n.Tags, tag) {
			return false
		}
	}
	if len(f.Files) > 0 && !slices.ContainsFunc(f.Files, func(file string) bool { return slices.Contains(n.Files, file) }) {
		return false
	}
	if f.Lang != "" {
		lang := "en"
		if strings.IndexFunc(n.Title, func(r rune) bool { return unicode.Is(unicode.Han, r) }) >= 0 || strings.IndexFunc(n.Content, func(r rune) bool { return unicode.Is(unicode.Han, r) }) >= 0 {
			lang = "zh"
		}
		return lang == f.Lang
	}
	return true
}
func (f NoteFilter) Select(notes []Note) []Note {
	return slices.DeleteFunc(notes, func(n Note) bool { return !f.Match(n) })
}
