package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/sanm00/dayKnow/internal/privacy"
	"github.com/sanm00/dayKnow/internal/project"
)

// Only compare explicit, single-valued assertions. Similarity is not evidence
// of a contradiction. Do not extract claims from examples in fenced code.
var (
	retryRule   = regexp.MustCompile(`(?i)^(.{0,48}?)(?:重试(?:次数)?|retries|retry(?:[ _-]?count)?)[ \t]*(?:[:=：]|为|是|最多|is)?[ \t]*([0-9]+)[ \t]*(?:次|times?)?[。.!！]?$`)
	reviewRule  = regexp.MustCompile(`(?i)^(?:dayknow[ \t]*)?(?:默认(?:使用|采用)[ \t]*(manual|smart|auto)[ \t]*审核(?:策略|模式)|(?:默认)?审核(?:策略|模式)[ \t]*(?:为|是|[:=：])[ \t]*(manual|smart|auto))[。.!！]?$`)
	settingRule = regexp.MustCompile(`(?i)^([a-z][a-z0-9_.-]{1,63})\s*[:=]\s*([0-9]+(?:\.[0-9]+)?(?:ms|s|m|h)?|true|false|auto|smart|manual)$`)
	environment = regexp.MustCompile(`(?i)生产(?:环境)?|测试(?:环境)?|预发(?:环境)?|开发环境|\b(?:production|prod|test|staging|dev|development)\b`)
)

func claims(n Note) map[string]string {
	return extractClaims(n, nil)
}
func extractClaims(n Note, cache *privacy.Cache) map[string]string {
	text := strings.ToLower(n.Content)
	if !strings.Contains(text, "重试") && !strings.Contains(text, "审核") && !strings.Contains(text, "retr") && !strings.ContainsAny(text, ":=") {
		return nil
	}
	// Never use a masked value as evidence or expose a secret equality test.
	body, _ := cache.Field("content", n.Content)
	text = strings.ToLower(body)
	scope := ""
	for _, env := range environment.FindAllString(strings.ToLower(n.Title+" "+strings.Join(n.Tags, " ")+" "+text), -1) {
		switch strings.TrimSuffix(env, "环境") {
		case "生产", "production", "prod":
			env = "prod"
		case "测试", "test":
			env = "test"
		case "预发", "staging":
			env = "staging"
		case "开发", "dev", "development":
			env = "dev"
		}
		if scope != "" && scope != env {
			return nil
		}
		scope = env
	}
	facts := map[string]string{}
	fence := ""
	for raw := range strings.SplitSeq(text, "\n") {
		line := strings.TrimSpace(raw)
		if fence != "" {
			if strings.HasPrefix(line, fence) {
				fence = ""
			}
			continue
		}
		if strings.HasPrefix(line, "~~~") || strings.HasPrefix(line, "```") {
			fence = line[:3]
			continue
		}
		line = strings.TrimSpace(strings.TrimPrefix(line, "- "))
		if len(line) > 240 || strings.ContainsAny(line, "?？") || strings.HasPrefix(line, "#") {
			continue
		}
		key, value := "", ""
		switch {
		case (strings.Contains(line, "重试") || strings.Contains(line, "retr")) && retryRule.MatchString(line):
			m := retryRule.FindStringSubmatch(line)
			prefix := strings.Join(strings.Fields(environment.ReplaceAllString(m[1], "")), "")
			prefix = strings.Trim(prefix, ":：,，")
			for _, suffix := range []string{"最多", "默认", "失败后", "失败", "允许", "自动", "最大"} {
				prefix = strings.TrimSuffix(prefix, suffix)
			}
			key, value = prefix+"/retry", m[2]
		case strings.Contains(line, "审核") && reviewRule.MatchString(line):
			m := reviewRule.FindStringSubmatch(line)
			key, value = "review.mode", m[1]+m[2]
		case strings.ContainsAny(line, ":=") && settingRule.MatchString(line):
			m := settingRule.FindStringSubmatch(line)
			key, value = m[1], m[2]
		default:
			continue
		}
		// Only equality matters. Do not retain substrings of the note in memory.
		key = hash([]byte(scope + "/" + key))
		value = hash([]byte(value))
		if prior, ok := facts[key]; ok && prior != value {
			value = ""
		}
		facts[key] = value
	}
	return facts
}

