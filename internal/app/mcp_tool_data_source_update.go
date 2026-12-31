package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/reearth/ygo/crdt"
)

const (
	mcpUpdateDataSourceMaximumStatements = 100
	mcpUpdateDataSourceMaximumBytes      = 64 << 10
)

const (
	mcpDataSourceStatementAdd    = "add"
	mcpDataSourceStatementRename = "rename"
	mcpDataSourceStatementAlter  = "alter"
	mcpDataSourceStatementDrop   = "drop"
)

type notionMCPUpdateDataSourceInput struct {
	DataSourceID string `json:"data_source_id" jsonschema:"The data source's collection:// URL or ID"`
	Title        string `json:"title,omitempty" jsonschema:"New data source title, not empty"`
	// Description is the words under its title (mcp_data_source_description.go).
	Description *string `json:"description,omitempty" jsonschema:"New words under the title, inline Markdown; \"\" takes them away"`
	Statements  string  `json:"statements,omitempty" jsonschema:"Semicolon-separated statements, names in double quotes, a type's options and other text in single quotes: ADD COLUMN \"Priority\" SELECT('High':red, 'Medium':yellow, 'Low') (types as notion-create-database's schema writes them); DROP COLUMN \"Name\" (to Deleted properties); RENAME COLUMN \"Old\" TO \"New\"; ALTER COLUMN \"Name\" SET <type> to change its type or options; SET NUMBER FORMAT 'dollar' on a formula or rollup sets its format alone. For SELECT, MULTI_SELECT and STATUS, SET lists the options to keep: leaving out one pages hold is refused. ALTER COLUMN \"Name\" ADD OPTION 'New':blue adds one option without the others (a status's 'New':blue:in_progress), and ALTER COLUMN \"Name\" DROP OPTION 'Old' deletes one, clearing it from its pages. An option listed again keeps its id, takes the color given (default without one) and, in a STATUS, keeps its group when none is given"`
	// PageLayout is Notion's page_layout (mcp_data_source_page_layout.go).
	PageLayout *notionMCPPageLayout `json:"page_layout,omitempty" jsonschema:"Not with statements, which go in a call before it. Replaces the layout every page in the data source uses. Fetch the data source first for its current layout (<page-layout>, none meaning the original one), then edit it; refer to properties by name. Example: {\"main\":[{\"type\":\"title\",\"pinnedProperties\":[\"Status\"]},{\"type\":\"properties\"},{\"type\":\"discussions\"},{\"type\":\"editor\"}],\"sidebar\":[{\"type\":\"property\",\"property\":\"Owner\"}]}"`
	// IsInline turns the database holding it (mcp_data_source_inline.go).
	IsInline *bool `json:"is_inline,omitempty" jsonschema:"true shows a full-page database inline in the page it is under; false turns an inline one into a full-page database where it was"`
}

type mcpDataSourceUpdateStatement struct {
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	NewName string `json:"new_name,omitempty"`
	Type    string `json:"type,omitempty"`
	// An added column's options, number format and description.
	Column *mcpDatabaseSchemaProperty `json:"column,omitempty"`
	// An option added or dropped alone (mcp_data_source_option_statements.go).
	Option *mcpDataSourceOptionStatement `json:"option,omitempty"`
}

type mcpDataSourceUpdateIdentity struct {
	MutationID  string
	PropertyIDs []string
	// Renamed takes the name each renamed property was last asked for, when
	// the call's answer says the names it didn't give (mcpAskedRenamesIn).
	Renamed map[string]mcpAskedName
}

// renamed keeps the name asked for a property, closed when one closed to the
// agent has it.
func (identity mcpDataSourceUpdateIdentity) renamed(propertyID, asked string, closed bool) {
	if identity.Renamed != nil {
		identity.Renamed[propertyID] = mcpAskedName{Name: asked, Closed: closed}
	}
}

