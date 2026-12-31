package app

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const mcpMovePagesMaximumItems = 100

type notionMCPMovePagesParent struct {
	Type         string `json:"type,omitempty" jsonschema:"workspace for the top of your private pages; otherwise page_id, data_source_id or teamspace_id, or left out"`
	PageID       string `json:"page_id,omitempty" jsonschema:"The page to move under"`
	DataSourceID string `json:"data_source_id,omitempty" jsonschema:"The database to move into: its data source's collection:// URL or ID; each page becomes one of its rows"`
	TeamspaceID  string `json:"teamspace_id,omitempty" jsonschema:"A team from notion-get-teams: the pages go at its top"`
}

type notionMCPMovePagesInput struct {
	NewParent         notionMCPMovePagesParent `json:"new_parent" jsonschema:"Where to, by exactly one of its fields, never database_id; database pages can't move to a top"`
	PageOrDatabaseIDs []string                 `json:"page_or_database_ids" jsonschema:"One to 100 page or database IDs (a database's own ID or collection://…), moved in this order; a database moves as its own page does"`
	Confirmation      string                   `json:"confirmation,omitempty" jsonschema:"For a move that waits for your person: the approvalId it gave, once they said yes in the conversation (with :hour after it where they said yes for an hour), the rest of the input the same"`
	MissingProperties string                   `json:"missing_properties,omitempty" jsonschema:"For a database's items moved into another database: add, as when left out, makes a property there for each value it has none for; omit makes none. With either, values that still have no place are left behind, named in a warning; left out, such a move is refused"`
}

// leafenMCPMovePagesInput is the Leafen-native endpoint's move: a database's
// item leaves its database for a page only with leave_database (2026-11-16:
// an agent moved one under a page unawares). The Notion-compatible endpoint
// keeps Notion's fields and its move, which makes such an item a page of its
// own (measured 2026-11-16 through Notion's API), its answer saying so.
type leafenMCPMovePagesInput struct {
	NewParent         notionMCPMovePagesParent `json:"new_parent" jsonschema:"Where to, by exactly one of its fields, never database_id; database pages can't move to a top"`
	PageOrDatabaseIDs []string                 `json:"page_or_database_ids" jsonschema:"One to 100 page or database IDs (a database's own ID or collection://…), moved in this order; a database moves as its own page does"`
	LeaveDatabase     bool                     `json:"leave_database,omitzero" jsonschema:"true to move a database's item under a page, out of its database; without it such a move is refused and nothing moves"`
	DropValues        bool                     `json:"drop_values,omitzero" jsonschema:"true to move a database's item into another database that has nowhere to hold some of its values, leaving those behind; without it such a move is refused, naming their properties"`
	Confirmation      string                   `json:"confirmation,omitempty" jsonschema:"For a move that waits for your person: the approvalId it gave, once they said yes in the conversation (with :hour after it where they said yes for an hour), the rest of the input the same"`
	MissingProperties string                   `json:"missing_properties,omitempty" jsonschema:"For a database's items moved into another database: add, as when left out, makes a property there for each value it has none for; omit makes none. With either, values that still have no place are left behind, named in a warning; left out, such a move is refused"`
}

type notionMCPMovedPageParent struct {
	Type         string `json:"type"`
	PageID       string `json:"page_id,omitempty"`
	DataSourceID string `json:"data_source_id,omitempty"`
	TeamspaceID  string `json:"teamspace_id,omitempty"`
}

type notionMCPMovedPage struct {
	ID        string                   `json:"id"`
	Title     string                   `json:"title"`
	URL       string                   `json:"url"`
	Parent    notionMCPMovedPageParent `json:"parent"`
	Duplicate bool                     `json:"duplicate"`
	Warning   string                   `json:"warning,omitempty"`
}

type notionMCPMovePagesOutput struct {
	Moved []notionMCPMovedPage `json:"moved"`
}

