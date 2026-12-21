package store

import (
	"context"
	"errors"
	"os"
	"strings"
	"unicode"
)

const schema = `
PRAGMA busy_timeout=5000;
PRAGMA journal_mode=WAL;
CREATE VIRTUAL TABLE IF NOT EXISTS docs USING fts5(
 owner UNINDEXED, id UNINDEXED, revision UNINDEXED, title, body
);`

// Separate Han runs from identifiers. Quoted bigram phrases preserve order.
func terms(text string, query bool) string {
	var out []string
	var run []rune
	han := false
	flush := func() {
		if len(run) == 0 {
			return
		}
		tokens := []string{}
		if !han {
			tokens = append(tokens, string(run))
		} else {
			if !query || len(run) == 1 {
				for _, r := range run {
					tokens = append(tokens, string(r))
				}
			}
			for i := 1; i < len(run); i++ {
				tokens = append(tokens, string(run[i-1:i+1]))
			}
		}
		t := strings.Join(tokens, " ")
		if query {
			t = `"` + t + `"`
		}
		out = append(out, t)
		run = run[:0]
	}
	for _, r := range text {
		h := unicode.Is(unicode.Han, r)
		if !unicode.IsLetter(r) && !unicode.IsNumber(r) {
			flush()
			continue
		}
		if han != h {
			flush()
			han = h
		}
		run = append(run, r)
	}
	flush()
	return strings.Join(out, " ")
}

func (s *Store) Index(ctx context.Context, scope string, rebuild bool) error {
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
				if _, e = tx.ExecContext(ctx, "INSERT INTO docs VALUES(?,?,?,?,?)", key, n.ID, n.Revision, terms(n.Title, false), terms(n.Content, false)); e != nil {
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

func (s *Store) Search(ctx context.Context, o SearchOptions) ([]Hit, error) {
	keys, err := s.scopes(o.Scope)
	if err != nil {
		return nil, err
	}
	q := terms(o.Query, true)
	if q == "" || o.Limit < 0 {
		return nil, ErrInvalid
	}
	if o.Limit == 0 {
		o.Limit = 10
	}
	rows, err := s.db.QueryContext(ctx, `SELECT owner,id,revision FROM docs
 WHERE docs MATCH ? AND owner IN (?,?) ORDER BY bm25(docs,0,0,0,5,1),id`, q, keys[0], keys[len(keys)-1])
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
		n.Content = ""
		out = append(out, Hit{n, snippet})
		if len(out) == o.Limit {
			break
		}
	}
	return out, rows.Err()
}
