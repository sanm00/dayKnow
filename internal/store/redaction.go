package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"

	"github.com/sanm00/dayKnow/internal/privacy"
	"github.com/sanm00/dayKnow/internal/search"
)

var ErrRedacted = errors.New("redacted note requires local editing")

// AgentView is a borrowed read projection. Never use it for state changes:
// revision checks, grants and writes always use the original verified bytes.
func (s *Store) AgentView() *Store {
	view := *s
	view.agentRead = true
	return &view
}

// projectNote scans full fields before sorting, truncation or splitting. Do not
// accept offsets from front matter, callers, or a stale/corrupt derived index.
func projectNote(n Note, cache *privacy.Cache) (Note, privacy.Report) {
	r := privacy.Report{Revision: n.Revision, RulesVersion: privacy.Version, Status: "complete", Findings: []privacy.Finding{}}
	clean := func(name, raw string) string {
		value, f := cache.Field(name, raw)
		r.Findings = append(r.Findings, f...)
		return value
	}
	n.Space = agentSpaceName(n.owner, n.Space)
	n.SourceKey, n.SourceHash, n.VerificationReason = "", "", ""
	n.Title = clean("title", n.Title)
	n.Content = clean("content", n.Content)
	n.Type = clean("type", n.Type)
	n.Task = clean("task", n.Task)
	n.Commit = clean("commit", n.Commit)
	if n.MatchedCommit != "" {
		n.MatchedCommit = clean("commit", n.MatchedCommit)
	}
	n.ConfirmedCommits = slices.Clone(n.ConfirmedCommits)
	for i, commit := range n.ConfirmedCommits {
		n.ConfirmedCommits[i] = clean("commit", commit)
	}
	if !validID.MatchString(n.VersionOf) || !validRevision(n.VersionOfRevision) {
		n.VersionOf, n.VersionOfRevision = "", ""
	}
	n.Source = clean("source", n.Source)
	n.Reason = clean("rejection", n.Reason)
	if n.RecheckReason != "" {
		clean("recheck_reason", n.RecheckReason)
		n.RecheckReason = ""
	}
	n.Tags = slices.Clone(n.Tags)
	n.Files = slices.Clone(n.Files)
	for i, t := range n.Tags {
		n.Tags[i] = clean(fmt.Sprintf("tags[%d]", i), t)
	}
	for i, f := range n.Files {
		n.Files[i] = clean(fmt.Sprintf("files[%d]", i), f)
	}
	r.HasSensitive = len(r.Findings) > 0
	n.Redacted = r.HasSensitive
	n.Sensitivity = nil
	return n, r
}

// visible is the boundary between internal identity checks and output.
// Always project complete fields before deriving snippets or links.
func (s *Store) visible(n Note) Note {
	if s.agentRead {
		n, _ = projectNote(n, s.scans)
	}
	return n
}

// Filters must match both the visible value and the original. Neither a
// guessed secret nor its placeholder can be used to select hidden metadata.
func (s *Store) filtered(n Note, filter NoteFilter) (Note, bool) {
	safe := s.visible(n)
	if s.agentRead && safe.Redacted {
		// Files are alternatives. A single path must match on both sides.
		if len(filter.Files) > 0 {
			if !slices.ContainsFunc(filter.Files, func(file string) bool {
				return slices.Contains(safe.Files, file) && slices.Contains(n.Files, file)
			}) {
				return Note{}, false
			}
			filter.Files = nil
		}
		if !filter.Match(n) {
			return Note{}, false
		}
	}
	return safe, filter.Match(safe)
}

// AgentNote also protects draft/duplicate receipts which do not go through Get.
func AgentNote(n Note) Note {
	if n.Redacted {
		return n
	}
	safe, _ := projectNote(n, nil)
	return safe
}

func (s *Store) scan(n *Note) {
	_, report := projectNote(*n, s.scans)
	n.Sensitivity = &report
}