func registerMCPPageMoveTool(server *mcp.Server, app core.App, surface mcpToolSurface) {
	tool := &mcp.Tool{
		Name: "notion-move-pages", Title: "Move Leafen pages",
		Description: "Move one to 100 pages under one page, all or none, into one database — a database's items too, as rows into another database — " +
			"or to the top of a team (teamspace_id) or of your private pages, which leaves them shared with no one, within their workspace: to another, Leafen's API " +
			"moves a page (POST /pages/{id}/workspace-move, leafen_call) or copies one (POST /pages/{id}/duplicate with destinationWorkspaceId). " +
			"A database page moved under a page leaves its database as a sub-page, its values kept should it go back; each such move is its own change. " +
			"A move that opens pages to more people — under a page on the web, or one shared with people outside the workspace — asks your person first, as sharing does, unless this connection hands it all over.",
		Annotations: &mcp.ToolAnnotations{IdempotentHint: true},
	}
	// The Notion-compatible address lists Notion's tools alone: there the way
	// to another workspace says where leafen_call is (mcp_strict_entrance.go).
	if surface == mcpToolSurfaceStrict {
		tool.Description = strings.Replace(tool.Description, "Leafen's API moves a page (POST /pages/{id}/workspace-move, leafen_call)",
			"leafen_call at Leafen's own MCP address ("+nativeMCPPath+", the same key) moves a page (POST /pages/{id}/workspace-move)", 1)
	}
	if surface == mcpToolSurfaceNative {
		tool.Description = strings.Replace(tool.Description, "A database page moved under a page leaves", "A database page moves under a page only with leave_database: it leaves", 1)
		mcp.AddTool(server, tool, func(ctx context.Context, request *mcp.CallToolRequest, input leafenMCPMovePagesInput) (*mcp.CallToolResult, notionMCPMoveAnswer, error) {
			result, output, err := moveMCPPages(ctx, request, app, notionMCPMovePagesInput{NewParent: input.NewParent, PageOrDatabaseIDs: input.PageOrDatabaseIDs,
				Confirmation: input.Confirmation, MissingProperties: input.MissingProperties}, input.LeaveDatabase, input.DropValues)
			return mcpMoveAnswered(result, output, mcpNamedRefusal(ctx, app, err, mcpMovedPagesNamed(input.PageOrDatabaseIDs, input.NewParent)...))
		})
		return
	}
	mcp.AddTool(server, tool, func(ctx context.Context, request *mcp.CallToolRequest, input notionMCPMovePagesInput) (*mcp.CallToolResult, notionMCPMoveAnswer, error) {
		result, output, err := moveMCPPages(ctx, request, app, input, true, false)
		return mcpMoveAnswered(result, output, mcpNamedRefusal(ctx, app, err, mcpMovedPagesNamed(input.PageOrDatabaseIDs, input.NewParent)...))
	})
}

// mcpMovedPagesNamed are the pages a move names: those to move, then the new
// parent page.
func mcpMovedPagesNamed(pageIDs []string, parent notionMCPMovePagesParent) []mcpNamedTarget {
	return append(mcpPages(pageIDs), mcpPage(parent.PageID))
}