// Only immutable claims from receipt-verified bytes may be cached.
// Eligibility and conflicts depend on other documents, dates and sync state
// and must be recomputed for each read. Unpublished edits bypass this cache.
type claimCache struct {
	mu      sync.Mutex
	entries map[string]map[string]string
}

func (s *Store) verifiedClaims(n Note) map[string]string {
	c := s.facts
	c.mu.Lock()
	data, found := c.entries[n.Revision]
	c.mu.Unlock()
	if found {
		return data
	}
	data = extractClaims(n, s.scans)
	if len(data) <= 128 {
		c.mu.Lock()
		if c.entries == nil || len(c.entries) >= 4096 {
			c.entries = make(map[string]map[string]string)
		}
		c.entries[n.Revision] = data
		c.mu.Unlock()
	}
	return data
}

type verification struct {
	Revision string
	At       string
	Next     string
	Reason   string
}
type decision struct {
	ReplacedBy string        `json:",omitempty"`
	Retired    bool          `json:",omitempty"`
	Verified   *verification `json:",omitempty"`
}
type decisions map[string]decision

func (s *Store) decisionPath(key string) string {
	return filepath.Join(s.home, "decisions", key+".json")
}
func (s *Store) decisions(key string) (decisions, error) {
	d := decisions{}
	b, err := os.ReadFile(s.decisionPath(key))
	if errors.Is(err, os.ErrNotExist) {
		return d, nil
	}
	if err != nil {
		return nil, err
	}
	if json.Unmarshal(b, &d) != nil || d == nil {
		return nil, ErrConflict
	}
	for id, v := range d {
		if !validID.MatchString(id) || v.ReplacedBy != "" && !validID.MatchString(v.ReplacedBy) {
			return nil, ErrConflict
		}
	}
	return d, nil
}
func saveJSON(path string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return write(path, b, true)
}

// A snapshot belongs to one read operation. It is never shared across requests
// or used after a remote wait to validate a previously selected citation.
type validity struct {
	resolvedDir bool
	dir         string
	decisions   decisions
	sources     map[string]string
	claims      map[string]map[string]claimEvidence
	git         project.Snapshot
	err         error
}
type validityKey struct{}

func withValidity(ctx context.Context) context.Context {
	return context.WithValue(ctx, validityKey{}, map[string]*validity{})
}
func (s *Store) validity(ctx context.Context, key string) *validity {
	cache, _ := ctx.Value(validityKey{}).(map[string]*validity)
	if v := cache[key]; v != nil {
		return v
	}
	v := new(validity)
	if cache != nil {
		cache[key] = v
	}
	v.decisions, v.err = s.decisions(key)
	if v.err != nil {
		return v
	}
	b, e := os.ReadFile(filepath.Join(s.home, "sync", key+".json"))
	if errors.Is(e, os.ErrNotExist) {
		return v
	}
	if e != nil {
		v.err = e
		return v
	}
	var p syncPlan
	v.err = json.Unmarshal(b, &p)
	v.sources = p.Observed
	return v
}

// Prefer the current bound checkout. Only an explicitly remembered and
// revalidated worktree can supply evidence from outside this repository.
// Never put this directory in targets: that would bypass catalog checks.
func (v *validity) evidenceDir(ctx context.Context, s *Store, key string) string {
	if dir := s.targets[key].dir; dir != "" {
		return dir
	}
	if !v.resolvedDir {
		v.resolvedDir = true
		bindings, err := s.bindings()
		if err == nil && len(bindings) > 0 {
			if root, repo, err := project.Resolve(ctx, "."); err == nil && bindings[hash([]byte(repo))] == key {
				v.dir = root
			} else {
				v.dir = s.rememberedRepository(ctx, key, bindings)
			}
		}
	}
	return v.dir
}

// Legacy task/file hints without a Git baseline remain general.
func (n Note) version() string {
	if n.Scope != "project" || len(n.Files) == 0 || !project.ValidCommit(n.Commit) {
		return ""
	}
	return strings.ToLower(n.Commit)
}

func sameCommit(a, b string) bool {
	return a == b || a != "" && b != "" && (strings.HasPrefix(a, b) || strings.HasPrefix(b, a))
}

// Browse skips Git only for the library list. A deferred assessment can never
// satisfy current-only filtering or citation verification.
type browseKey struct{}

func (s *Store) Browse(ctx context.Context) ([]Note, error) {
	return s.List(context.WithValue(ctx, browseKey{}, true), "", false)
}