func registerMCPDataSourceUpdateTool(server *mcp.Server, app core.App) {
	mcp.AddTool(server, &mcp.Tool{
		Name: "notion-update-data-source", Title: "Update a Leafen data source",
		// Each field's own description says how it goes; this names them once
		// (mcp_tool_list_weight.go).
		Description: "Update a data source's title and description; its properties and a select's options (statements); the layout every page in it " +
			"uses (page_layout); or whether its database shows inline (is_inline), the database keeping its address and data source. " +
			"Answers with its database as fetch gives it, its schema and SQLite table as they are now, and warnings naming each " +
			"two-way relation's other side it made.",
		Annotations: &mcp.ToolAnnotations{IdempotentHint: true},
	}, func(ctx context.Context, request *mcp.CallToolRequest, input notionMCPUpdateDataSourceInput) (*mcp.CallToolResult, notionMCPDatabaseAnswer, error) {
		return updateMCPDataSourceSayingNames(ctx, request, app, input)
	})
}

func updateMCPDataSource(
	ctx context.Context,
	_ *mcp.CallToolRequest,
	app core.App,
	input notionMCPUpdateDataSourceInput,
) (*mcp.CallToolResult, notionMCPDatabaseAnswer, error) {
	authority, err := mcpAuthorityFromContext(ctx)
	if err != nil {
		return nil, notionMCPDatabaseAnswer{}, err
	}
	dataSourceID, ok := mcpLocalDataSourceID(app, input.DataSourceID)
	// A new title keeps the spaces at its ends, as a database's name does
	// through Notion's API and its Markdown (seen 2026-11-13); one of spaces
	// alone names nothing.
	title := input.Title
	if strings.TrimSpace(title) == "" {
		title = ""
	}
	// A statement that doesn't read says which and how it is written.
	statements, statementsErr := parseMCPDataSourceUpdateStatements(input.Statements)
	if ok && statementsErr != nil {
		return nil, notionMCPDatabaseAnswer{}, statementsErr
	}
	if err := mcpDescriptionFits(input.Description); err != nil {
		return nil, notionMCPDatabaseAnswer{}, err
	}
	if !ok || (title == "" && input.Description == nil && len(statements) == 0 && input.PageLayout == nil && input.IsInline == nil) ||
		(input.Title != "" && title == "") || utf8.RuneCountInString(title) > maxGraphTitleRunes {
		return nil, notionMCPDatabaseAnswer{}, mcpInvalid("data_source_id as notion-fetch gives it (collection://…), and a title of at most %d characters, a description, statements (ADD COLUMN, DROP COLUMN, RENAME COLUMN, ALTER COLUMN … SET …), a page_layout or is_inline to change", maxGraphTitleRunes)
	}
	location, err := loadMCPDataSourceLocation(app, dataSourceID)
	if err != nil {
		return nil, notionMCPDatabaseAnswer{}, mcpDataSourceQueryError(err)
	}
	page, err := authorizePageBody(app, authority.PrincipalID, location.PageID, permissionWorkspaceRead)
	if err != nil || page.Workspace.WorkspaceID != location.WorkspaceID ||
		page.Workspace.OwnerID != location.OwnerID {
		return nil, notionMCPDatabaseAnswer{}, mcpRefusedUnlessStorage(errMCPCantRead, err)
	}
	workspace, err := selectMCPWorkspace(app, authority, mcpWorkspaceInput{PageChecked: true,
		WorkspaceID: location.WorkspaceID,
	}, permissionWorkspaceWrite)
	if err != nil || workspace.WorkspaceID != location.WorkspaceID {
		return nil, notionMCPDatabaseAnswer{}, mcpRefusedUnlessStorage(errMCPOutsideConnection, err)
	}
	persistence, ok := app.Store().Get(ygoPersistenceStoreKey).(*pocketBaseYgoPersistence)
	if !ok || persistence == nil {
		return nil, notionMCPDatabaseAnswer{}, errMCPToolFailed
	}
	if err := mcpDataSourceUpdateFits(app, authority, location, dataSourceID, input, statements); err != nil {
		return nil, notionMCPDatabaseAnswer{}, err
	}
	warnings := []string(nil)
	// What a formula or a rollup made goes when its kind changes: said, with the way back.
	computed, err := mcpComputedTypeChanges(app, location, statements)
	if err != nil {
		return nil, notionMCPDatabaseAnswer{}, failedBecause(errMCPToolFailed, err)
	}
	receipt := graphMutationReceipt{}
	if title != "" || input.Description != nil || len(statements) > 0 {
		if receipt, err = applyMCPDataSourceStatements(
			ctx, app, persistence, authority, workspace, location, dataSourceID, title, input.Description, statements,
		); err != nil {
			return nil, notionMCPDatabaseAnswer{}, err
		}
	}
	// The layout comes without statements (errMCPStatementsWithLayout).
	if input.PageLayout != nil {
		if warnings, err = applyMCPDataSourcePageLayout(ctx, app, persistence, authority, location, *input.PageLayout); err != nil {
			return nil, notionMCPDatabaseAnswer{}, err
		}
	}
	// Turned last, the other changes made where it stood.
	if input.IsInline != nil {
		if err := turnMCPDataSourceDatabase(ctx, app, persistence, authority, location, dataSourceID, *input.IsInline); err != nil {
			return nil, notionMCPDatabaseAnswer{}, err
		}
	}
	// The answer is the database the data source is in, as Notion's.
	answer := notionMCPDatabaseAnswer{}
	containerID, err := mcpOwningDatabaseContainer(app, dataSourceID)
	if err != nil {
		return nil, notionMCPDatabaseAnswer{}, err
	}
	if containerID != "" {
		if answer, err = mcpDatabaseAnswer(ctx, app, containerID, mcpUpdatedDataSourceLead); err != nil {
			return nil, notionMCPDatabaseAnswer{}, err
		}
	} else {
		read, err := readMCPDataSource(ctx, app, dataSourceID)
		if err != nil {
			return nil, notionMCPDatabaseAnswer{}, err
		}
		answer.Result = mcpUpdatedDataSourceLead + read.Fetch.Text
	}
	answer.Warnings = append(warnings, mcpComputedTypeChangeWarnings(app, authority, location, computed)...)
	answer.Warnings = append(answer.Warnings, mcpRelationsEmptiedWarnings(app, authority, location.PageID, receipt.RelationsEmptied)...)
	return nil, answer, nil
}

