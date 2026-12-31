package app

import (
	"cmp"
	"context"
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// mcpMemorySearchType names a memory search's answer.
const mcpMemorySearchType = "memory_search"

// searchMCPMemories answers notion-memory-search as Notion's does: the
// memories in the person's Memories database that best fit the words, each
// with its id, title, url and snippet — in the workspace the call is for,
// or in each the connection reaches when it names none. A person with no
// memory saved finds none.
func searchMCPMemories(ctx context.Context, app core.App, query string, limit int) (*mcp.CallToolResult, notionMCPSearchOutput, error) {
	authority, err := mcpAuthorityFromContext(ctx)
	if err != nil {
		return nil, notionMCPSearchOutput{}, err
	}
	if limit == 0 {
		limit = notionMCPSearchDefaultResults
	}
	workspaceIDs := []string{}
	workspace, err := mcpMemoryWorkspace(app, authority, permissionWorkspaceRead)
	switch {
	case err == nil:
		workspaceIDs = append(workspaceIDs, workspace.WorkspaceID)
	case errors.Is(err, errMCPWorkspaceRequired):
		own, _ := authority.ownApprovedWorkspaces()
		for _, reached := range own {
			workspaceIDs = append(workspaceIDs, reached.ID)
		}
	default:
		return nil, notionMCPSearchOutput{}, err
	}
	output := notionMCPSearchOutput{Results: []map[string]any{}, listed: []any{}, Type: mcpMemorySearchType}
	for _, workspaceID := range workspaceIDs {
		place, err := loadMCPMemoryPlace(app, workspaceID, authority.PrincipalID)
		if err != nil {
			return nil, notionMCPSearchOutput{}, failedBecause(errMCPToolFailed, err)
		}
		if place.DataSourceID == "" || len(output.Results) >= limit {
			continue
		}
		found, err := searchNotionMCPPages(ctx, app, notionMCPSearchInput{
			Query: query, DataSourceURL: mcpDataSourceURLPrefix + place.DataSourceID, PageSize: limit - len(output.Results), once: true,
		})
		if err != nil {
			return nil, notionMCPSearchOutput{}, err
		}
		output.Notice = cmp.Or(output.Notice, found.Notice)
		output.Backlog = cmp.Or(output.Backlog, found.Backlog)
		for _, result := range found.Results {
			memory := mcpMemoryFound{ID: mcpString(result["id"]), Title: mcpString(result["title"]), URL: mcpString(result["url"]),
				Snippet: mcpString(result["highlight"])}
			output.Results = append(output.Results, map[string]any{"id": memory.ID, "title": memory.Title, "url": memory.URL, "snippet": memory.Snippet})
			output.listed = append(output.listed, memory)
		}
	}
	answer, err := mcpAnswerInOrder(output.answered())
	return answer, output, err
}

// mcpMemoryFound is a memory found, its keys in Notion's order.
type mcpMemoryFound struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	URL     string `json:"url"`
	Snippet string `json:"snippet"`
}
