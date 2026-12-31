package store

import (
	"context"
	"slices"
	"strings"
)

// Preserve indentation, internal whitespace and code. Only normalize transport
// differences that should not turn a retry into a new note.
func bodyKey(body string) string {
	return strings.TrimRight(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
}

func equivalent(a, b Proposal) bool {
	a.Content, b.Content = bodyKey(a.Content), bodyKey(b.Content)
	a.Title, b.Title = titleKey(a.Title), titleKey(b.Title)
	a.Tags, b.Tags = slices.Sorted(slices.Values(a.Tags)), slices.Sorted(slices.Values(b.Tags))
	a.Files, b.Files = slices.Sorted(slices.Values(a.Files)), slices.Sorted(slices.Values(b.Files))
	return sameProposal(a, b)
}

// A unique title alone is insufficient to infer an edit. An implicit
// revision must preserve the complete earlier text and its metadata.
func canExtend(old, n Note) bool {
	if old.Status != "published" || old.Origin != n.Origin || old.SourceKey != "" || old.ReviewReason != "low_risk" || old.Pinned {
		return false
	}
	if old.Task == "" && !strings.HasPrefix(bodyKey(old.Content), "# "+old.Title+"\n") {
		return false
	}
	prefix := strings.TrimRight(old.Content, "\r\n")
	suffix, ok := strings.CutPrefix(n.Content, prefix)
	if !ok || !strings.HasPrefix(strings.TrimPrefix(suffix, "\r"), "\n") || strings.TrimSpace(suffix) == "" || conflictingValues(prefix, suffix) {
		return false
	}
	p := n.Proposal
	p.Content = old.Content
	return sameProposal(old.Proposal, p)
}

// Avoid treating contradictory configuration lines as additional evidence.
// This local check does not try to infer the meaning of prose.
func conflictingValues(before, extra string) bool {
	previous := claims(Note{Proposal: Proposal{Content: before}})
	for key, value := range claims(Note{Proposal: Proposal{Content: extra}}) {
		if old, ok := previous[key]; ok && old != "" && value != old {
			return true
		}
	}
	fields := map[string]string{}
	for i, text := range []string{before, extra} {
		for line := range strings.SplitSeq(text, "\n") {
			key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
			if !ok {
				key, value, ok = strings.Cut(strings.Replace(line, "：", ":", 1), ":")
			}
			key, value = titleKey(key), strings.TrimSpace(value)
			if !ok || key == "" || value == "" || strings.ContainsAny(key, " /\t") {
				continue
			}
			if i == 0 {
				fields[key] = value
			} else if v, exists := fields[key]; exists && value != v {
				return true
			}
		}
	}
	return false
}

func (n Note) versionSibling(other Note) bool {
	if n.owner != other.owner || n.Owner != other.Owner || n.version() == "" || other.version() == "" || sameCommit(n.version(), other.version()) {
		return false
	}
	return n.VersionOf == other.ID || other.VersionOf == n.ID || n.VersionOf != "" && n.VersionOf == other.VersionOf ||
		n.Task == other.Task && titleKey(n.Title) == titleKey(other.Title) && slices.Equal(n.Files, other.Files)
}

type proposalMatches struct {
	duplicate, unique *Note
	conflict          bool
}

// Scan a single destination under the writer lock. Pending and rejected
// drafts reserve their titles too. Never infer updates across spaces.
func (s *Store) reviewMatches(ctx context.Context, key string, n Note, once, smart bool) (proposalMatches, error) {
	var m proposalMatches
	title := titleKey(n.Title)
	count := 0
	for _, dir := range []string{"notes", "drafts"} {
		err := s.visitNotes(ctx, key, dir, func(old Note) bool {
			if old.ID == n.ID || old.Owner != n.Owner {
				return true
			}
			// A title or task may have independently verified versions.
			if a, b := old.version(), n.version(); a != "" && b != "" && !sameCommit(a, b) {
				return true
			}
			if once && !smart && old.Content == n.Content && old.Task == n.Task {
				m.duplicate = &old
				return false
			}
			if titleKey(old.Title) != title {
				return true
			}
			count++
			if count == 1 {
				m.unique = &old
			} else {
				m.unique = nil
			}
			sameBody := old.Content == n.Content || smart && bodyKey(old.Content) == bodyKey(n.Content)
			if !sameBody {
				m.conflict = true
				return true
			}
			if n.Revision == "" && old.Task == n.Task {
				if sameProposal(old.Proposal, n.Proposal) || (smart && equivalent(old.Proposal, n.Proposal)) {
					m.duplicate = &old
					return false
				}
				// Do not silently discard changes to tags, review dates or evidence.
				if smart {
					m.conflict = true
				}
			}
			return true
		})
		if err != nil {
			return m, err
		}
		if d := m.duplicate; d != nil {
			if dir == "notes" {
				s.fresh(ctx, d)
			}
			if d.Status == "rejected" || dir == "notes" && d.Freshness != "current" {
				return m, ErrConflict
			}
			break
		}
	}
	return m, nil
}