// Persist only positions and classifications, independently of Markdown and
// its approval hash. Cached metadata never authorizes disclosure.
type scanWriter interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func recordScan(ctx context.Context, db scanWriter, n Note, report privacy.Report) error {
	data, err := json.Marshal(report)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, `INSERT OR REPLACE INTO sensitivity(owner,id,revision,rules,report) VALUES(?,?,?,?,?)`, n.owner, n.ID, n.Revision, privacy.Version, string(data))
	return err
}

func remoteChunks(n Note) []string {
	return search.Chunks(AgentNote(n).Content)
}

// Never forward an excerpt derived from a raw hit. Its left or right edge
// may cut through a credential, including the context that identifies it.
func rankText(n Note, h Hit, query string) string {
	safe := AgentNote(n)
	if safe.Redacted && !h.Redacted {
		return search.Snippet(safe.Content, query, search.Terms(query, true))
	}
	return h.Snippet
}

func (s *Store) docsTable() string {
	if s.agentRead {
		return "agent_docs"
	}
	return "docs"
}

// A separate FTS index prevents a search for a hidden value from revealing
// its presence. Catch up older libraries on first use in the selected scopes.
func (s *Store) prepareAgentIndex(ctx context.Context, keys []string) error {
	if !s.agentRead {
		return nil
	}
	for _, key := range keys {
		var version string
		err := s.db.QueryRowContext(ctx, "SELECT rules FROM agent_index WHERE owner=?", key).Scan(&version)
		if err == nil && version == privacy.Version {
			if err := s.reconcileAgentIndex(ctx, key); err != nil {
				return err
			}
			continue
		}
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		one, err := s.Owner(Note{owner: key})
		if err != nil {
			return err
		}
		one.agentRead = false
		// A merged view cannot change the library. This transaction updates only
		// derived indexes and never grants access, publishes or schedules work.
		if err = one.rebuildAgentIndex(ctx, key); err != nil {
			return err
		}
	}
	return nil
}

// A pre-privacy writer maintains only docs. Compare identifiers and revisions
// in one SQLite snapshot, including deleted records, without reading raw FTS
// text. Reload only changed IDs from approved Markdown, never from the index.
func (s *Store) reconcileAgentIndex(ctx context.Context, key string) error {
	rows, err := s.db.QueryContext(ctx, `
 SELECT DISTINCT id FROM (
   SELECT id,revision,1 AS delta FROM docs WHERE owner=?
   UNION ALL
   SELECT id,revision,-1 FROM agent_docs WHERE owner=?
 ) GROUP BY id,revision HAVING sum(delta)<>0`, key, key)
	if err != nil {
		return err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			return err
		}
		ids = append(ids, id)
	}
	if err = rows.Err(); err != nil || len(ids) == 0 {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, id := range ids {
		if _, err = tx.ExecContext(ctx, "DELETE FROM agent_docs WHERE owner=? AND id=?", key, id); err != nil {
			return err
		}
		n, e := s.load(key, id, false)
		if errors.Is(e, os.ErrNotExist) || errors.Is(e, ErrConflict) || errors.Is(e, ErrNotFound) {
			continue
		}
		if e != nil {
			return e
		}
		if err = s.insertAgent(ctx, tx, n); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) rebuildAgentIndex(ctx context.Context, key string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "DELETE FROM agent_docs WHERE owner=?", key); err != nil {
		return err
	}
	var insertErr error
	err = s.visitNotes(ctx, key, "notes", func(n Note) bool {
		insertErr = s.insertAgent(ctx, tx, n)
		return insertErr == nil
	})
	if err != nil {
		return err
	}
	if insertErr != nil {
		return insertErr
	}
	if _, err = tx.ExecContext(ctx, "INSERT OR REPLACE INTO agent_index VALUES(?,?)", key, privacy.Version); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) insertAgent(ctx context.Context, tx *sql.Tx, n Note) error {
	safe, r := projectNote(n, s.scans)
	if err := recordScan(ctx, tx, n, r); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, "INSERT INTO agent_docs VALUES(?,?,?,?,?)", indexValues(safe)...)
	return err
}
