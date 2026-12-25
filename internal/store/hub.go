package store

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/sanm00/dayKnow/internal/privacy"
)

// HubSpace separates the tool selector from the citation's source. The
// physical default library and a named space called "default" are distinct.
type HubSpace struct {
	Space    string `json:"space"`
	Source   string `json:"source"`
	Revision string `json:"revision,omitempty"`
	Archived bool   `json:"archived"`
}

func hubSelector(name string) string {
	if name == "default" || name == "global" || name == "personal" || strings.HasPrefix(name, "space=") {
		return "space=" + name
	}
	return name
}

// Keep sensitive names out of selectors, receipts and citations. Reserve
// the alias namespace even for existing CLI spaces with alias-shaped names.
func isSpaceAlias(name string) bool {
	suffix, ok := strings.CutPrefix(name, "masked-")
	return ok && validID.MatchString(suffix)
}

func agentSpaceName(key, name string) string {
	if isSpaceAlias(name) || privacy.Sensitive(name) {
		return "masked-" + hash([]byte("agent-space/" + key))[:32]
	}
	return name
}

func namedHubSpace(key string, v entry) HubSpace {
	name := agentSpaceName(key, v.Name)
	return HubSpace{Space: hubSelector(name), Source: "space=" + name, Archived: v.Archived,
		Revision: hash([]byte(fmt.Sprintf("%s:%d:%t:%s", key, v.Generation, v.Archived, v.Name)))}
}

// HubView takes a fresh, immutable snapshot. Never send a tool argument
// through the CLI selector parser, which also accepts arbitrary Git paths.
func (s *Store) HubView(ctx context.Context, space string) (*Store, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	view := *s
	view.keys = nil
	view.catalogOnly = true
	if err := view.selectSpaces(ctx, Options{AllSpaces: true}); err != nil {
		return nil, err
	}
	if space == "" {
		view.merged = true
		return &view, nil
	}
	for _, key := range view.keys {
		selector := "default"
		if key != "global" {
			selector = hubSelector(agentSpaceName(key, view.targets[key].name))
		}
		if selector == space {
			return view.Owner(Note{owner: key})
		}
	}
	return nil, fmt.Errorf("%w: choose an active space from list_spaces", ErrInvalid)
}

// HubSpaces lists only the visible source identifiers, without inspecting
// drafts, deleted notes, file paths or per-space statistics.
func (s *Store) HubSpaces(ctx context.Context, archived bool) ([]HubSpace, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	c, err := s.catalog()
	if err != nil {
		return nil, err
	}
	result := make([]HubSpace, 0, len(c)+1)
	for key, v := range c {
		if v.Archived == archived {
			result = append(result, namedHubSpace(key, v))
		}
	}
	slices.SortFunc(result, func(a, b HubSpace) int { return strings.Compare(a.Source, b.Source) })
	if !archived {
		result = append(result, HubSpace{Space: "default", Source: "global"})
	}
	return result, nil
}
