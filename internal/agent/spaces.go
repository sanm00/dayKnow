package agent

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	dk "github.com/sanm00/dayKnow"
)

func (s *session) canManage() bool {
	return s.Hub && !s.ReadOnly && !s.NoSpaceManagement
}

func (s *session) registerSpaces() {
	opts := []mcp.ToolOption{mcp.WithReadOnlyHintAnnotation(true), mcp.WithOpenWorldHintAnnotation(false)}
	if !s.ReadOnly {
		opts = append(opts, mcp.WithString("project", mcp.Description("Opaque project key from dk status --project --json. Never pass a path.")))
	}
	if s.canManage() {
		opts = append(opts, mcp.WithBoolean("archived", mcp.Description("True lists only archived names and revisions for restore.")))
	}
	s.register("list_spaces", "List default storage and active named spaces. Copy space exactly. Use writable for knowledge and manageable for space changes.", s.listSpaces, opts...)
	if !s.canManage() {
		return
	}

	for action, desc := range map[string]string{
		"create":  "Create a new named space for a clearly identified project. Check active and archived spaces first.",
		"rename":  "Rename an active named space only on explicit user request. Retains its notes and grants.",
		"archive": "Archive an active named space only on explicit user request. Hides it from all clients until restored.",
		"restore": "Restore a named space only on explicit user request. Use list_spaces with archived=true. Existing permissions resume.",
	} {
		fields := []mcp.ToolOption{mcp.WithReadOnlyHintAnnotation(false), mcp.WithOpenWorldHintAnnotation(false), mcp.WithDestructiveHintAnnotation(action != "create")}
		if action == "create" {
			fields = append(fields, mcp.WithString("name", mcp.Required(), mcp.Description("New project name, never a path or reserved selector.")))
		} else {
			fields = append(fields, mcp.WithString("space", mcp.Required(), mcp.Description("Exact manageable selector from list_spaces.")), mcp.WithString("revision", mcp.Required(), mcp.Description("Current space revision from the same list_spaces row.")))
			if action == "rename" {
				fields = append(fields, mcp.WithString("new_name", mcp.Required()))
			}
		}
		s.register(action+"_space", desc, func(ctx context.Context, r request) (any, error) {
			for _, value := range r.GetArguments() {
				if str, ok := value.(string); !ok || str == "" {
					return nil, dk.ErrInvalid
				}
			}
			target := r.GetString("space", "")
			if action == "create" {
				target = r.GetString("name", "")
			}
			return s.hub.ChangeSpace(ctx, action, target, r.GetString("revision", ""), r.GetString("new_name", ""))
		}, fields...)
	}
}

func (s *session) listSpaces(ctx context.Context, r request) (any, error) {
	list := s.hub.Spaces
	if v, provided := r.GetArguments()["archived"]; provided {
		archived, ok := v.(bool)
		if !ok || !s.canManage() {
			return nil, dk.ErrInvalid
		}
		if archived {
			list = s.hub.ArchivedSpaces
		}
	}
	spaces, err := list(ctx)
	if err != nil {
		return nil, err
	}
	type entry struct {
		dk.HubSpace
		Writable   bool `json:"writable"`
		Manageable bool `json:"manageable"`
	}
	out := make([]entry, 0, len(spaces))
	for _, item := range spaces {
		out = append(out, entry{item, !s.ReadOnly && !item.Archived, s.canManage() && item.Source != "global"})
	}
	result := map[string]any{"items": out}
	if raw, ok := r.GetArguments()["project"]; ok {
		key, valid := raw.(string)
		if !valid || key == "" || s.ReadOnly || r.GetBool("archived", false) {
			return nil, dk.ErrInvalid
		}
		suggestion, err := s.hub.SuggestedSpace(key)
		if err != nil {
			return nil, err
		}
		for _, item := range out {
			if suggestion == item.Space && item.Writable {
				result["suggested_space"] = suggestion
			}
		}
	}
	return result, nil
}
