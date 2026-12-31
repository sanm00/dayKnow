package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/sanm00/dayKnow/internal/privacy"
	"github.com/sanm00/dayKnow/internal/search"
)

const schema = `
PRAGMA busy_timeout=5000;
PRAGMA journal_mode=WAL;
CREATE TABLE IF NOT EXISTS query_vectors(key TEXT PRIMARY KEY,expires INTEGER NOT NULL,vec BLOB NOT NULL);
CREATE INDEX IF NOT EXISTS query_expiry ON query_vectors(expires);
CREATE TABLE IF NOT EXISTS query_counts(id INTEGER PRIMARY KEY,hits INTEGER,misses INTEGER);
CREATE TABLE IF NOT EXISTS request_time(endpoint TEXT PRIMARY KEY,calls INTEGER,elapsed_ms REAL);
CREATE TABLE IF NOT EXISTS usage_counts(endpoint TEXT PRIMARY KEY, requests INTEGER,reported INTEGER,tokens INTEGER);
CREATE TABLE IF NOT EXISTS failed_chunks(space TEXT,owner TEXT,id TEXT,revision TEXT,chunk TEXT,PRIMARY KEY(space,owner,id,revision,chunk));
CREATE TABLE IF NOT EXISTS vectors(space TEXT,owner TEXT,id TEXT,revision TEXT,chunk TEXT,vec BLOB,PRIMARY KEY(space,owner,id,revision,chunk));
CREATE TABLE IF NOT EXISTS sensitivity(owner TEXT,id TEXT,revision TEXT,rules TEXT,report TEXT,PRIMARY KEY(owner,id,revision));
CREATE TABLE IF NOT EXISTS agent_index(owner TEXT PRIMARY KEY,rules TEXT);
CREATE VIRTUAL TABLE IF NOT EXISTS agent_docs USING fts5(
 owner UNINDEXED, id UNINDEXED, revision UNINDEXED, title, body
);
CREATE VIRTUAL TABLE IF NOT EXISTS docs USING fts5(
 owner UNINDEXED, id UNINDEXED, revision UNINDEXED, title, body
);`

const insertSQL = "INSERT INTO docs VALUES(?,?,?,?,?)"

func indexValues(n Note) []any {
	return []any{n.owner, n.ID, n.Revision, search.Terms(n.Title+" "+strings.Join(n.Tags, " "), false), search.Terms(n.Content, false)}
}

// Maintain the human and masked search indexes in one transaction.
func (s *Store) indexChange(ctx context.Context, n Note, replace, remove bool) error {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if replace || remove {
		for _, table := range []string{"docs", "agent_docs"} {
			if _, e = tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE owner=? AND id=?", n.owner, n.ID); e != nil {
				return e
			}
		}
	}
	if !remove && n.Base != "" && s.permitted(n, "embed") {
		// Carry forward only identical chunks of the same authorized note and model.
		for _, chunk := range remoteChunks(n) {
			if _, e = tx.ExecContext(ctx, `INSERT OR IGNORE INTO vectors
 SELECT space,owner,id,?,chunk,vec FROM vectors
 WHERE space=? AND owner=? AND id=? AND revision=? AND chunk=?`, n.Revision, s.vectorSpace(), n.owner, n.ID, n.Base, hash([]byte(chunk))); e != nil {
				return e
			}
		}
	}
	if !remove {
		if e = s.insertAgent(ctx, tx, n); e != nil {
			return e
		}
		if _, e = tx.ExecContext(ctx, insertSQL, indexValues(n)...); e != nil {
			return e
		}
	}
	return tx.Commit()
}

func (s *Store) Index(ctx context.Context, scope string, rebuild bool) error {
	keys, err := s.scopes(scope)
	if err != nil {
		return err
	}
	return s.mutate(ctx, func() error {
		key := keys[0]
		notes, e := s.List(ctx, scopeName(key), false)
		if e != nil {
			return e
		}
		tx, e := s.db.BeginTx(ctx, nil)
		if e != nil {
			return e
		}
		defer tx.Rollback()
		var version string
		e = tx.QueryRowContext(ctx, "SELECT rules FROM agent_index WHERE owner=?", key).Scan(&version)
		if e != nil && !errors.Is(e, sql.ErrNoRows) {
			return e
		}
		pending := notes
		if rebuild || version != privacy.Version {
			if _, e = tx.ExecContext(ctx, "DELETE FROM agent_docs WHERE owner=?", key); e != nil {
				return e
			}
		} else if pending, e = changedNotes(ctx, tx, "agent_docs", key, notes); e != nil {
			return e
		}
		for _, n := range pending {
			if e = s.insertAgent(ctx, tx, n); e != nil {
				return e
			}
		}
		if _, e = tx.ExecContext(ctx, "INSERT OR REPLACE INTO agent_index VALUES(?,?)", key, privacy.Version); e != nil {
			return e
		}
		if rebuild {
			if _, e = tx.ExecContext(ctx, "DELETE FROM docs WHERE owner=?", key); e != nil {
				return e
			}
		} else if notes, e = changedNotes(ctx, tx, "docs", key, notes); e != nil {
			return e
		}
		insert, e := tx.PrepareContext(ctx, insertSQL)
		if e != nil {
			return e
		}
		defer insert.Close()
		for _, n := range notes {
			if _, e = insert.ExecContext(ctx, indexValues(n)...); e != nil {
				return e
			}
		}
		return tx.Commit()
	})
}

