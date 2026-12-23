package store

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/sanm00/dayKnow/internal/remote"
	"slices"
	"strings"
	"time"
)

type cacheKey struct{}

func WithQueryCache(ctx context.Context) context.Context {
	return context.WithValue(ctx, cacheKey{}, true)
}

const cacheTTL = 24 * time.Hour

// Cache only query vectors, never raw text, results or permission decisions.
// Every search still resolves current notes and grants before looking up a key.
func (s *Store) cachedQuery(ctx context.Context, client remote.Client, query string, dim int) ([]float64, error) {
	keys := slices.Clone(s.keys)
	slices.Sort(keys)
	key := hash([]byte(fmt.Sprintf("%s/%d/%s\x00%s", s.space("embed"), dim, strings.Join(keys, "/"), query)))
	now := time.Now()
	var raw []byte
	var v []float64
	_, _ = s.db.ExecContext(ctx, "DELETE FROM query_vectors WHERE expires<=?", now.Unix())
	e := s.db.QueryRowContext(ctx, "SELECT vec FROM query_vectors WHERE key=? AND expires>?", key, now.Unix()).Scan(&raw)
	hit := e == nil && json.Unmarshal(raw, &v) == nil && len(v) == dim
	if hit {
		_, hit = remote.Cosine(v, v)
	}
	_, _ = s.db.ExecContext(ctx, `INSERT INTO query_counts VALUES(1,?,?) ON CONFLICT(id) DO UPDATE SET hits=hits+excluded.hits,misses=misses+excluded.misses`, hit, !hit)
	if hit {
		if d, _ := ctx.Value(decisionKey{}).(*Decision); d != nil {
			d.CacheHit = true
		}
		return v, nil
	}
	v, e = client.Embed(s.TrackUsage(ctx), query)
	if e == nil && len(v) == dim {
		if raw, e2 := json.Marshal(v); e2 == nil {
			_, _ = s.db.ExecContext(ctx, "INSERT OR REPLACE INTO query_vectors VALUES(?,?,?)", key, now.Add(cacheTTL).Unix(), raw)
			_, _ = s.db.ExecContext(ctx, "DELETE FROM query_vectors WHERE key IN (SELECT key FROM query_vectors ORDER BY expires DESC,rowid DESC LIMIT -1 OFFSET 1024)")
		}
	}
	return v, e
}

type CacheStats struct {
	Entries int64   `json:"entries"`
	Hits    int64   `json:"hits"`
	Misses  int64   `json:"misses"`
	HitRate float64 `json:"hit_rate"`
}

func (s *Store) QueryStats(ctx context.Context) (CacheStats, error) {
	var v CacheStats
	e := s.db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM query_vectors WHERE expires>?),coalesce(sum(hits),0),coalesce(sum(misses),0) FROM query_counts`, time.Now().Unix()).Scan(&v.Entries, &v.Hits, &v.Misses)
	if n := v.Hits + v.Misses; n > 0 {
		v.HitRate = float64(v.Hits) / float64(n)
	}
	return v, e
}
func (s *Store) ClearQueries(ctx context.Context) error {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	for _, q := range []string{"DELETE FROM query_vectors", "DELETE FROM query_counts"} {
		if _, e = tx.ExecContext(ctx, q); e != nil {
			return e
		}
	}
	return tx.Commit()
}
func (s *Store) MeanRequestMS(ctx context.Context, endpoint string) (*float64, error) {
	var mean *float64
	e := s.db.QueryRowContext(ctx, "SELECT sum(elapsed_ms)/sum(calls) FROM request_time WHERE endpoint=?", endpoint).Scan(&mean)
	return mean, e
}