func (v *validity) assess(ctx context.Context, s *Store, n *Note, review string) {
	n.Freshness, n.Validity = "current", "current"
	n.MatchedCommit = ""
	n.ValidityIssues, n.Issues = nil, nil
	if review != "" && review <= time.Now().UTC().Format(time.DateOnly) {
		n.addIssue("due")
	}
	n.Applicability, n.EvidenceState, n.EvidenceReason = "general", "none", ""
	if n.Scope != "project" || n.Commit == "" || len(n.Files) == 0 {
		return
	}
	if ctx.Value(browseKey{}) == true {
		n.Applicability = "unchecked"
		n.addContextIssue("unchecked")
		return
	}
	dir := v.evidenceDir(ctx, s, n.owner)
	n.Applicability, n.EvidenceReason = v.git.Compare(ctx, dir, n.Commit, n.Files)
	if n.Applicability == "changed" || n.EvidenceReason == "commit_unavailable" {
		for _, prior := range n.ConfirmedCommits {
			state, _ := v.git.Compare(ctx, dir, prior, n.Files)
			if state == "exact" || state == "compatible" {
				n.Applicability, n.EvidenceReason, n.MatchedCommit = state, "", prior
				break
			}
		}
	}
	switch n.Applicability {
	case "exact", "compatible":
		n.EvidenceState = "verified"
	case "changed":
		n.EvidenceState = "changed"
		n.addContextIssue("changed")
	default:
		n.EvidenceState = "unavailable"
		n.addContextIssue("unknown")
	}
}

func (v *validity) base(ctx context.Context, s *Store, n *Note) {
	n.Issues = nil
	n.Conflicts = nil
	n.SupersededBy = ""
	n.NextReview = ""
	n.VerifiedAt, n.VerificationSource = "", ""
	n.VerificationReason = ""
	if v.err != nil {
		n.EvidenceState, n.EvidenceReason = "unavailable", "metadata_error"
		n.Issues = []string{"unknown"}
		n.Freshness, n.Validity, n.Applicability = "unknown", "unknown", "unknown"
		n.ValidityIssues = []string{"unknown"}
		return
	}
	review := n.ReviewAfter
	if n.RecheckReason != "" {
		n.VerificationSource = "agent"
		n.VerifiedAt, n.VerificationReason, n.NextReview = n.Updated, n.RecheckReason, review
	}
	d := v.decisions[n.ID]
	if r := d.Verified; r != nil && r.Revision == n.Revision {
		n.VerificationSource = "local"
		n.VerifiedAt = r.At
		n.VerificationReason = r.Reason
		n.NextReview = r.Next
		review = r.Next
	}
	v.assess(ctx, s, n, review)
	if d.Retired {
		n.SupersededBy = d.ReplacedBy
		n.addIssue("superseded")
	}
	if digest, ok := v.sources[n.ID]; ok && n.SourceKey != "" {
		if digest == "" {
			n.addIssue("missing")
		} else if digest != n.SourceHash {
			n.addIssue("source_changed")
		}
	}
}
func (n *Note) addIssue(reason string) {
	n.ValidityIssues = append(n.ValidityIssues, reason)
	if n.Validity == "current" {
		n.Validity = reason
	}
	n.addContextIssue(reason)
}

func (n *Note) addContextIssue(reason string) {
	n.Issues = append(n.Issues, reason)
	if n.Freshness == "current" {
		n.Freshness = reason
	}
}

type claimEvidence struct {
	value, version string
	applicable     bool
}