// Resolve obsolete rows in one scan. FTS5 owner/id columns are unindexed.
func changedNotes(ctx context.Context, tx *sql.Tx, table, key string, notes []Note) ([]Note, error) {
	pending := make(map[string]string, len(notes))
	for _, n := range notes {
		pending[n.ID] = n.Revision
	}
	rows, e := tx.QueryContext(ctx, "SELECT rowid,id,revision FROM "+table+" WHERE owner=?", key)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var stale []int64
	for rows.Next() {
		var row int64
		var id, rev string
		if e = rows.Scan(&row, &id, &rev); e != nil {
			return nil, e
		}
		if wanted, ok := pending[id]; ok && wanted == rev {
			delete(pending, id)
		} else {
			stale = append(stale, row)
		}
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	for _, row := range stale {
		if _, e = tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE rowid=?", row); e != nil {
			return nil, e
		}
	}
	var out []Note
	for _, n := range notes {
		if _, ok := pending[n.ID]; ok {
			out = append(out, n)
		}
	}
	return out, nil
}

type SearchOptions struct {
	Filter           NoteFilter
	RerankCandidates int
	Query, Scope     string
	Limit            int
}
type Hit struct {
	Note
	Snippet    string `json:"snippet"`
	ExampleFor string `json:"example_for,omitempty"`
}

func (s *Store) Strict(ctx context.Context, o SearchOptions) ([]Hit, error) {
	return s.keyword(ctx, o, false)
}
func (s *Store) keyword(ctx context.Context, o SearchOptions, relax bool) ([]Hit, error) {
	return s.rankedKeyword(ctx, o, relax, nil)
}
func (s *Store) rankedKeyword(ctx context.Context, o SearchOptions, relax bool, rank *headingRank) ([]Hit, error) {
	keys, err := s.scopes(o.Scope)
	if err != nil {
		return nil, err
	}
	if err = s.prepareAgentIndex(ctx, keys); err != nil {
		return nil, err
	}
	q := search.Terms(o.Query, true)
	if q == "" || o.Limit < 0 {
		return nil, ErrInvalid
	}
	if o.Limit == 0 {
		o.Limit = s.Config.Limit
	}
	hits, err := s.match(ctx, o, keys, q, rank)
	if !relax || err != nil {
		return hits, err
	}
	broaden := rank != nil && rank.passage.Broad() && len(rank.terms) >= 5 && !strings.ContainsAny(o.Query, "\"\x60_")
	if len(hits) > 0 && (!broaden || strings.Contains(strings.ToLower(hits[0].Snippet), strings.ToLower(o.Query))) {
		return hits, err
	}
	strict := hits
	queries := search.Relaxed(o.Query)
	if rank != nil {
		if alt := search.IdentifierAlternative(o.Query); alt != "" {
			queries = append([]string{search.Terms(alt, true)}, queries...)
		} else if strings.Contains(o.Query, "_") {
			// A mixed question can contain a symbol plus unrelated prose.
			var anchors []string
			for _, a := range search.Anchors(o.Query) {
				if strings.Contains(a, "_") {
					anchors = append(anchors, search.Terms(a, true))
				}
			}
			if len(anchors) > 0 {
				queries = append(queries, strings.Join(anchors, " "))
			}
		}
		if aliases := search.Expand(o.Query, s.Config.Search.Synonyms); len(aliases) > 0 {
			// Only the fallback uses aliases. Keep the original ranker immutable.
			expanded := *rank
			expanded.aliases = aliases
			rank = &expanded
			var terms []string
			for _, alias := range aliases {
				terms = append(terms, search.Terms(alias, true))
			}
			expr := strings.Join(terms, " OR ")
			if last := len(queries) - 1; last >= 0 && strings.Contains(queries[last], " OR ") {
				queries[last] += " OR " + expr
			} else {
				queries = append(queries, expr)
			}
		}
	}
	// A conjunction across distant paragraphs can exclude a much
	// stronger passage in another manual. Evaluate the combined expression.
	if broaden && len(queries) > 1 && (len(strict) > 0 || strings.Contains(o.Query, ".") || !rank.chinese && rank.passage.BroadenPhrase(o.Query)) && strings.Contains(queries[len(queries)-1], " OR ") {
		queries = queries[len(queries)-1:]
	}
	for _, query := range queries {
		hits, err = s.match(ctx, o, keys, query, rank)
		if err != nil || len(hits) > 0 {
			break
		}
	}
	if err == nil && len(hits) == 0 && len(strict) > 0 {
		return strict, nil
	}
	return hits, err
}

