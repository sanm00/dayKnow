package store

import (
	"context"
	"sync"
	"time"

	"github.com/sanm00/dayKnow/internal/remote"
)

// QueryMeter belongs to a single benchmark run. Production callers do not
// attach it. Only successful query embeddings can be reused, never grants.
type QueryMeter struct {
	mu             sync.Mutex
	vectors        map[string][]float64
	hits, requests int
	duration       time.Duration
}
type queryMeterKey struct{}

func MeasureQueries(ctx context.Context, reuse bool) (context.Context, *QueryMeter) {
	m := new(QueryMeter)
	if reuse {
		m.vectors = make(map[string][]float64)
	}
	return context.WithValue(ctx, queryMeterKey{}, m), m
}
func (m *QueryMeter) Stats() (int, int, float64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.hits, m.requests, float64(m.duration) / 1e6
}
func (s *Store) embedQuery(ctx context.Context, query string, dim int) ([]float64, error) {
	client := remote.Client{Config: s.Config.Remote}
	m, _ := ctx.Value(queryMeterKey{}).(*QueryMeter)
	if m == nil && ctx.Value(cacheKey{}) == true {
		return s.cachedQuery(ctx, client, query, dim)
	}
	if m == nil {
		return client.Embed(s.TrackUsage(ctx), query)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	key := s.space("embed") + hash([]byte(query))
	m.mu.Lock()
	if v, found := m.vectors[key]; found {
		m.hits++
		m.mu.Unlock()
		return v, nil
	}
	m.mu.Unlock()
	start := time.Now()
	v, err := client.Embed(ctx, query)
	elapsed := time.Since(start)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.requests++
	m.duration += elapsed
	if err == nil && m.vectors != nil {
		m.vectors[key] = v
	}
	return v, err
}