func moveMCPPages(
	ctx context.Context,
	request *mcp.CallToolRequest,
	app core.App,
	input notionMCPMovePagesInput,
	leaveDatabase, dropValues bool,
) (*mcp.CallToolResult, notionMCPMovePagesOutput, error) {
	authority, err := mcpAuthorityFromContext(ctx)
	if err != nil {
		return nil, notionMCPMovePagesOutput{}, err
	}
	// The public API's IDs name the pages and the parent page as the tools'
	// do (mcpLocalID), as notion-create-pages takes them.
	if strings.TrimSpace(input.NewParent.PageID) != "" {
		input.NewParent.PageID = mcpLocalID(app, input.NewParent.PageID)
	}
	// Given missing_properties, a database's item moves as Notion's moves it:
	// what has nowhere to go is left behind, not refused.
	missing := strings.TrimSpace(input.MissingProperties)
	if missing != "" && missing != "add" && missing != "omit" {
		return nil, notionMCPMovePagesOutput{}, mcpInvalid("missing_properties is add or omit")
	}
	dropValues = dropValues || missing != ""
	written := append([]string(nil), input.PageOrDatabaseIDs...) // as the agent wrote them, for a refusal
	// What the move opens pages to is asked of the person once it is read
	// (agent_page_opening_ask.go), the call's input as sent, its yes aside.
	asked := input
	asked.Confirmation = ""
	askOpening := func(ctx context.Context, workspaceID, parentID, database string, pageIDs []string) (context.Context, error) {
		opening, err := pagesMoveOpening(app, workspaceID, parentID, database, pageIDs...)
		if err != nil {
			return ctx, failedBecause(errMCPToolFailed, err)
		}
		return askToolBeforeOpening(ctx, app, authority, "notion-move-pages", asked, input.Confirmation, pageMoveAskWhat(app, parentID, pageIDs), opening)
	}
	pageOrDatabaseIDs := make([]string, len(input.PageOrDatabaseIDs))
	for index, id := range input.PageOrDatabaseIDs {
		pageOrDatabaseIDs[index] = id
		if strings.TrimSpace(id) != "" {
			pageOrDatabaseIDs[index] = mcpLocalID(app, id)
		}
	}
	// A database is named by its own ID or a data source's; it moves as its own page.
	// A database's template stays in its database's template list (mcp_template_targets.go).
	if err := mcpTemplateMoveRefusal(app, authority, pageOrDatabaseIDs, written); err != nil {
		return nil, notionMCPMovePagesOutput{}, err
	}
	databases := map[string]string{}
	if pageOrDatabaseIDs, databases, err = mcpMoveTargetsAsPages(app, authority, pageOrDatabaseIDs, written, strings.TrimSpace(input.NewParent.DataSourceID) != ""); err != nil {
		return nil, notionMCPMovePagesOutput{}, err
	}
	input.PageOrDatabaseIDs = pageOrDatabaseIDs
	// Their versions, into a database or out of one too, come after what was typed in them before (page_history_room_typing.go).
	storeRoomTypingBeforeWrite(ctx, app, pageOrDatabaseIDs...)
	parentID := strings.TrimSpace(input.NewParent.PageID)
	team := strings.TrimSpace(input.NewParent.TeamspaceID)
	toPrivate := strings.TrimSpace(input.NewParent.Type) == "workspace"
	toTop := toPrivate || team != ""
	if source := strings.TrimSpace(input.NewParent.DataSourceID); source != "" {
		if parentID != "" || toTop {
			return nil, notionMCPMovePagesOutput{}, mcpInvalid("new_parent names one place: a data_source_id, or a page_id, or a teamspace_id, or the workspace")
		}
		return moveMCPPagesIntoDataSource(ctx, request, app, authority, source, input.PageOrDatabaseIDs, written, mcpRowMoveValues{drop: dropValues, addNone: missing == "omit"}, askOpening)
	}
	pageIDs, valid := normalizeMCPMovePageIDs(input.PageOrDatabaseIDs, parentID)
	if toPrivate && team != "" || toTop == (parentID != "") || len(parentID) > maxWorkspacePermissionIdentifierLength ||
		len(team) > maxWorkspacePermissionIdentifierLength || !valid {
		return nil, notionMCPMovePagesOutput{}, mcpInvalid("new_parent is a page (page_id), a team's top (teamspace_id) or the workspace (type workspace), and page_or_database_ids lists the pages to move — none the new parent itself, at most %d", mcpMovePagesMaximumItems)
	}
	// The workspace parent adds the pages to the mover's private pages, as
	// Notion's does, in the workspace of the first page; a team's top takes
	// them in the team's workspace, as notion-create-pages' teamspace_id
	// makes them there, and a workspace given as the team is its private top.
	placeID, teamspaceID := parentID, (*string)(nil)
	anchor := pageAuthorization{}
	if team != "" {
		if anchor.Workspace, err = selectMCPWorkspace(app, authority, mcpWorkspaceInput{TeamspaceID: team}, permissionWorkspaceWrite); err != nil {
			return nil, notionMCPMovePagesOutput{}, err
		}
		if team == anchor.Workspace.WorkspaceID {
			team, toPrivate = "", true
		}
		placeID, teamspaceID = "", &team
	} else {
		if toPrivate {
			placeID, teamspaceID = "", new(string)
		}
		if anchor, err = authorizePage(app, authority.PrincipalID, cmp.Or(parentID, pageIDs[0]), permissionWorkspaceRead); err != nil {
			return nil, notionMCPMovePagesOutput{}, mcpPageMoveError(err, pageMetadataApplied, nil)
		}
	}
	workspace, err := selectMCPWorkspace(app, authority, mcpWorkspaceInput{PageChecked: true,
		WorkspaceID: anchor.Workspace.WorkspaceID,
	}, permissionWorkspaceWrite)
	if err != nil || workspace.WorkspaceID != anchor.Workspace.WorkspaceID {
		return nil, notionMCPMovePagesOutput{}, mcpRefusedUnlessStorage(mcpDenied("the new place is outside the workspaces this connection was given, or this account can't change it"), err)
	}
	seed := mcpCallSeed()
	place := cmp.Or(parentID, "\x00private")
	if team != "" {
		place = "\x00team:" + team
	}
	batchHash := mcpPageMoveBatchHash(place, pageIDs)
	moved := map[int]notionMCPMovedPage{}
	if !toTop {
		if ctx, err = askOpening(ctx, workspace.WorkspaceID, parentID, "", pageIDs); err != nil {
			return nil, notionMCPMovePagesOutput{}, err
		}
	} else if opening, err := pagesTopOpening(app, workspace.WorkspaceID, team, pageIDs...); err != nil {
		return nil, notionMCPMovePagesOutput{}, failedBecause(errMCPToolFailed, err)
	} else if ctx, err = askToolBeforeOpening(ctx, app, authority, "notion-move-pages", asked, input.Confirmation, pageMoveAskTop(app, team, pageIDs), opening); err != nil {
		return nil, notionMCPMovePagesOutput{}, err
	}
	if toTop {
		// A database page leaves its database only for a page; all go to the first's workspace, or the team's.
		for index, pageID := range pageIDs {
			if row, err := app.FindRecordById(pagesCollection, pageID); err == nil && isDatabaseRowPageRecord(row) {
				return nil, notionMCPMovePagesOutput{}, mcpInvalid("a database's item leaves its database only for a page: give new_parent a page_id")
			} else if err == nil && row.GetString("workspace") != workspace.WorkspaceID {
				return nil, notionMCPMovePagesOutput{}, mcpMovedAcross(app, written[index], pageID, row.GetString("workspace"), workspace.WorkspaceID, false)
			}
		}
	} else if moved, err = moveMCPDatabasePagesOut(
		ctx, app, authority, workspace.WorkspaceID, parentID, seed, batchHash, pageIDs, written, leaveDatabase,
	); err != nil {
		return nil, notionMCPMovePagesOutput{}, err
	}
	output := notionMCPMovePagesOutput{Moved: make([]notionMCPMovedPage, 0, len(pageIDs))}
	err = app.RunInTransaction(func(txApp core.App) error {
		defer namePageHistoryConnection(txApp, ctx)()
		together := moveChildPagesTogether(txApp)
		for index, pageID := range pageIDs {
			if entry, converted := moved[index]; converted {
				output.Moved = append(output.Moved, entry)
				continue
			}
			checks, err := together.checksOf(txApp, authority.PrincipalID, pageID, placeID)
			if err != nil {
				return err
			}
			authorization, err := authorizePage(
				checks, authority.PrincipalID, pageID, permissionWorkspaceRead,
			)
			if err != nil || authorization.Workspace.WorkspaceID != workspace.WorkspaceID {
				return &mcpPageMoveFailure{err: err, status: pageMetadataPageMissing}
			}
			position, err := nextPageSiblingPosition(txApp, workspace.WorkspaceID, placeID)
			if err != nil {
				return err
			}
			metadataInput := normalizePageMetadataInput(pageMetadataInput{
				Title: authorization.Page.GetString("title"), ParentID: placeID, TeamspaceID: teamspaceID,
				InTrash: authorization.Page.GetBool("in_trash"), Position: &position,
				MutationID: mcpPageMoveMutationID(authority.ConnectionID, seed, index),
				BaseCursor: authorization.Page.GetInt("cursor"),
			})
			if !validPageMetadataMutationInput(pageID, metadataInput) {
				// A page named as its own new parent (the tool's input check
				// refuses it first); the move's other input is the page's own.
				if placeID == pageID {
					return &mcpPageMoveFailure{status: pageMetadataParentConflict, refusal: refusedPlace(true, "the new parent is the page itself or a page inside it", false, false)}
				}
				return &mcpPageMoveFailure{}
			}
			response, status, err := applyPageMetadataTransaction(
				txApp, authority.PrincipalID, pageID, metadataInput, batchHash,
			)
			if err != nil || status != pageMetadataApplied {
				failure := &mcpPageMoveFailure{err: err, status: status}
				if isPageInTrashRefusal(err) {
					failure.answer = mcpPageMoveInTrash(txApp, pageID, written[index])
				}
				if status == pageMetadataParentConflict {
					failure.refusal = pageParentConflictReason(txApp, authority.PrincipalID, pageID, metadataInput, pageLockIgnored)
				}
				return failure
			}
			parent := notionMCPMovedPageParent{Type: "page_id", PageID: response.Page.ParentID}
			if toPrivate {
				parent = notionMCPMovedPageParent{Type: "workspace"}
			} else if team != "" {
				parent = notionMCPMovedPageParent{Type: "teamspace_id", TeamspaceID: team}
			}
			output.Moved = append(output.Moved, notionMCPMovedPage{
				ID: response.Page.ID, Title: response.Page.Title,
				URL: mcpPageAddress(txApp, authority, response.Page.ID), Parent: parent, Duplicate: response.Receipt.Duplicate,
			})
		}
		return together.settle(txApp)
	})
	if err != nil {
		failure := &mcpPageMoveFailure{}
		if errors.As(err, &failure) {
			if failure.answer != nil {
				return nil, notionMCPMovePagesOutput{}, failure.answer
			}
			return nil, notionMCPMovePagesOutput{}, mcpPageMoveError(failure.err, failure.status, failure.refusal)
		}
		return nil, notionMCPMovePagesOutput{}, mcpPageMoveError(err, pageMetadataApplied, nil)
	}
	// A database moved is answered by the ID the agent named it by.
	for index, entry := range output.Moved {
		if named, ok := databases[entry.ID]; ok {
			output.Moved[index].ID = named
		}
	}
	return nil, output, nil
}

