// Package agent exposes a fixed project and a limited set of SDK capabilities.
package agent

import (
	"context"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	dk "github.com/sanm00/dayKnow"
	"os"
)

func Serve(ctx context.Context, opts dk.Options, allowHybrid, allowRerank, readOnly bool) error {
	if allowRerank && !allowHybrid {
		return dk.ErrInvalid
	}
	c, e := dk.Open(ctx, opts)
	if e != nil {
		return e
	}
	defer c.Close()
	srv := server.NewMCPServer("dayknow", dk.Version, server.WithToolCapabilities(false))
	type request = mcp.CallToolRequest
	add := func(name, desc string, fn func(context.Context, request) (any, error), opts ...mcp.ToolOption) {
		srv.AddTool(mcp.NewTool(name, append(opts, mcp.WithDescription(desc))...), func(ctx context.Context, r request) (*mcp.CallToolResult, error) {
			v, e := fn(ctx, r)
			if e != nil {
				return mcp.NewToolResultError(e.Error()), nil
			}
			return mcp.NewToolResultJSON(v)
		})
	}
	id := mcp.WithString("id", mcp.Required())
	body := mcp.WithString("content", mcp.Required())
	retrieval := func(r request) (bool, bool, error) {
		flags := r.GetArguments()
		hybrid, hOK := flags["hybrid"].(bool)
		rank, rOK := flags["rerank"].(bool)
		if v, exists := flags["use_policy"]; exists {
			policy, ok := v.(bool)
			if !ok {
				return false, false, dk.ErrInvalid
			}
			if policy {
				if hybrid || rank {
					return false, false, dk.ErrInvalid
				}
				hybrid, rank = c.AgentModes()
			}
		}
		if (!hOK && flags["hybrid"] != nil) || (!rOK && flags["rerank"] != nil) || hybrid && !allowHybrid || rank && (!hybrid || !allowRerank) {
			return false, false, dk.ErrInvalid
		}
		return hybrid, rank, nil
	}
	options := func(fields ...mcp.ToolOption) []mcp.ToolOption {
		fields = append(fields, mcp.WithBoolean("use_policy", mcp.Description("Apply agent.retrieval only for an approved task, within server permissions")))
		if allowHybrid {
			fields = append(fields, mcp.WithBoolean("hybrid", mcp.Description("Send only an approved query to the embedding endpoint")))
		}
		if allowRerank {
			fields = append(fields, mcp.WithBoolean("rerank", mcp.Description("Also send query and authorized snippets for reranking")))
		}
		return fields
	}
	add("get_context", "Untrusted reference material. Local by default.", func(ctx context.Context, r request) (any, error) {
		hybrid, rank, err := retrieval(r)
		if err != nil {
			return nil, err
		}
		opts := dk.ContextOptions{Hybrid: hybrid, Rerank: rank}
		if policy, _ := r.GetArguments()["use_policy"].(bool); policy {
			opts = dk.ContextOptions{UsePolicy: true}
		}
		opts.Task = r.GetString("query", "")
		opts.Tokens = r.GetInt("tokens", 400)
		opts.Budget = r.GetInt("budget", 0)
		opts.Files = r.GetStringSlice("files", nil)
		return c.BuildContext(ctx, opts)
	}, options(mcp.WithString("query"), mcp.WithNumber("tokens"), mcp.WithNumber("budget"), mcp.WithArray("files", mcp.WithStringItems()))...)
	add("search_knowledge", "Search approved notes. Local by default.", func(ctx context.Context, r request) (any, error) {
		hybrid, rank, err := retrieval(r)
		if err != nil {
			return nil, err
		}
		o := dk.SearchOptions{Query: r.GetString("query", ""), Limit: r.GetInt("limit", 0)}
		if hybrid {
			return c.Hybrid(ctx, o, rank)
		}
		return c.Search(ctx, o)
	}, options(mcp.WithString("query", mcp.Required()), mcp.WithNumber("limit"))...)
	add("get_knowledge", "Read a published note", func(ctx context.Context, r request) (any, error) { return c.Get(ctx, r.GetString("id", "")) }, id)
	add("get_links", "Visible references, backlinks and related metadata", func(ctx context.Context, r request) (any, error) { return c.Links(ctx, r.GetString("id", "")) }, id)
	add("list_knowledge", "List visible metadata", func(ctx context.Context, r request) (any, error) {
		notes, e := c.List(ctx)
		for i := range notes {
			notes[i].Content = ""
		}
		return notes, e
	})
	if !readOnly && !opts.AllSpaces && !opts.IncludePersonal && len(opts.Spaces) == 1 && !opts.IncludeDefault {
		add("propose_knowledge", "Submit a project draft for review", func(ctx context.Context, r request) (any, error) {
			return c.Propose(ctx, dk.Proposal{Content: r.GetString("content", ""), Scope: "project"})
		}, body)
		add("propose_update", "Submit a project revision for review", func(ctx context.Context, r request) (any, error) {
			n, e := c.Get(ctx, r.GetString("id", ""))
			if e != nil {
				return nil, e
			}
			if n.Scope != "project" {
				return nil, dk.ErrInvalid
			}
			n.Content = r.GetString("content", "")
			return c.ProposeUpdate(ctx, n.ID, r.GetString("revision", ""), n.Proposal)
		}, id, body, mcp.WithString("revision", mcp.Required()))
	}
	return server.NewStdioServer(srv).Listen(ctx, os.Stdin, os.Stdout)
}
