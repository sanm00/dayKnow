package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/sanm00/dayKnow/internal/search"
	"os"
	"strings"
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
CREATE VIRTUAL TABLE IF NOT EXISTS docs USING fts5(
 owner UNINDEXED, id UNINDEXED, revision UNINDEXED, title, body
);`

const insertSQL = "INSERT INTO docs VALUES(?,?,?,?,?)"

func indexValues(n Note) []any {
	return []any{n.owner, n.ID, n.Revision, search.Terms(n.Title+" "+strings.Join(n.Tags, " "), false), search.Terms(n.Content, false)}
}

// The caller holds the library writer lock. A normal first publication
// needs just one insert. Revisions and crash recovery replace prior rows.
func (s *Store) indexChange(ctx context.Context, n Note, replace, remove bool) error {
	if !replace && !remove {
		_, e := s.db.ExecContext(ctx, insertSQL, indexValues(n)...)
		return e
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, "DELETE FROM docs WHERE owner=? AND id=?", n.owner, n.ID); e != nil {
		return e
	}
	if !remove && n.Base != "" && s.permitted(n, "embed") {
		// Carry forward only identical chunks of the same authorized note and model.
		for _, chunk := range search.Chunks(n.Content) {
			if _, e = tx.ExecContext(ctx, `INSERT OR IGNORE INTO vectors
 SELECT space,owner,id,?,chunk,vec FROM vectors
 WHERE space=? AND owner=? AND id=? AND revision=? AND chunk=?`, n.Revision, s.space("embed"), n.owner, n.ID, n.Base, hash([]byte(chunk))); e != nil {
				return e
			}
		}
	}
	if !remove {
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
		if rebuild {
			if _, e = tx.ExecContext(ctx, "DELETE FROM docs WHERE owner=?", key); e != nil {
				return e
			}
		} else if notes, e = changedNotes(ctx, tx, key, notes); e != nil {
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
func changedNotes(ctx context.Context, tx *sql.Tx, key string, notes []Note) ([]Note, error) {
	pending := make(map[string]string, len(notes))
	for _, n := range notes {
		pending[n.ID] = n.Revision
	}
	rows, e := tx.QueryContext(ctx, "SELECT rowid,id,revision FROM docs WHERE owner=?", key)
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
		if _, e = tx.ExecContext(ctx, "DELETE FROM docs WHERE rowid=?", row); e != nil {
			return nil, e
		}
	}
	out := notes[:0]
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
	Snippet string `json:"snippet"`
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
	q := search.Terms(o.Query, true)
	if q == "" || o.Limit < 0 {
		return nil, ErrInvalid
	}
	if o.Limit == 0 {
		o.Limit = s.Config.Limit
	}
	hits, err := s.match(ctx, o, keys, q, rank)
	if !relax || err != nil || len(hits) > 0 {
		return hits, err
	}
	for _, query := range search.Relaxed(o.Query) {
		hits, err = s.match(ctx, o, keys, query, rank)
		if err != nil || len(hits) > 0 {
			break
		}
	}
	return hits, err
}

func (s *Store) match(ctx context.Context, o SearchOptions, keys []string, q string, rank *headingRank) ([]Hit, error) {
	args := []any{q}
	for _, key := range keys {
		args = append(args, key)
	}
	marks := strings.Repeat(",?", len(keys)-1)
	rows, err := s.db.QueryContext(ctx, `SELECT owner,id,revision FROM docs
 WHERE docs MATCH ? AND owner IN (?`+marks+`) ORDER BY bm25(docs,0,0,0,5,1),id,owner`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Hit{}
	limit := o.Limit
	var scores []int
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
		if n.Revision != rev || !o.Filter.Match(n) {
			continue
		}
		if rank != nil {
			key := search.BodyKey(n.Content)
			if seen[key] {
				continue
			}
			seen[key] = true
		}
		snippet := search.Snippet(n.Content, o.Query, q)
		if rank != nil && len(out) < 40 {
			score, heading := rank.score(n)
			scores = append(scores, score)
			if heading != "" {
				snippet = heading
			}
		}
		n.Content = ""
		out = append(out, Hit{n, snippet})
		if len(out) == limit {
			break
		}
	}
	// Stable bounded insertion sort keeps BM25 order on ties and across pages.
	for i := 1; i < len(scores); i++ {
		for j := i; j > 0 && scores[j] > scores[j-1]; j-- {
			scores[j], scores[j-1] = scores[j-1], scores[j]
			out[j], out[j-1] = out[j-1], out[j]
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
