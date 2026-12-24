package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/sanm00/dayKnow/internal/remote"
	"github.com/sanm00/dayKnow/internal/search"
)

type EmbedOptions struct {
	FailedOnly                        bool
	Workers, BatchSize, Rate, Retries int
	Progress                          func(EmbedReport)
}

type EmbedReport struct {
	Total    int `json:"total_chunks"`
	Cached   int `json:"cached_chunks"`
	Ready    int `json:"embedded_chunks"`
	Failed   int `json:"failed_chunks"`
	Requests int `json:"requests"`
	Retries  int `json:"retries"`
	Tokens   int `json:"reported_tokens"`
}

func (o EmbedOptions) Validate() error {
	if o.Workers < 1 || o.Workers > 16 || o.BatchSize < 1 || o.BatchSize > 64 || o.Rate < 1 || o.Rate > 100 || o.Retries < 0 || o.Retries > 5 {
		return fmt.Errorf("%w: workers 1..16, batch-size 1..64, rate 1..100, retry 0..5", ErrInvalid)
	}
	return nil
}

type chunkJob struct {
	note         *Note
	text, digest string
}

// The limiter is shared by workers and retries. A provider cooldown affects
// all subsequent requests in this run, not just the worker that saw the 429.
type limiter struct {
	mu       sync.Mutex
	next     time.Time
	interval time.Duration
}

func (l *limiter) wait(ctx context.Context) error {
	for {
		l.mu.Lock()
		delay := time.Until(l.next)
		if delay <= 0 {
			l.next = time.Now().Add(l.interval)
			l.mu.Unlock()
			return ctx.Err()
		}
		l.mu.Unlock()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
	}
}
func (l *limiter) pause(d time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if t := time.Now().Add(d); t.After(l.next) {
		l.next = t
	}
}

type batchResult struct {
	recordErr              error
	size, requests, tokens int
	err                    error
}

func (s *Store) sendBatch(ctx context.Context, jobs []chunkJob, o EmbedOptions, gate *limiter) batchResult {
	result := batchResult{size: len(jobs)}
	input := make([]string, len(jobs))
	for i, j := range jobs {
		input[i] = j.text
	}
	client := remote.Client{Config: s.Config.Remote}
	for attempt := 0; ; attempt++ {
		if e := gate.wait(ctx); e != nil {
			result.err = e
			return result
		}
		// Consent and revisions can change while waiting for a retry.
		if !s.batchAllowed(jobs) {
			result.err = ErrConflict
			return result
		}
		result.requests++
		vectors, tokens, e := client.Batch(s.TrackUsage(ctx), input)
		if e == nil {
			result.tokens = tokens
			result.err = s.saveVectors(ctx, jobs, vectors)
			return result
		}
		var temporary *remote.Transient
		if !errors.As(e, &temporary) || attempt >= o.Retries || temporary.After > 30*time.Second {
			result.err = e
			return result
		}
		gate.pause(max(temporary.After, 250*time.Millisecond<<attempt))
	}
}

// A revoked and renewed grant must not accept a result from a previous
// generation, even if the note and the remote model are still the same.
func (s *Store) batchAllowed(jobs []chunkJob) bool {
	if s.publication != nil {
		cfg, err := s.currentConfig()
		if err != nil {
			return false
		}
		for _, j := range jobs {
			if !s.automaticAllowed(*j.note, cfg) {
				return false
			}
		}
	}
	for _, j := range jobs {
		if !s.allowed(*j.note, "embed") {
			return false
		}
	}
	return true
}

func (s *Store) saveVectors(ctx context.Context, jobs []chunkJob, vectors [][]float64) error {
	return s.mutate(ctx, func() error {
		if !s.batchAllowed(jobs) {
			return ErrConflict
		}
		tx, e := s.db.BeginTx(ctx, nil)
		if e != nil {
			return e
		}
		defer tx.Rollback()
		for i, j := range jobs {
			n := j.note
			b, e := json.Marshal(vectors[i])
			if e != nil {
				return e
			}
			if _, e = tx.ExecContext(ctx, "DELETE FROM failed_chunks WHERE "+failedKey, s.space("embed"), n.owner, n.ID, n.Revision, j.digest); e != nil {
				return e
			}
			if _, e = tx.ExecContext(ctx, "INSERT OR REPLACE INTO vectors VALUES(?,?,?,?,?,?)", s.space("embed"), n.owner, n.ID, n.Revision, j.digest, b); e != nil {
				return e
			}
		}
		return tx.Commit()
	})
}

