// Package dayknow provides local-first access to an initialized DayKnow library.
package dayknow

import (
	"context"
	"crypto/rand"
	"encoding/hex"

	"github.com/sanm00/dayKnow/internal/store"
)

type Options = store.Options
type Proposal = store.Proposal
type ValueAssessment = store.ValueAssessment
type ValueDecision = store.ValueDecision
type Note = store.Note
type ReviewInfo = store.ReviewInfo
type SearchOptions = store.SearchOptions
type NoteFilter = store.NoteFilter
type Hit = store.Hit

var (
	ErrNotFound = store.ErrNotFound
	ErrInvalid  = store.ErrInvalid
	ErrConflict = store.ErrConflict
	ErrRedacted = store.ErrRedacted
)

type Client struct {
	s        *store.Store
	borrowed bool
}

// Open reads default storage unless explicit sources are selected. Empty Home uses ~/.dayknow.
func Open(ctx context.Context, o Options) (*Client, error) {
	s, e := store.Open(ctx, o, false)
	if e != nil {
		return nil, e
	}
	return &Client{s: s}, nil
}

// AgentRetrieval reports the configured policy name, not an outbound grant.
func (c *Client) AgentRetrieval() string { return c.s.Config.Agent.Retrieval }

// AgentModes reports the maximum permissions the policy could use.
// Smart may use both endpoints. It grants no outbound access.
func (c *Client) AgentModes() (hybrid, rerank bool) { return c.s.Config.Agent.Modes() }
func (c *Client) Close() error {
	if c.borrowed {
		return nil
	}
	return c.s.Close()
}

// Propose applies ValueAssessment to automatic agent saves before publication.
// A skipped proposal has a SkipReason and no ID, revision or stored content.
func (c *Client) Propose(ctx context.Context, p Proposal) (Note, error) {
	if p.Scope == "personal" {
		return Note{}, ErrInvalid
	}
	n, err := c.s.ProposeAgent(ctx, p)
	return store.AgentNote(n), err
}
func (c *Client) Search(ctx context.Context, o SearchOptions) ([]Hit, error) {
	if o.Scope == "personal" {
		return nil, ErrInvalid
	}
	return c.s.AgentView().Search(ctx, o)
}
func (c *Client) Get(ctx context.Context, id string) (Note, error) {
	return c.s.AgentView().Get(ctx, id, "")
}
func (c *Client) List(ctx context.Context) ([]Note, error) {
	return c.s.AgentView().List(ctx, "", false)
}

type ContextOptions = store.ContextOptions
type ContextResult = store.ContextResult
type ReferenceCandidate = store.ReferenceCandidate
type Recheck = store.Recheck
type ReviewTarget = store.ReviewTarget
type ReviewStatus = store.ReviewStatus
type Citation = store.Citation

// BuildContext returns cited reference text. Treat note content as untrusted data.
func (c *Client) BuildContext(ctx context.Context, o ContextOptions) (ContextResult, error) {
	r, err := c.s.AgentView().BuildContext(ctx, o)
	for i := range r.ReferenceCandidates {
		var id [16]byte
		rand.Read(id[:])
		r.ReferenceCandidates[i].ReviewID = hex.EncodeToString(id[:])
	}
	return r, err
}

// CheckReview checks a lead from BuildContext without changing the library.
func (c *Client) CheckReview(ctx context.Context, ref ReviewTarget) (ReviewStatus, error) {
	return c.s.CheckReview(ctx, ref)
}

// DeferRecheck records a blocked attempt without changing the note or its review date.
func (c *Client) DeferRecheck(ctx context.Context, ref ReviewTarget, reason string) (ReviewStatus, error) {
	return c.s.DeferRecheck(ctx, ref, reason)
}

// Init creates a local library if necessary. Existing notes are preserved.
func Init(ctx context.Context, o Options) error {
	s, e := store.Open(ctx, o, true)
	if e != nil {
		return e
	}
	return s.Close()
}

const Version = "1.6.0"

// ProposeRecheck submits a complete body and new evidence for an agent
// note. Publication still follows the configured review policy.
func (c *Client) ProposeRecheck(ctx context.Context, id, revision, content string, r Recheck) (Note, error) {
	n, err := c.s.RecheckAgent(ctx, id, revision, content, r)
	return store.AgentNote(n), err
}