// Same-baseline contradictions are intrinsic. Across baselines, only
// overlapping applicability can block use in this checkout.
func (v *validity) conflicts(ctx context.Context, s *Store, n Note, facts map[string]string) ([]string, bool, error) {
	if len(facts) == 0 {
		return nil, false, nil
	}
	if v.err != nil {
		return nil, false, v.err
	}
	if v.claims == nil {
		v.claims = map[string]map[string]claimEvidence{}
		v.err = s.visitNotes(ctx, n.owner, "notes", func(other Note) bool {
			otherFacts := s.verifiedClaims(other)
			if len(otherFacts) == 0 {
				return true
			}
			v.base(ctx, s, &other)
			if other.Validity == "current" && other.EvidenceReason != "invalid_commit" && other.EvidenceReason != "invalid_file_path" {
				for key, value := range otherFacts {
					if value == "" {
						continue
					}
					key = other.Owner + "\x00" + key
					if v.claims[key] == nil {
						v.claims[key] = map[string]claimEvidence{}
					}
					v.claims[key][other.ID] = claimEvidence{value, other.version(), other.Freshness == "current"}
				}
			}
			return true
		})
		if v.err != nil {
			return nil, false, v.err
		}
	}
	var ids []string
	intrinsic := false
	version := n.version()
	for k, val := range facts {
		if val == "" {
			continue
		}
		for id, other := range v.claims[n.Owner+"\x00"+k] {
			same := sameCommit(version, other.version)
			if id != n.ID && val != other.value && (same || other.applicable && n.Freshness == "current") {
				intrinsic = intrinsic || same
				ids = append(ids, id)
			}
		}
	}
	slices.Sort(ids)
	return slices.Compact(ids), intrinsic, nil
}

func (s *Store) fresh(ctx context.Context, n *Note) {
	if n.Status != "published" {
		n.Issues = nil
		new(validity).assess(ctx, s, n, n.ReviewAfter)
		return
	}
	v := s.validity(ctx, n.owner)
	v.base(ctx, s, n)
	// Compare a historical lead with current facts before surfacing it.
	// Historical assertions never invalidate a current note in the reverse direction.
	if n.Validity != "current" && n.Validity != "due" && n.Validity != "source_changed" {
		return
	}
	ids, intrinsic, e := v.conflicts(ctx, s, *n, s.verifiedClaims(*n))
	if e != nil {
		n.EvidenceState, n.EvidenceReason = "unavailable", "conflict_check_failed"
		if !slices.Contains(n.ValidityIssues, "unknown") {
			n.addIssue("unknown")
		}
		return
	}
	if len(ids) > 0 {
		n.Conflicts = ids
		if intrinsic {
			n.addIssue("conflict")
		} else {
			n.addContextIssue("conflict")
		}
	}
}

// Replace binds two published notes of the same owner. A target may
// conflict with the note being retired. Other conflicts remain visible.
func (s *Store) Replace(ctx context.Context, old, next Note, undo bool) error {
	return s.mutate(ctx, func() error {
		if len(s.keys) != 1 || old.owner != s.keys[0] {
			return ErrInvalid
		}
		key := old.owner
		a, err := s.Get(ctx, old.ID, old.Scope)
		if err != nil {
			return err
		}
		if a.Revision != old.Revision {
			return ErrConflict
		}
		d, err := s.decisions(key)
		if err != nil {
			return err
		}
		entry := d[a.ID]
		if undo {
			if !entry.Retired {
				return ErrConflict
			}
			entry.Retired = false
			entry.ReplacedBy = ""
		} else {
			if next.owner != key || a.ID == next.ID {
				return ErrInvalid
			}
			b, e := s.Get(ctx, next.ID, next.Scope)
			if e != nil {
				return e
			}
			if a.Owner != b.Owner {
				return ErrInvalid
			}
			if b.Revision != next.Revision || entry.Retired || d[b.ID].Retired || b.Freshness != "current" && b.Freshness != "conflict" {
				return ErrConflict
			}
			entry.Retired = true
			entry.ReplacedBy = b.ID
		}
		d[a.ID] = entry
		return saveJSON(s.decisionPath(key), d)
	})
}

func (s *Store) Verify(ctx context.Context, n Note, next, reason string) error {
	date, e := time.Parse(time.DateOnly, next)
	if e != nil || !date.After(time.Now().UTC()) || strings.TrimSpace(reason) == "" {
		return fmt.Errorf("%w: provide future --review-after YYYY-MM-DD and --reason", ErrInvalid)
	}
	return s.mutate(ctx, func() error {
		if len(s.keys) != 1 || s.keys[0] != n.owner {
			return ErrInvalid
		}
		current, err := s.Get(ctx, n.ID, n.Scope)
		if err != nil {
			return err
		}
		if current.Revision != n.Revision {
			return ErrConflict
		}
		d, err := s.decisions(n.owner)
		if err != nil {
			return err
		}
		entry := d[n.ID]
		entry.Verified = &verification{n.Revision, time.Now().UTC().Format(time.RFC3339Nano), next, reason}
		d[n.ID] = entry
		return saveJSON(s.decisionPath(n.owner), d)
	})
}