func (s *Store) EmbedWithOptions(ctx context.Context, scope string, o EmbedOptions) (EmbedReport, error) {
	if e := o.Validate(); e != nil {
		return EmbedReport{}, e
	}
	if e := s.singleTarget(); e != nil {
		return EmbedReport{}, e
	}
	notes, e := s.List(ctx, scope, false)
	if e != nil {
		return EmbedReport{}, e
	}
	return s.runEmbeddings(ctx, notes, o)
}

func (s *Store) runEmbeddings(ctx context.Context, notes []Note, o EmbedOptions) (EmbedReport, error) {
	var report EmbedReport
	var pending []chunkJob
	for i := range notes {
		if ctx.Err() != nil {
			return report, ctx.Err()
		}
		n := &notes[i]
		if !s.allowed(*n, "embed") {
			continue
		}
		seen := map[string]bool{}
		for _, chunk := range search.Chunks(n.Content) {
			digest := hash([]byte(chunk))
			if seen[digest] {
				continue
			}
			seen[digest] = true
			if o.FailedOnly {
				var found bool
				if err := s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM failed_chunks WHERE "+failedKey+")", s.space("embed"), n.owner, n.ID, n.Revision, digest).Scan(&found); err != nil {
					return report, err
				}
				if !found {
					continue
				}
			}
			report.Total++
			_, e := s.vector(ctx, *n, chunk)
			if e == nil {
				report.Cached++
				report.Ready++
				continue
			}
			if !errors.Is(e, sql.ErrNoRows) {
				return report, e
			}
			pending = append(pending, chunkJob{n, chunk, digest})
		}
	}
	if o.Progress != nil {
		o.Progress(report)
	}
	if len(pending) == 0 {
		return report, nil
	}
	runCtx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	gate := &limiter{interval: time.Second / time.Duration(o.Rate)}
	if s.publication != nil {
		gate = &s.background.gate
	}
	work := make(chan []chunkJob)
	results := make(chan batchResult)
	var workers sync.WaitGroup
	for range min(o.Workers, (len(pending)+o.BatchSize-1)/o.BatchSize) {
		workers.Go(func() {
			for batch := range work {
				result := s.sendBatch(runCtx, batch, o, gate)
				if result.err != nil {
					cancel(result.err)
					if result.requests > 0 && ctx.Err() == nil && !errors.Is(result.err, ErrConflict) {
						if err := s.recordFailure(ctx, batch); err != nil {
							result.recordErr = err
						}
					}
				}
				results <- result
				if result.err != nil {
					return
				}
			}
		})
	}
	go func() {
		defer close(work)
		for len(pending) > 0 {
			size := min(o.BatchSize, len(pending))
			select {
			case <-runCtx.Done():
				return
			case work <- pending[:size]:
				pending = pending[size:]
			}
		}
	}()
	go func() { workers.Wait(); close(results) }()

	var recordErr error
	for result := range results {
		report.Requests += result.requests
		report.Retries += max(0, result.requests-1)
		report.Tokens += result.tokens
		if result.err != nil {
			recordErr = errors.Join(recordErr, result.recordErr)
			report.Failed += result.size
		} else {
			report.Ready += result.size
		}
		if o.Progress != nil {
			o.Progress(report)
		}
	}
	report.Failed = report.Total - report.Ready
	if ctx.Err() != nil {
		return report, ctx.Err()
	}
	if first := context.Cause(runCtx); first != nil {
		return report, fmt.Errorf("embedding failed for %d chunks: %w", report.Failed, errors.Join(first, recordErr))
	}
	return report, nil
}

const failedKey = "space=? AND owner=? AND id=? AND revision=? AND chunk=?"

// Record only attempted batches, never the remaining unsubmitted queue.
func (s *Store) recordFailure(ctx context.Context, jobs []chunkJob) error {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	for _, j := range jobs {
		n := j.note
		if !s.allowed(*n, "embed") {
			continue
		}
		if _, e = tx.ExecContext(ctx, "INSERT OR IGNORE INTO failed_chunks VALUES(?,?,?,?,?)", s.space("embed"), n.owner, n.ID, n.Revision, j.digest); e != nil {
			return e
		}
	}
	return tx.Commit()
}