// applyMCPDataSourceStatements changes a data source's title, description and
// schema as one content graph change, answering with its receipt.
func applyMCPDataSourceStatements(
	ctx context.Context, app core.App, persistence *pocketBaseYgoPersistence, authority mcpAuthority,
	workspace workspaceAuthorization, location mcpDataSourceLocation, dataSourceID, title string, description *string,
	statements []mcpDataSourceUpdateStatement,
) (graphMutationReceipt, error) {
	seed := mcpCallSeed()
	identity := mcpDataSourceUpdateIDs(authority.ConnectionID, seed, len(statements))
	identity.Renamed = mcpAskedRenamesIn(ctx)
	requestHash, err := mcpDataSourceUpdateRequestHash(dataSourceID, title, description, statements)
	if err != nil {
		return graphMutationReceipt{}, failedBecause(errMCPToolFailed, err)
	}
	dropped, changed := []string{}, 0
	expectedSources := 0
	if title != "" || description != nil {
		expectedSources = 1
	}
	receipt, err := persistence.applyContentGraphMutationContext(
		withPropertiesTrashed(ctx, &dropped), authority.PrincipalID, location.PageID,
		graphMutationInput{MutationID: identity.MutationID},
		contentGraphMutationHooks{
			// A type changed takes the settings the statement names, as
			// Notion's MCP and API do (seen 2026-11-14): a select or status
			// just the options listed, a type it had before not its old
			// settings; the type menu's rule is the screen's.
			LinkVerificationProperties: true, SettingsAsAsked: true, CheckOperations: databaseOptionChangesChecked(true),
			Authorize: func(txApp core.App) (pageAuthorization, error) {
				authorized, err := authorizePageBody(
					txApp, authority.PrincipalID, location.PageID, permissionWorkspaceWrite,
				)
				if err != nil || authorized.Workspace.WorkspaceID != location.WorkspaceID ||
					authorized.Workspace.OwnerID != location.OwnerID {
					return pageAuthorization{}, mcpCantChange(txApp, authority, location.PageID, err)
				}
				current, err := selectMCPWorkspace(txApp, authority, mcpWorkspaceInput{PageChecked: true,
					WorkspaceID: location.WorkspaceID,
				}, permissionWorkspaceWrite)
				if err != nil || current.WorkspaceID != workspace.WorkspaceID {
					return pageAuthorization{}, mcpRefusedUnlessStorage(errMCPOutsideConnection, err)
				}
				return authorized, nil
			},
			ResolveRequestHash: func(core.App, pageAuthorization, *crdt.Doc) (string, error) {
				return requestHash, nil
			},
			Prepare: func(txApp core.App, authorized pageAuthorization, _ *crdt.Doc) (contentGraphMutationPreparation, error) {
				operations, drops, err := mcpDataSourceUpdateOperations(
					txApp, authority, location, identity, title, statements,
				)
				changed = mcpPropertyUpsertCount(operations)
				// Its title renames the source alone (full_page_database_own_name.go).
				if err == nil && title != "" {
					operations, err = keepFullPageDatabaseOwnName(txApp, location.OwnerID, location.PageID, location.ID, title, operations)
				}
				if err == nil {
					operations, err = describeMCPDataSource(txApp, authority, authorized, location.ID, description, operations)
				}
				dropped = drops
				return contentGraphMutationPreparation{Operations: operations}, err
			},
			// A dropped property goes to Deleted properties, as the editor's
			// delete does, in the same change; the views on it keep naming it
			// (database_property_trash_views.go). Its cells go with it: the
			// change's other steps change nothing of the page.
			StepsChangeGraph: func() bool { return len(dropped) > 0 },
			AfterApply: func(txApp core.App, _ pageAuthorization, _ *crdt.Doc) error {
				for _, propertyID := range dropped {
					target, err := loadDatabasePropertyTrashTarget(txApp, location.PageID, propertyID)
					if err != nil {
						return err
					}
					// The other of a dependency pair, or of a Verification
					// and its Owner, went with the first.
					if target.DeletedAt != 0 {
						continue
					}
					if err := trashDatabaseProperty(txApp, target, authority.PrincipalID, time.Now().UTC()); err != nil {
						return err
					}
				}
				return nil
			},
		},
	)
	if err != nil {
		return graphMutationReceipt{}, mcpDatabaseCreateError(err)
	}
	// A new Verification property comes with its Owner, so there may be more;
	// a change replayed was counted when it was made.
	if receipt.Counts.DataSources != expectedSources || receipt.Counts.Properties < changed {
		return graphMutationReceipt{}, errMCPToolFailed
	}
	return receipt, nil
}

