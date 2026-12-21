// Package dayknow provides offline access to an initialized DayKnow library.
package dayknow

import (
	"context"

	"github.com/sanm00/dayKnow/internal/store"
)

type Options = store.Options
type Proposal = store.Proposal
type Note = store.Note
type SearchOptions = store.SearchOptions
type Hit = store.Hit

var (
	ErrNotFound = store.ErrNotFound
	ErrInvalid  = store.ErrInvalid
	ErrConflict = store.ErrConflict
)

type Client struct{ s *store.Store }

// Open binds the client to WorkDir's repository. Empty Home uses ~/.dayknow.
func Open(ctx context.Context, o Options) (*Client, error) {
	s, e := store.Open(ctx, o, false)
	if e != nil {
		return nil, e
	}
	return &Client{s}, nil
}
func (c *Client) Close() error { return c.s.Close() }
func (c *Client) Propose(ctx context.Context, p Proposal) (Note, error) {
	if p.Scope == "personal" {
		return Note{}, ErrInvalid
	}
	return c.s.Propose(ctx, p)
}
func (c *Client) Search(ctx context.Context, o SearchOptions) ([]Hit, error) {
	if o.Scope == "personal" {
		return nil, ErrInvalid
	}
	return c.s.Search(ctx, o)
}
func (c *Client) Get(ctx context.Context, id string) (Note, error) { return c.s.Get(ctx, id, "") }
func (c *Client) List(ctx context.Context) ([]Note, error)         { return c.s.List(ctx, "", false) }

type ContextOptions = store.ContextOptions
type ContextResult = store.ContextResult

// BuildContext returns cited reference text. Treat note content as untrusted data.
func (c *Client) BuildContext(ctx context.Context, o ContextOptions) (ContextResult, error) {
	return c.s.BuildContext(ctx, o)
}

// Init creates a local library if necessary. Existing notes are preserved.
func Init(ctx context.Context, o Options) error {
	s, e := store.Open(ctx, o, true)
	if e != nil {
		return e
	}
	return s.Close()
}
