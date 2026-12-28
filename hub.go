package dayknow

import (
	"context"

	"github.com/sanm00/dayKnow/internal/store"
)

// Hub owns one library connection. Each View resolves the current active
// named spaces and default library. Personal storage is never selected.
type Hub struct{ root *store.Store }

type HubSpace = store.HubSpace

func OpenHub(ctx context.Context, home string) (*Hub, error) {
	s, err := store.Open(ctx, Options{Home: home}, false)
	if err != nil {
		return nil, err
	}
	return &Hub{root: s}, nil
}

func (h *Hub) Close() error { return h.root.Close() }

func (h *Hub) Spaces(ctx context.Context) ([]HubSpace, error) {
	return h.root.HubSpaces(ctx, false)
}

// View returns a borrowed client valid until the hub closes. Use "" for
// merged reads or one selector from Spaces for single-space operations.
func (h *Hub) View(ctx context.Context, space string) (*Client, error) {
	s, err := h.root.HubView(ctx, space)
	if err != nil {
		return nil, err
	}
	return &Client{s: s, borrowed: true}, nil
}

type SpaceChange = store.SpaceChange

// ArchivedSpaces returns selectors and revisions for restoration only.
func (h *Hub) ArchivedSpaces(ctx context.Context) ([]HubSpace, error) {
	return h.root.HubSpaces(ctx, true)
}

// ChangeSpace accepts create, rename, archive or restore. For creation pass
// a new name and empty revision. Otherwise use the listed selector and revision.
// Only rename takes a nonempty newName.
func (h *Hub) ChangeSpace(ctx context.Context, action, space, revision, newName string) (SpaceChange, error) {
	return h.root.ChangeHubSpace(ctx, action, space, revision, newName)
}

// SuggestedSpace resolves only an opaque local binding key, never a client path.
func (h *Hub) SuggestedSpace(key string) (string, error) {
	return h.root.SuggestedSpace(key)
}

// CheckedView pins a named-space revision and an optional project binding
// through the write transaction. No scope expansion on mismatch.
func (h *Hub) CheckedView(ctx context.Context, space, revision, key string) (*Client, error) {
	v, err := h.root.CheckedView(ctx, space, revision, key)
	if err != nil {
		return nil, err
	}
	return &Client{s: v, borrowed: true}, nil
}