func parseMCPDataSourceIdentifier(raw string) (string, bool) {
	if id, ok := parseMCPDataSourceURL(raw); ok {
		return id, true
	}
	id := strings.TrimSpace(raw)
	return id, id != "" && len(id) <= maxGraphIdentifierLength &&
		!strings.ContainsAny(id, "/?#")
}

func mcpDataSourceUpdateIDs(
	connectionID, seed string,
	statementCount int,
) mcpDataSourceUpdateIdentity {
	identity := func(kind string, index int) string {
		digest := sha256.Sum256([]byte(fmt.Sprintf(
			"leafen:mcp-data-source-update:v1\x00%s\x00%s\x00%s\x00%d",
			connectionID, seed, kind, index,
		)))
		return "mcp-ds-update-" + kind + "-" + hex.EncodeToString(digest[:16])
	}
	propertyIDs := make([]string, statementCount)
	for index := range propertyIDs {
		propertyIDs[index] = mcpEntityID(fmt.Sprintf(
			"leafen:mcp-data-source-update:v1\x00%s\x00%s\x00property\x00%d", connectionID, seed, index,
		))
	}
	return mcpDataSourceUpdateIdentity{
		MutationID: identity("mutation", 0), PropertyIDs: propertyIDs,
	}
}

func mcpDataSourceUpdateRequestHash(
	dataSourceID, title string, description *string,
	statements []mcpDataSourceUpdateStatement,
) (string, error) {
	payload, err := json.Marshal(struct {
		DataSourceID string                         `json:"data_source_id"`
		Title        string                         `json:"title,omitempty"`
		Description  *string                        `json:"description,omitempty"`
		Statements   []mcpDataSourceUpdateStatement `json:"statements"`
	}{DataSourceID: dataSourceID, Title: title, Description: description, Statements: statements})
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(payload)
	return hex.EncodeToString(digest[:]), nil
}
