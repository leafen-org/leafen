package app

import (
	"context"
	_ "embed"
	"encoding/json"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// The migration guide Leafen gives an agent: the flow, the plan format, the
// tools and the principles, as an MCP
// resource and a tool for clients that don't read resources — the tool by
// parts, the resource whole (notion_migration_guide_parts.go).

//go:embed notion_migration_guide.md
var notionMigrationGuideText string

// notionMigrationGuide is the guide with the rule for the person's steps in
// Notion and the import screen (agent_outside_steps.go), and the numbers it
// says of invitations as the server keeps them.
var notionMigrationGuide = strings.NewReplacer(
	"{{most-invitations-waiting}}", strconv.Itoa(maxWorkspaceMemberInvitations),
	"{{invitation-mails-an-hour}}", strconv.Itoa(ownerInviteMailsAnHour),
).Replace(withAgentOutsideSteps(notionMigrationGuideText))

// notionMigrationGuideFor is the guide for the person a call is made for,
// the screens it sends them to named as theirs names them.
func notionMigrationGuideFor(ctx context.Context, app core.App) string {
	language := mcpCallScreenLanguage(ctx, app)
	return strings.NewReplacer(
		"{{people-screen}}", mcpScreen(language, "settings", "people"),
		"{{imported-people-screen}}", notionMigrationImportedPeopleScreen(language),
	).Replace(notionMigrationGuide)
}

const notionMigrationGuideURI = "leafen://guides/notion-migration"

type leafenMCPNotionMigrationGuideInput struct {
	Part string `json:"part,omitempty" jsonschema:"The part to read: start (the default) for connecting, scan once a migration has started, plan once the scan is done, run as the run starts, or all for the whole guide; reading (only with a browser) and changes (only to change the structure) as the start's map says"`
}

type leafenMCPNotionMigrationGuideOutput struct {
	Guide string `json:"guide"`
}

func registerMCPNotionMigrationGuide(server *mcp.Server, app core.App, readOnly *mcp.ToolAnnotations) {
	server.AddResource(&mcp.Resource{
		URI: notionMigrationGuideURI, Name: "notion-migration-guide", Title: "Moving a Notion workspace into Leafen",
		Description: "How to move the person's Notion pages and databases into Leafen with them: the flow, the plan format and the tools.",
		MIMEType:    "text/markdown",
	}, func(ctx context.Context, _ *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{
			URI: notionMigrationGuideURI, MIMEType: "text/markdown", Text: notionMigrationGuideLead(ctx, app, server) + notionMigrationGuideFor(ctx, app),
		}}}, nil
	})
	mcp.AddTool(server, &mcp.Tool{
		Name: "leafen_notion_migration_guide", Title: "Read the Notion migration guide",
		Description: "Read this before moving the person's Notion workspace into Leafen: the principles, the first words, connecting, and a map of the parts that follow — " +
			"the scan, the plan and the run, each read with part as the move reaches it (the answer that leads into it names it), and two only some moves need: " +
			"reading how Notion looks, with a browser, and changing the structure. part all is the whole guide, the resource " + notionMigrationGuideURI + ".",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input leafenMCPNotionMigrationGuideInput) (*mcp.CallToolResult, leafenMCPNotionMigrationGuideOutput, error) {
		part, known := notionMigrationGuidePartOf(notionMigrationGuideFor(ctx, app), strings.TrimSpace(input.Part))
		if !known {
			return nil, leafenMCPNotionMigrationGuideOutput{}, mcpInvalid("part is start, scan, reading, plan, changes, run or all")
		}
		name := strings.TrimSpace(input.Part)
		if name == "" {
			name = notionMigrationGuideParts[0].name
		}
		// Calling the move's tools through leafen_call leads the start and the whole guide.
		if name == notionMigrationGuideParts[0].name || name == notionMigrationGuidePartAll {
			part = notionMigrationGuideLead(ctx, app, server) + part
		}
		if authority, err := mcpAuthorityFromContext(ctx); err == nil {
			noteNotionMigrationGuideRead(authority.ConnectionID, name)
		}
		return nil, leafenMCPNotionMigrationGuideOutput{Guide: part}, nil
	})
}

// notionMigrationImportTop is the page a migration's runs made for its first
// root that came over and shows (notionMigrationTopShows).
func notionMigrationImportTop(app core.App, stored storedNotionMigration) (string, error) {
	roots := []notionImportRoot{}
	if err := json.Unmarshal([]byte(stored.RootsJSON), &roots); err != nil {
		return "", err
	}
	for _, root := range roots {
		sourceID := root.ID
		if root.Kind == "database" {
			sourceID = notionDatabaseRootPageSourceID(root.ID)
		}
		var pageID string
		err := app.DB().NewQuery(`
			SELECT [[top]].[[native_id]] FROM {{leafen_notion_migration_ledger}} AS [[top]]
			` + notionMigrationTopShows + `
			WHERE [[top]].[[migration_id]]={:migrationId} AND [[top]].[[source_id]]={:sourceId} AND [[top]].[[kind]]='page'
		`).Bind(dbx.Params{"migrationId": stored.ID, "sourceId": sourceID}).Row(&pageID)
		if storageFailure(err) {
			return "", err
		}
		if err == nil && pageID != "" {
			return pageID, nil
		}
	}
	return "", nil
}