func normalizeMCPMovePageIDs(input []string, parentID string) ([]string, bool) {
	if len(input) == 0 || len(input) > mcpMovePagesMaximumItems {
		return nil, false
	}
	seen := make(map[string]struct{}, len(input))
	pageIDs := make([]string, len(input))
	for index, rawID := range input {
		pageID := strings.TrimSpace(rawID)
		if pageID == "" || len(pageID) > maxWorkspacePermissionIdentifierLength || pageID == parentID {
			return nil, false
		}
		if _, duplicate := seen[pageID]; duplicate {
			return nil, false
		}
		seen[pageID] = struct{}{}
		pageIDs[index] = pageID
	}
	return pageIDs, true
}

type mcpPageMoveFailure struct {
	err     error
	status  pageMetadataMutationStatus
	refusal *pageParentRefusal
	// answer is the refusal in the tool's own words, when it is said already.
	answer error
}

func (failure *mcpPageMoveFailure) Error() string {
	return "mcp page move admission failed"
}

func mcpPageMoveMutationID(connectionID, seed string, index int) string {
	digest := sha256.Sum256([]byte(
		"leafen:mcp-page-move:v1\x00" + connectionID + "\x00" + seed + "\x00" + strconv.Itoa(index),
	))
	return "mcp-page-move-" + hex.EncodeToString(digest[:])
}

