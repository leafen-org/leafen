package app

import (
	"context"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// notion-page-view answers as Notion's does (seen 2026-12-09): what to show,
// {"kind":"notion_page","page_id":"<32 hex>","handoff":"prepare"} for a page
// or database, the workspace's start without page_id — the client showing
// it. Leafen's answer says beside it the address that opens it in Leafen,
// and its title.

type notionMCPPageViewInput struct {
	PageID string `json:"page_id,omitempty" jsonschema:"A page or database ID or address to open; left out, the workspace's start"`
}

type notionMCPPageViewOutput struct {
	Kind    string `json:"kind"`
	PageID  string `json:"page_id,omitempty"`
	Handoff string `json:"handoff"`
	URL     string `json:"url,omitempty"`
	Title   string `json:"title,omitempty"`
}

const (
	notionMCPPageViewPage      = "notion_page"
	notionMCPPageViewWorkspace = "workspace_dashboard"
	notionMCPPageViewHandoff   = "prepare"
)

func registerMCPPageViewTool(server *mcp.Server, app core.App, readOnly *mcp.ToolAnnotations) {
	mcp.AddTool(server, &mcp.Tool{
		Name: "notion-page-view", Title: "Open a Leafen page",
		Description: "Show the person a page or database, or the workspace's start without page_id: the answer names it for the client to show " +
			"(kind, page_id, handoff), and url is the address that opens it in Leafen. It changes nothing.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input notionMCPPageViewInput) (*mcp.CallToolResult, notionMCPPageViewOutput, error) {
		return viewMCPPage(ctx, app, input)
	})
}

func viewMCPPage(ctx context.Context, app core.App, input notionMCPPageViewInput) (*mcp.CallToolResult, notionMCPPageViewOutput, error) {
	authority, err := mcpAuthorityFromContext(ctx)
	if err != nil {
		return nil, notionMCPPageViewOutput{}, err
	}
	if strings.TrimSpace(input.PageID) == "" {
		address, err := mcpServerURL(authority.Resource, "/")
		if err != nil {
			return nil, notionMCPPageViewOutput{}, failedBecause(errMCPToolFailed, err)
		}
		return nil, notionMCPPageViewOutput{Kind: notionMCPPageViewWorkspace, Handoff: notionMCPPageViewHandoff, URL: address}, nil
	}
	pageID := mcpLocalID(app, input.PageID)
	if containerID, found := resolveMCPDatabaseID(app, pageID); found {
		if location, err := loadMCPDatabaseContainerLocation(app, containerID); err == nil { // dropped read: reads an address only; unread, the id is read as a page's
			if _, _, readable := mcpListedPage(app, authority, location.PageID); readable {
				return nil, mcpPageViewOf(mcpDatabaseAddress(authority, containerID),
					mcpListedDatabase(app, authority, location.PageID, containerID).Title), nil
			}
		}
	}
	item, _, readable := mcpListedPage(app, authority, pageID)
	if !readable {
		return nil, notionMCPPageViewOutput{}, mcpNotFound("page", input.PageID)
	}
	return nil, mcpPageViewOf(item.URL, item.Title), nil
}

// mcpPageViewOf is the answer showing what an address opens: its page_id is
// the address's, 32 hex digits, as Notion's gives a page's.
func mcpPageViewOf(address, title string) notionMCPPageViewOutput {
	pageID := address
	if _, after, found := strings.Cut(address, "/p/"); found {
		pageID = after
	}
	pageID, _, _ = strings.Cut(pageID, "?")
	pageID, _, _ = strings.Cut(pageID, "#")
	return notionMCPPageViewOutput{Kind: notionMCPPageViewPage, PageID: strings.ReplaceAll(pageID, "-", ""),
		Handoff: notionMCPPageViewHandoff, URL: address, Title: title}
}
