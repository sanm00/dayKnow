package agent

import (
	"context"
	"fmt"
	"os"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	dk "github.com/sanm00/dayKnow"
)

type Permissions struct {
	Hub, ReadOnly, NoSpaceManagement, AllowHybrid, AllowRerank bool
}

type request = mcp.CallToolRequest
type handler func(context.Context, *dk.Client, request) (any, error)

type session struct {
	Permissions
	fixed *dk.Client
	hub   *dk.Hub
	srv   *server.MCPServer
}

func Serve(ctx context.Context, opts dk.Options, permissions Permissions) error {
	s := &session{Permissions: permissions}
	if opts.IncludePersonal || s.AllowRerank && !s.AllowHybrid {
		return dk.ErrInvalid
	}
	var err error
	if s.Hub {
		if opts.AllSpaces || opts.IncludeDefault || len(opts.Spaces) > 0 || opts.WorkDir != "" {
			return dk.ErrInvalid
		}
		s.hub, err = dk.OpenHub(ctx, opts.Home)
		if err != nil {
			return err
		}
		defer s.hub.Close()
	} else {
		opts.RequireRegistered = true
		s.fixed, err = dk.Open(ctx, opts)
		if err != nil {
			return err
		}
		defer s.fixed.Close()
		s.ReadOnly = s.ReadOnly || opts.AllSpaces || len(opts.Spaces) != 1 || opts.IncludeDefault
	}
	s.srv = server.NewMCPServer("dayknow", dk.Version, server.WithToolCapabilities(false), server.WithInstructions(s.instructions()))
	if s.Hub {
		s.registerSpaces()
	}
	s.registerTools()
	return server.NewStdioServer(s.srv).Listen(ctx, os.Stdin, os.Stdout)
}

func (s *session) add(name, desc string, fn handler, opts ...mcp.ToolOption) {
	write := name == "propose_knowledge" || name == "propose_update"
	if s.Hub {
		fields := []mcp.PropertyOption{mcp.Description("Exact space selector from list_spaces. Omit for merged reads.")}
		if write {
			fields = append(fields, mcp.Required())
		}
		opts = append(opts, mcp.WithString("space", fields...))
	}
	// A search with outbound permissions can transmit data and incur cost.
	remote := s.AllowHybrid && (name == "get_context" || name == "search_knowledge")
	if !write && !remote {
		opts = append(opts, mcp.WithReadOnlyHintAnnotation(true), mcp.WithOpenWorldHintAnnotation(false))
	}
	s.register(name, desc, func(ctx context.Context, r request) (any, error) {
		client := s.fixed
		if s.Hub {
			var err error
			client, err = s.selectView(ctx, r, write)
			if err != nil {
				return nil, err
			}
		} else if _, ok := r.GetArguments()["space"]; ok {
			return nil, fmt.Errorf("%w: space requires a hub connection", dk.ErrInvalid)
		}
		v, err := fn(ctx, client, r)
		if n, ok := v.(dk.Note); s.Hub && write && ok {
			n.Space = r.GetString("space", "")
			v = n
		}
		return v, err
	}, opts...)
}

func (s *session) register(name, desc string, fn func(context.Context, request) (any, error), opts ...mcp.ToolOption) {
	tool := mcp.NewTool(name, append(opts, mcp.WithDescription(desc))...)
	s.srv.AddTool(tool, func(ctx context.Context, r request) (*mcp.CallToolResult, error) {
		if s.Hub {
			if r.GetRawArguments() != nil && r.GetArguments() == nil {
				return mcp.NewToolResultError("expected an argument object"), nil
			}
			// MCP schema is advisory. Never interpret a misspelled filter
			// or an invalid selector as permission to search all spaces.
			for k := range r.GetArguments() {
				if _, ok := tool.InputSchema.Properties[k]; !ok {
					return mcp.NewToolResultError("unknown tool argument"), nil
				}
			}
		}
		v, err := fn(ctx, r)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return mcp.NewToolResultJSON(v)
	})
}

func (s *session) selectView(ctx context.Context, r request, write bool) (*dk.Client, error) {
	_, provided := r.GetArguments()["space"]
	space := r.GetString("space", "")
	if (provided || write) && space == "" {
		return nil, fmt.Errorf("%w: choose one space from list_spaces", dk.ErrInvalid)
	}
	return s.hub.View(ctx, space)
}