func mcpPageMoveBatchHash(parentID string, pageIDs []string) string {
	payload := "leafen:mcp-page-move-batch:v1\x00" + parentID
	for _, pageID := range pageIDs {
		payload += "\x00" + strconv.Itoa(len(pageID)) + ":" + pageID
	}
	digest := sha256.Sum256([]byte(payload))
	return hex.EncodeToString(digest[:])
}

// mcpPageMoveInTrash is why the trash refuses a page its move
// (placePageMetadataInputAgainstTrash), and what to do first: the page is in
// the trash itself, named as the agent wrote it, or its new parent is.
// Answered as a failure to try once more, the same call failed each time.
func mcpPageMoveInTrash(app core.App, pageID, written string) error {
	page, err := app.FindRecordById(pagesCollection, pageID)
	if err != nil {
		return mcpRefusedUnlessStorage(errMCPCantMovePage, err)
	}
	if page.GetBool("in_trash") {
		return mcpInvalid("%s is in the trash: restore it first (notion-restore-pages), then move it", written)
	}
	return errMCPMoveParentInTrash
}

func mcpPageMoveError(err error, status pageMetadataMutationStatus, refusal *pageParentRefusal) error {
	if isPermissionDenied(err) || status == pageMetadataPageMissing {
		return errMCPCantMovePage
	}
	// A replacement of the page's content under way is said as every tool says
	// it (mcpPageReplacing), not as a failure to try once more.
	if status == pageMetadataReplacementLocked {
		return mcpPageReplacing()
	}
	// A new parent the account only views is refused as Leafen's routes and
	// a move into a database it only views refuse it (destination_read_only_refusal.go).
	var viewOnly *refusedForReason
	if status == pageMetadataParentConflict && refusal != nil && errors.As(refusal.answer, &viewOnly) && viewOnly.code == errorCodeDestinationReadOnly {
		return mcpPageConversionError(refusal.answer)
	}
	// The place's own reason, read again by the check the move ran
	// (page_metadata_place.go); none found again, the place changed meanwhile.
	if status == pageMetadataParentConflict && refusal != nil {
		return mcpInvalid("the new parent can't take it: %s", refusal.reason)
	}
	if status == pageMetadataParentConflict {
		return mcpInvalid("the new parent refused it but no longer says why, so it changed meanwhile: fetch the parent and the page, then move it again")
	}
	// A page's own rule refusing it, such as People's, in its words.
	if requestError := (*graphRequestError)(nil); errors.As(err, &requestError) && requestError.status == http.StatusBadRequest {
		return mcpGraphReason(errMCPToolInvalid, err)
	}
	// A change met at the page's cursor, a move's ID met before (each call
	// moves under IDs of its own), or what failed: the call's failure, its
	// cause kept.
	return failedBecause(errMCPToolFailed, err)
}
