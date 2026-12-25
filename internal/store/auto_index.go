package store

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/sanm00/dayKnow/internal/config"
)

// Owner views share one queue. Each job retains revision references only.
// A short-lived CLI waits in Close. MCP can return a publication immediately.
type indexQueue struct {
	mu      sync.Mutex
	jobs    []func()
	running bool
	wait    sync.WaitGroup
	gate    limiter
}

func (q *indexQueue) enqueue(job func()) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.jobs = append(q.jobs, job)
	if q.running {
		return
	}
	q.running = true
	q.wait.Go(func() {
		for {
			q.mu.Lock()
			if len(q.jobs) == 0 {
				q.running = false
				q.mu.Unlock()
				return
			}
			fn := q.jobs[0]
			q.jobs[0] = nil
			q.jobs = q.jobs[1:]
			q.mu.Unlock()
			fn()
		}
	})
}

func newIndexQueue() *indexQueue {
	return &indexQueue{gate: limiter{interval: time.Second / 4}}
}

type indexRef struct{ id, revision string }
type indexPlan struct {
	grant string
	refs  []indexRef
}

// Bind automatic work to the exact grant in effect at publication. Explicit
// import --embed keeps its own synchronous receipt and never schedules twice.
func (s *Store) publishing(ctx context.Context, fn func(*Store) error) error {
	var view Store
	err := s.mutate(ctx, func() error {
		view = *s
		if len(s.keys) == 1 && s.Config.Remote.Enabled {
			if grant := s.spaceGrant(s.keys[0]); grant != "" {
				cfg, e := s.currentConfig()
				if e != nil {
					return e
				}
				if cfg.Remote == s.Config.Remote && cfg.Index.Embedding.Mode != "manual" {
					view.Config = cfg
					view.publication = &indexPlan{grant: grant}
				}
			}
		}
		return fn(&view)
	})
	if p := view.publication; p != nil && len(p.refs) > 0 {
		if view.Config.Index.Embedding.Async {
			view.background.enqueue(func() { view.indexPublished(context.Background()) })
		} else {
			view.indexPublished(ctx)
		}
	}
	return err
}

// Apply freshness and tag restrictions before enqueueing. Detection affects
// review, while authorized indexing always uses masked chunks.
func indexEligible(n Note, cfg config.Config) bool {
	if cfg.Index.Embedding.Mode == "auto" {
		return true
	}
	return n.Freshness == "current" && tagRisk(cfg.Review, n.Tags) == ""
}

func (s *Store) automaticAllowed(n Note, cfg config.Config) bool {
	mode := cfg.Index.Embedding.Mode
	return cfg.Remote == s.Config.Remote && mode != "manual" &&
		s.spaceGrant(n.owner) == s.publication.grant &&
		indexEligible(n, cfg)
}

// Load verified bytes again outside the writer lock. Failures leave the
// original publication searchable and missing chunks resumable by dk index.
func (s *Store) indexPublished(ctx context.Context) {
	o := EmbedOptions{Workers: 1, BatchSize: 8, Rate: 4, Retries: s.Config.Index.Embedding.Retry}
	for refs := range slices.Chunk(s.publication.refs, 8) {
		var notes []Note
		for _, ref := range refs {
			if ctx.Err() != nil {
				return
			}
			n, e := s.Get(ctx, ref.id, "project")
			if e != nil || n.Revision != ref.revision || !s.automaticAllowed(n, s.Config) {
				continue
			}
			notes = append(notes, n)
		}
		if _, err := s.runEmbeddings(ctx, notes, o); err != nil {
			return
		}
	}
}

// WillEmbed previews a draft for human review. Explicit import jobs retain
// their own grant-bound authorization even in manual indexing mode.
func (s *Store) WillEmbed(n Note) bool {
	if s.Queued(n) {
		return true
	}
	mode := s.Config.Index.Embedding.Mode
	return n.Status == "draft" && mode != "manual" && s.Config.Remote.Enabled &&
		s.spaceGrant(n.owner) != "" && s.permitted(n, "embed") &&
		indexEligible(n, s.Config)
}
