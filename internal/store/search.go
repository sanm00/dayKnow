package store

import (
	"context"
	"errors"
	"fmt"
	"github.com/sanm00/dayKnow/internal/search"
	"os"
	"strings"
)

const schema = `
PRAGMA busy_timeout=5000;
PRAGMA journal_mode=WAL;
CREATE TABLE IF NOT EXISTS vectors(space TEXT,owner TEXT,id TEXT,revision TEXT,chunk TEXT,vec BLOB,PRIMARY KEY(space,owner,id,revision,chunk));
CREATE VIRTUAL TABLE IF NOT EXISTS docs USING fts5(
 owner UNINDEXED, id UNINDEXED, revision UNINDEXED, title, body
);`

func (s *Store) Index(ctx context.Context, scope string, rebuild bool) error {
	if e := s.singleTarget(); e != nil {
		return e
	}
	keys, err := s.scopes(scope)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, key := range keys {
		old := map[string]string{}
		rows, e := tx.QueryContext(ctx, "SELECT id,revision FROM docs WHERE owner=?", key)
		if e != nil {
			return e
		}
		for rows.Next() {
			var id, rev string
			if e = rows.Scan(&id, &rev); e != nil {
				rows.Close()
				return e
			}
			old[id] = rev
		}
		if e = rows.Err(); e != nil {
			return e
		}
		notes, e := s.List(ctx, scopeName(key), false)
		if e != nil {
			return e
		}
		for _, n := range notes {
			if rebuild || old[n.ID] != n.Revision {
				if _, e = tx.ExecContext(ctx, "DELETE FROM docs WHERE owner=? AND id=?", key, n.ID); e != nil {
					return e
				}
				if _, e = tx.ExecContext(ctx, "INSERT INTO docs VALUES(?,?,?,?,?)", key, n.ID, n.Revision, search.Terms(n.Title+" "+strings.Join(n.Tags, " "), false), search.Terms(n.Content, false)); e != nil {
					return e
				}
			}
			delete(old, n.ID)
		}
		for id := range old {
			if _, e = tx.ExecContext(ctx, "DELETE FROM docs WHERE owner=? AND id=?", key, id); e != nil {
				return e
			}
		}
	}
	return tx.Commit()
}

type SearchOptions struct {
	Query, Scope string
	Limit        int
}
type Hit struct {
	Note
	Snippet string `json:"snippet"`
}

func (s *Store) keyword(ctx context.Context, o SearchOptions) ([]Hit, error) {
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
	args := []any{q}
	for _, key := range keys {
		args = append(args, key)
	}
	marks := strings.Repeat(",?", len(keys)-1)
	rows, err := s.db.QueryContext(ctx, `SELECT owner,id,revision FROM docs
 WHERE docs MATCH ? AND owner IN (?`+marks+`) ORDER BY bm25(docs,0,0,0,5,1),id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Hit{}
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
		if n.Revision != rev {
			continue
		}
		snippet := strings.TrimSpace(n.Content)
		for line := range strings.SplitSeq(n.Content, "\n") {
			if strings.Contains(strings.ToLower(line), strings.ToLower(o.Query)) {
				snippet = line
				break
			}
		}
		r := []rune(snippet)
		if len(r) > 200 {
			snippet = string(r[:200]) + "…"
		}
		s.fresh(ctx, &n)
		n.Content = ""
		out = append(out, Hit{n, snippet})
		if len(out) == o.Limit {
			break
		}
	}
	return out, rows.Err()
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
