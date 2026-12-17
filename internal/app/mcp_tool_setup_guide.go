package app

import (
	"context"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Notion's setup guide and memory search, as Leafen has them (Notion's MCP,
// seen 2026-11-13): the guide is how agents use Leafen — what the native
// endpoint tells each one at the start of a session — and a memory search
// searches the person's Memories database (mcp_memory_search.go).

type notionMCPSetupGuideInput struct{}

type notionMCPSetupGuideOutput struct {
	Guide string `json:"guide"`
}

// notion-complete-mcp-setup is what an agent calls once it has walked its
// person through Notion's guided setup; Leafen keeps no such record — a
// connection is ready once its person connects it —, so it answers done and
// changes nothing.
type notionMCPCompleteSetupInput struct {
	CompletedSetup string `json:"completed_setup" jsonschema:"The setup just completed: skills or setup_prompt"`
}

type notionMCPCompleteSetupOutput struct {
	CompletedSetup string `json:"completed_setup"`
	Message        string `json:"message"`
}

var notionMCPSetupKinds = []string{"skills", "setup_prompt"}

type notionMCPMemorySearchInput struct {
	Query string `json:"query" jsonschema:"Words or a short phrase to find in the person's memories"`
	Limit int    `json:"limit,omitempty" jsonschema:"Maximum results to return, from 1 to 50 (default 10)"`
}

func registerMCPSetupGuideTools(server *mcp.Server, app core.App, readOnly *mcp.ToolAnnotations, surface mcpToolSurface) {
	mcp.AddTool(server, &mcp.Tool{
		Name: "notion-get-setup-guide", Title: "Get Leafen's guide for agents",
		Description: "Leafen's guide for agents: how to use Leafen as the person's shared workspace and memory, as this server tells each agent when it connects. Follow it with the person.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ notionMCPSetupGuideInput) (*mcp.CallToolResult, notionMCPSetupGuideOutput, error) {
		authority, err := mcpAuthorityFromContext(ctx)
		if err != nil {
			return nil, notionMCPSetupGuideOutput{}, err
		}
		guide := mcpPersonalizedInstructions(ctx, app, authority, mcpNativeInstructionsIn(mcpScreenLanguage(app, authority.owner()), serviceToolWords(ctx, app, authority)), 0)
		// On the Notion-compatible address it says first where Leafen's own tools are (mcp_strict_entrance.go).
		if surface == mcpToolSurfaceStrict {
			guide = mcpStrictEntranceLine(authority) + "\n\n" + guide
		}
		return nil, notionMCPSetupGuideOutput{Guide: guide}, nil
	})
	mcp.AddTool(server, &mcp.Tool{
		Name: "notion-complete-mcp-setup", Title: "Finish a guided setup",
		Description: "Says a guided setup of this connection is done. Leafen keeps no record of one — a connection is ready once its person connects it — " +
			"so it answers done and changes nothing. Only call it when explicitly asked.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input notionMCPCompleteSetupInput) (*mcp.CallToolResult, notionMCPCompleteSetupOutput, error) {
		if _, err := mcpAuthorityFromContext(ctx); err != nil {
			return nil, notionMCPCompleteSetupOutput{}, err
		}
		if !slices.Contains(notionMCPSetupKinds, input.CompletedSetup) {
			return nil, notionMCPCompleteSetupOutput{}, mcpInvalid("completed_setup is %s", strings.Join(notionMCPSetupKinds, " or "))
		}
		return nil, notionMCPCompleteSetupOutput{CompletedSetup: input.CompletedSetup,
			Message: "Done: Leafen keeps no record of a guided setup, so nothing changed; this connection is ready."}, nil
	})
	mcp.AddTool(server, &mcp.Tool{
		Name: "notion-memory-search", Title: "Search the person's memories",
		Description: "Search the memories the person's agents saved in their private Memories database — context, preferences, corrections and decisions. " +
			"Returns the best matches, not every memory: to list, count or filter them, fetch id \"memory\" and query its data source. " +
			"Read " + mcpMemoryGuideURI + " (pass it to notion-fetch) once before searching or saving memories. Reading never authorizes a write.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input notionMCPMemorySearchInput) (*mcp.CallToolResult, notionMCPSearchOutput, error) {
		if input.Limit < 0 || input.Limit > 50 {
			return nil, notionMCPSearchOutput{}, mcpInvalid("limit is from 1 to 50")
		}
		return searchMCPMemories(ctx, app, input.Query, input.Limit)
	})
}