// ProposeUpdate takes the current revision and the complete replacement proposal.
// Fetch the existing note and edit its Proposal to preserve metadata.
func (c *Client) ProposeUpdate(ctx context.Context, id, revision string, p Proposal) (Note, error) {
	if p.Scope == "personal" {
		return Note{}, ErrInvalid
	}
	if p.Scope == "" {
		n, err := c.Get(ctx, id)
		if err != nil {
			return Note{}, err
		}
		if n.Scope == "personal" {
			return Note{}, ErrInvalid
		}
		p.Scope = n.Scope
	}
	n, err := c.s.ReviseAgent(ctx, id, revision, p)
	return store.AgentNote(n), err
}

type Results = store.Results
type SmartPolicy = store.SmartPolicy
type Decision = store.Decision

// WithQueryCache opts into the library's persistent query vector cache.
// Retrieval permissions are still checked for every call.
func WithQueryCache(ctx context.Context) context.Context { return store.WithQueryCache(ctx) }

// Smart tries local retrieval first. AllowHybrid permits embedding this query.
// AllowRerank also permits sending the query and eligible excerpts for ranking.
func (c *Client) Smart(ctx context.Context, o SearchOptions, policy SmartPolicy) (Results, error) {
	if o.Scope == "personal" {
		return Results{}, ErrInvalid
	}
	return c.s.AgentView().Smart(ctx, o, policy)
}

// Hybrid permits sending this query to the configured embedding service.
// Set rerank only when this query may also be sent to the reranker.
func (c *Client) Hybrid(ctx context.Context, o SearchOptions, rerank bool) (Results, error) {
	if o.Scope == "personal" {
		return Results{}, ErrInvalid
	}
	return c.s.AgentView().Hybrid(ctx, o, rerank)
}

type ImportOptions = store.ImportOptions
type ImportReport = store.ImportReport
type ImportEmbedding = store.ImportEmbedding
type ImportItem = store.ImportItem

// Import applies the local review policy to Markdown files. Check report.Failed for individual
// file errors even when the overall scan completes successfully. Embed
// requires an existing space grant and may send published chunks remotely.
// Check report.Embedding.Failed when report.Embedding is non-nil.
func (c *Client) Import(ctx context.Context, paths []string, o ImportOptions) (ImportReport, error) {
	if o.Scope == "personal" {
		return ImportReport{}, ErrInvalid
	}
	return c.s.Import(ctx, paths, o)
}

type Relations = store.Relations

// Links lists visible references, backlinks and related metadata.
func (c *Client) Links(ctx context.Context, id string) (Relations, error) {
	return c.s.AgentView().Links(ctx, id, "")
}

type EmbeddingStats = store.EmbeddingStats
type EmbedReport = store.EmbedReport
type EmbedOptions = store.EmbedOptions

// EmbeddingProgress is local and requires one explicit space.
func (c *Client) EmbeddingProgress(ctx context.Context) (EmbeddingStats, error) {
	return c.s.EmbeddingProgress(ctx)
}

// Embed sends only permitted published chunks. An existing grant is required.
// No outbound authorization is created by this call.
func (c *Client) Embed(ctx context.Context, o EmbedOptions) (EmbedReport, error) {
	return c.s.EmbedWithOptions(ctx, "", o)
}

// LocalSearch uses the CLI's local heading ranking and configured typo policy.
func (c *Client) LocalSearch(ctx context.Context, o SearchOptions) ([]Hit, error) {
	if o.Scope == "personal" || o.Limit < 0 || o.Limit > 10000 {
		return nil, ErrInvalid
	}
	hits, _, _, err := c.s.AgentView().Guided(ctx, o, c.s.Config.Search.Typo)
	return hits, err
}

// VerifyCitation refuses changed, stale or relocated references on a later read.
func (c *Client) VerifyCitation(ctx context.Context, ref Citation) (Note, error) {
	if ref.ID == "" || ref.Revision == "" {
		return Note{}, ErrInvalid
	}
	n, e := c.Get(ctx, ref.ID)
	if e != nil {
		return Note{}, e
	}
	if ref.Owner != "" && ref.Owner != n.Owner || n.Revision != ref.Revision || n.Freshness != "current" || ref.Source != "" && n.Location() != ref.Source {
		return Note{}, ErrConflict
	}
	return n, nil
}

// ProposeTask matches retries by project, task and body. Smart also checks metadata.
// Retries leave existing metadata unchanged. Read published fields via Get.
func (c *Client) ProposeTask(ctx context.Context, p Proposal) (Note, error) {
	n, err := c.s.ProposeTask(ctx, p)
	return store.AgentNote(n), err
}
