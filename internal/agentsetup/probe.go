package agentsetup

import (
	"context"
	"slices"
	"time"

	"github.com/mark3labs/mcp-go/client"
	"github.com/mark3labs/mcp-go/client/transport"
	"github.com/mark3labs/mcp-go/mcp"
)

// Probe only our own executable and caller-selected arguments. Never run a
// command taken from a client file or issue a tools/call against the library.
func Probe(parent context.Context, trusted Server, readOnly bool) error {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()
	stdio := transport.NewStdio(trusted.Command, nil, trusted.Args...)
	if err := stdio.Start(ctx); err != nil {
		return err
	}
	c := client.NewClient(stdio)
	defer c.Close()
	var req mcp.InitializeRequest
	req.Params.ProtocolVersion = mcp.LATEST_PROTOCOL_VERSION
	req.Params.ClientInfo = mcp.Implementation{Name: "dayknow-doctor", Version: "1"}
	info, err := c.Initialize(ctx, req)
	if err != nil {
		return err
	}
	if info.ServerInfo.Name != "dayknow" {
		return invalid
	}
	response, err := c.ListTools(ctx, mcp.ListToolsRequest{})
	if err != nil {
		return err
	}
	expected := []string{"get_context", "get_knowledge", "get_links", "list_knowledge", "search_knowledge"}
	if !readOnly {
		expected = append(expected, "propose_knowledge", "propose_update")
	}
	var names []string
	for _, t := range response.Tools {
		names = append(names, t.Name)
	}
	slices.Sort(names)
	slices.Sort(expected)
	if !slices.Equal(names, expected) {
		return invalid
	}
	return nil
}