func (s *Store) match(ctx context.Context, o SearchOptions, keys []string, q string, rank *headingRank) ([]Hit, error) {
	ctx = withValidity(ctx)
	args := []any{q}
	for _, key := range keys {
		args = append(args, key)
	}
	marks := strings.Repeat(",?", len(keys)-1)
	table := s.docsTable()
	rows, err := s.db.QueryContext(ctx, `SELECT owner,id,revision FROM `+table+`
 WHERE `+table+` MATCH ? AND owner IN (?`+marks+`) ORDER BY bm25(`+table+`,0,0,0,5,1),id,owner`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Hit{}
	limit := o.Limit
	var scores []int
	var sizes [40]int
	supported := rank == nil || !strings.Contains(q, " OR ")
	seen := map[string]bool{}
	if rank != nil {
		limit = max(40, limit)
	}
	for rows.Next() {
		var k, id, rev string
		if err = rows.Scan(&k, &id, &rev); err != nil {
			return nil, err
		}
		n, e := s.load(k, id, false)
		if errors.Is(e, os.ErrNotExist) || errors.Is(e, ErrConflict) {
			continue
		}
		if e != nil {
			return nil, e
		}
		s.fresh(ctx, &n)
		if n.Revision != rev {
			continue
		}
		n, ok := s.filtered(n, o.Filter)
		if !ok {
			continue
		}
		if rank != nil {
			key := n.Owner + "/" + n.version() + "/" + search.BodyKey(n.Content)
			if s.merged {
				// Hub callers need each source to choose the right space
				// for a revision, even when two projects share a template.
				key = k + "/" + key
			}
			if seen[key] {
				continue
			}
			seen[key] = true
		}
		snippet := search.Snippet(n.Content, o.Query, q)
		if rank != nil && len(out) < 40 {
			score, heading := rank.score(n)
			sizes[len(scores)] = len(n.Content)
			scores = append(scores, score)
			if heading != "" {
				snippet = heading
			}
			if !supported && rank.passage.Supported(n.Title+" "+strings.Join(n.Tags, " ")+" "+snippet, n.Content, rank.aliases) {
				supported = true
			}
		}
		n.Content = ""
		out = append(out, Hit{Note: n, Snippet: snippet})
		if len(out) == limit {
			break
		}
	}
	if !supported {
		return []Hit{}, rows.Err()
	}
	// Stable bounded insertion sort keeps BM25 order on ties and across pages.
	for i := 1; i < len(scores); i++ {
		for j := i; j > 0 && scores[j] > scores[j-1]; j-- {
			scores[j], scores[j-1] = scores[j-1], scores[j]
			sizes[j], sizes[j-1] = sizes[j-1], sizes[j]
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	// For identical leading excerpts, prefer the more focused document.
	if rank != nil && rank.focused && len(scores) > 1 && out[0].Snippet != "" {
		for i := 1; i < len(scores) && out[i].Snippet == out[0].Snippet; i++ {
			if sizes[i] < sizes[0] && out[i].Freshness == out[0].Freshness {
				out[i], out[0] = out[0], out[i]
				sizes[i], sizes[0] = sizes[0], sizes[i]
			}
		}
	}
	// Keep unrelated relevance ranks intact. For versions of one result
	// prefer a usable exact match, then a compatible note, before limiting.
	if rank != nil {
		for i, h := range out[:len(scores)] {
			if h.version() == "" {
				continue
			}
			for j := i + 1; j < len(scores); j++ {
				if out[j].Freshness == "current" && (out[i].Freshness != "current" || out[j].Applicability == "exact" && out[i].Applicability != "exact") && h.versionSibling(out[j].Note) {
					out[i], out[j] = out[j], out[i]
				}
			}
		}
	}
	return out[:min(len(out), o.Limit)], rows.Err()
}

func (s *Store) Diagnostics(ctx context.Context) string {
	var docs, vectors int
	for _, key := range s.keys {
		var d, v int
		if e := s.db.QueryRowContext(ctx, "SELECT (SELECT count(*) FROM docs WHERE owner=?),(SELECT count(*) FROM vectors WHERE owner=?)", key, key).Scan(&d, &v); e != nil {
			return e.Error()
		}
		docs += d
		vectors += v
	}
	return fmt.Sprintf("FTS5 %d · vectors %d · limit %d · budget %d · remote %t", docs, vectors, s.Config.Limit, s.Config.Budget, s.Config.Remote.Enabled)
}
