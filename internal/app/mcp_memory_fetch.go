package app

import (
	"context"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// mcpMemoryGuideURI is the memory guide Notion's MCP points agents to before
// they search or save memories; fetch gives Leafen's.
const mcpMemoryGuideURI = "notion://docs/memory"

const mcpMemoryGuide = `# Memory in Leafen

A person's memory is what their agents keep of them from one conversation to the next: who they are, what they prefer, how they work, the people they work with, and notes. It is theirs alone, in each workspace: two private pages nobody else opens unless they share them.

- The About page ("` + mcpMemoryAboutTitle + `"): a short summary of the person that agents read first.
- The ` + mcpMemoryDatabaseTitle + ` database: one row per memory, its title the memory in a sentence and its Type one of Profile, Preference, Work, People or Notes; a longer memory goes on in the row's page.

## Reading

- notion-memory-search with a few words finds the memories that fit best, each with its id, title, url and snippet.
- notion-fetch with id "memory" gives the About page and the ` + mcpMemoryDatabaseTitle + ` database with its data source; notion-query-data-sources on that data source lists, counts or filters every memory.
- Read before relying on a memory: what the pages say now wins over what a memory says.

## Saving

- Save only what the person asked to be remembered, or what they would clearly want kept; never secrets.
- notion-create-pages with parent "memory" saves one: properties {"Name": "<the memory in a sentence>", "Type": "Preference"}, and content for more. The first save makes the About page and the ` + mcpMemoryDatabaseTitle + ` database.
- Update the About page with notion-update-page when a memory changes what it sums up.

## Correcting and forgetting

- Fetch the memory's page and change it with notion-update-page; update the About page too if its summary changes.
- To forget one, move its page to the trash with notion-delete-pages.
`

// fetchMCPMemory is notion-fetch of "memory": the person's About page and
// Memories database in the workspace, read without making them.
func fetchMCPMemory(ctx context.Context, app core.App) (*mcp.CallToolResult, notionMCPFetchOutput, error) {
	authority, err := mcpAuthorityFromContext(ctx)
	if err != nil {
		return nil, notionMCPFetchOutput{}, err
	}
	workspace, err := mcpMemoryWorkspace(app, authority, permissionWorkspaceRead)
	if err != nil {
		return nil, notionMCPFetchOutput{}, err
	}
	place, err := loadMCPMemoryPlace(app, workspace.WorkspaceID, authority.PrincipalID)
	if err != nil {
		return nil, notionMCPFetchOutput{}, failedBecause(errMCPToolFailed, err)
	}
	if place.AboutPageID == "" && place.DatabaseID == "" {
		return nil, mcpMemoryNotYet(), nil
	}
	var output notionMCPFetchOutput
	texts := []string{}
	if place.AboutPageID != "" {
		_, about, err := fetchMCPNotionObject(ctx, app, place.AboutPageID, false)
		if err != nil {
			return nil, notionMCPFetchOutput{}, err
		}
		output = about
		texts = append(texts, about.Text)
	}
	if place.DatabaseID != "" {
		_, database, err := fetchMCPDatabaseContainer(ctx, app, place.DatabaseID)
		if err != nil {
			return nil, notionMCPFetchOutput{}, err
		}
		if place.AboutPageID == "" {
			output = database
		}
		texts = append(texts, database.Text)
	}
	output.Metadata = notionMCPFetchMetadata{Type: "memory"}
	output.Text = strings.Join(texts, "\n\n")
	return nil, output, nil
}

// fetchMCPMemoryGuide is the memory guide as fetch gives it.
func fetchMCPMemoryGuide() notionMCPFetchOutput {
	return notionMCPFetchOutput{Metadata: notionMCPFetchMetadata{Type: "documentation"}, Title: "Memory in Leafen",
		URL: mcpMemoryGuideURI, Text: mcpMemoryGuide}
}
