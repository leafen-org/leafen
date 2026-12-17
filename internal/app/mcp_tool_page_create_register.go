package app

import (
	"context"
	"slices"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// leafenMCPCreatePagesInput is the Leafen-native endpoint's create: a new
// page's <unknown url="…"/> line moves a database's item into it only with
// leave_database (the rule notion-move-pages keeps there, 2026-11-16: an
// item leaves its database only when the call says so, its values kept
// should it go back). The Notion-compatible endpoint moves it as Notion's
// MCP does (seen 2026-11-17), its answer saying so (mcpCreatePageMovesOf).
type leafenMCPCreatePagesInput struct {
	Parent        notionMCPCreatePagesParent      `json:"parent,omitempty" jsonschema:"Parent page, database, data source or team; left out, the pages are private ones at the top of the workspace (workspace_id's, where this connection reaches several)"`
	Pages         []notionMCPCreatePageDefinition `json:"pages" jsonschema:"One to 100 pages under the parent, made in their order"`
	AllowAsync    *bool                           `json:"allow_async,omitempty" jsonschema:"Changes nothing: the pages are made within the call"`
	CreationMode  string                          `json:"creation_mode,omitempty" jsonschema:"draft makes private pages, as leaving the parent out does; not with a parent"`
	LeaveDatabase bool                            `json:"leave_database,omitzero" jsonschema:"true to let an <unknown url=\"…\"/> line move a database's item out of its database into the new page, as a page of its own; without it such a call is refused and nothing is made"`
	Position      *notionMCPInsertPosition        `json:"position,omitempty" jsonschema:"Only with a page_id parent: where the pages go in its content, in the order given; at its end when left out"`
}

func registerMCPPageCreateTool(server *mcp.Server, app core.App, surface mcpToolSurface) {
	tool := &mcp.Tool{
		Name: "notion-create-pages", Title: "Create Leafen pages",
		Description: notionPageMarkdownSpecRule + " Create one to 100 pages with title and optional Markdown under one parent: a page, or a database or data source to add them as its rows (entries), their values in properties. " +
			"Under a page they're made together or not at all; a database's one by one, in order, and a call stopped part way answers which were made and which weren't. " +
			"A page's title goes in properties, not in content: a first line that is the content's only first-level heading (# …), with more after it, " +
			"is taken as the title line: it isn't kept in the body, and it titles a page under a page given no title.",
	}
	if surface == mcpToolSurfaceNative {
		tool.InputSchema = mcpNativeCreatePagesSchema()
		tool.Description += " A line <unknown url=\"…\"/> naming a page here moves it into the new page, a database's item only " +
			"with leave_database, its values kept should it go back."
		mcp.AddTool(server, tool, func(ctx context.Context, request *mcp.CallToolRequest, input leafenMCPCreatePagesInput) (*mcp.CallToolResult, notionMCPCreatePagesOutput, error) {
			pages := slices.Clone(input.Pages)
			for index := range pages {
				pages[index].rowsStay = !input.LeaveDatabase
			}
			result, output, err := createMCPPagesLooked(ctx, request, app, notionMCPCreatePagesInput{
				Parent: input.Parent, Pages: pages, AllowAsync: input.AllowAsync, CreationMode: input.CreationMode, Position: input.Position,
			})
			return result, output, mcpNamedRefusal(ctx, app, err, mcpPage(input.Parent.PageID), mcpDatabase(input.Parent.DatabaseID))
		})
		return
	}
	tool.InputSchema = mcpNotionCreatePagesSchema()
	mcp.AddTool(server, tool, func(ctx context.Context, request *mcp.CallToolRequest, input notionMCPCreatePagesInput) (*mcp.CallToolResult, notionMCPCreatePagesOutput, error) {
		result, output, err := createMCPPagesLooked(ctx, request, app, input)
		return result, output, mcpNamedRefusal(ctx, app, err, mcpPage(input.Parent.PageID), mcpDatabase(input.Parent.DatabaseID))
	})
}
