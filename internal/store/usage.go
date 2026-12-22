package store

import (
	"context"
	"github.com/sanm00/dayKnow/internal/remote"
)

type Usage struct {
	Requests int64 `json:"requests"`
	Reported int64 `json:"responses_with_tokens"`
	Tokens   int64 `json:"reported_tokens"`
}

// Best-effort counters in the derived index. A telemetry write failure
// must never cause a paid request to be retried.
func (s *Store) TrackUsage(ctx context.Context) context.Context {
	return remote.Observe(ctx, func(path string, tokens int, reported bool) {
		_, _ = s.db.ExecContext(ctx, `INSERT INTO usage_counts VALUES (?,1,?,?)
 ON CONFLICT(endpoint) DO UPDATE SET requests=requests+1,reported=reported+excluded.reported,tokens=tokens+excluded.tokens`, path, reported, tokens)
	})
}
func (s *Store) Usage(ctx context.Context) (map[string]Usage, error) {
	out := map[string]Usage{"/embeddings": {}, "/rerank": {}}
	rows, e := s.db.QueryContext(ctx, "SELECT endpoint,requests,reported,tokens FROM usage_counts")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	for rows.Next() {
		var path string
		var u Usage
		if e = rows.Scan(&path, &u.Requests, &u.Reported, &u.Tokens); e != nil {
			return nil, e
		}
		out[path] = u
	}
	return out, rows.Err()
}
