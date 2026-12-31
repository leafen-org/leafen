package app

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A page's words are read as Markdown by one operation, GET
// /pages/{pageId}/markdown. The screen takes them from the page's
// collaborative document, which a program can't use, and only agents had
// them as Markdown, through leafen_fetch: an app a person let read their
// pages read everything of a page but its text, and asked for an agent's
// connection, which may change and delete, to get it. leafen_fetch is the
// same operation in the tool's names (readPageMarkdown), so a page reads the
// same through both, and what one keeps from a reader — a page closed to
// them, its name in a mention, a property or an email they may not see — the
// other does.

// pageMarkdownDoor is the way a page's Markdown is asked for.
type pageMarkdownDoor struct {
	// reader is who reads it, within what their connection reaches.
	reader mcpAuthority
	// refused is why the page didn't open (authorizeMCPPageRead), in the
	// door's words.
	refused func(pageID string, err error) error
	// opened notes the page read in the read log, as the door's reads are.
	opened func(workspaceID string, read contentRead)
}

// readPageMarkdown reads a page: its body (readPageMarkdownBody), a database
// page's values, and the versions of the stored files it holds.
func readPageMarkdown(ctx context.Context, app core.App, door pageMarkdownDoor, input mcpFetchInput) (pageMarkdownResponse, error) {
	page, err := readPageMarkdownBody(ctx, app, door, input)
	if err != nil {
		return pageMarkdownResponse{}, err
	}
	if page.Properties, err = mcpFetchedPageProperties(app, door.reader, page.ID); err != nil {
		return pageMarkdownResponse{}, failedBecause(errMCPToolFailed, err)
	}
	versions, err := mcpFetchFileVersions(app, door.reader, page.Content, page.ID)
	if err != nil {
		return pageMarkdownResponse{}, err
	}
	for _, version := range versions {
		page.FileVersions = append(page.FileVersions, pageMarkdownFileVersion(version))
	}
	return page, nil
}

// readPageMarkdownBody reads a page's title, address and body, for a reader
// who may open it and whose connection reaches it.
func readPageMarkdownBody(ctx context.Context, app core.App, door pageMarkdownDoor, input mcpFetchInput) (pageMarkdownResponse, error) {
	authority := door.reader
	pageID := strings.TrimSpace(input.ID)
	if pageID == "" {
		return pageMarkdownResponse{}, mcpInvalid("id names the page: its ID or address")
	}
	authorization, err := authorizeMCPPageRead(app, authority.PrincipalID, pageID)
	if err != nil {
		return pageMarkdownResponse{}, door.refused(pageID, err)
	}
	if !mcpAuthorityReachesPage(app, authority, authorization.Page) {
		return pageMarkdownResponse{}, errMCPOutsideTokenPages
	}
	workspaceID := strings.TrimSpace(input.WorkspaceID)
	if !mcpInWorkspace(app, workspaceID, authorization.Workspace.WorkspaceID) {
		return pageMarkdownResponse{}, mcpDenied("that page isn't in workspace_id's workspace")
	}
	workspace, err := selectMCPWorkspace(app, authority, mcpWorkspaceInput{PageChecked: true,
		WorkspaceID: authorization.Workspace.WorkspaceID,
	}, permissionWorkspaceRead)
	if err != nil || authorization.Workspace.WorkspaceID != workspace.WorkspaceID {
		return pageMarkdownResponse{}, mcpRefusedUnlessStorage(errMCPOutsideConnection, err)
	}
	page, err := mcpPageRecordResponse(app, authorization.Page)
	if err != nil {
		return pageMarkdownResponse{}, failedBecause(errMCPToolFailed, err)
	}
	content, truncated, version, err := mcpFetchedPageBody(ctx, app, authority, authorization.Page, authorization.Workspace.OwnerID, input.Discussions)
	if err != nil {
		return pageMarkdownResponse{}, failedBecause(errMCPToolFailed, err)
	}
	// A template without a title of its own reads as its name in the menu.
	if isDatabaseTemplatePageRecord(authorization.Page) {
		// dropped read: the heading's words only; unread, it reads untitled.
		_, _ = queryRow(app.DB().NewQuery(`
			SELECT COALESCE(NULLIF([[title]], ''), [[name]]) FROM {{leafen_database_templates}} WHERE [[id]] = {:id}
		`).Bind(dbx.Params{"id": page.ID}), &page.Title)
	}
	kind := "page"
	if isDatabaseRowPageRecord(authorization.Page) {
		kind = "row"
	}
	// Its title's mention of a page closed to the reader reads "Untitled"
	// (mcp_reader_mentions.go), a database page's and any other page's alike.
	page.Title = mcpRowTitleAsRead(app, mcpReaderCloses(app, authority), page.ID, page.Title)
	archived := ""
	if !page.InTrash {
		if archived, err = mcpArchivedPage(app, authority, page.ID); err != nil {
			return pageMarkdownResponse{}, failedBecause(errMCPToolFailed, err)
		}
	}
	door.opened(workspace.WorkspaceID, contentRead{Kind: kind, ID: page.ID, How: contentReadOpen})
	return pageMarkdownResponse{
		ID: page.ID, WorkspaceID: page.WorkspaceID, Title: page.Title,
		Content: content, URL: mcpPageAddress(app, authority, page.ID),
		Revision: page.Revision, Version: version, Truncated: truncated, InTrash: page.InTrash, Archived: archived != "",
	}, nil
}

func registerPageMarkdownRoutes(event *core.ServeEvent) {
	event.Router.Route(pageMarkdownReadMethod, apiRoot+pageMarkdownReadPath, servePageMarkdown)
}

// servePageMarkdown answers GET /pages/{pageId}/markdown.
func servePageMarkdown(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	failed := func(err error) error {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodePageMarkdownFailed, "Couldn't read the page.", err)
	}
	pageID := strings.TrimSpace(event.Request.PathValue("pageId"))
	reader, err := nativePageReader(event, user.Id, pageID)
	if err != nil {
		return failed(err)
	}
	page, err := readPageMarkdown(event.Request.Context(), event.App, pageMarkdownDoor{
		reader:  reader,
		refused: func(_ string, err error) error { return err },
		opened: func(workspaceID string, read contentRead) {
			recordRequestReads(event, workspaceID, user.Id, read)
		},
	}, mcpFetchInput{ID: pageID})
	switch {
	case err == nil:
		return event.JSON(http.StatusOK, page)
	case isGuestMFARequired(err):
		return guestMFAAPIError(event)
	case isPermissionDenied(err), errors.Is(err, errMCPScopeDenied), errors.Is(err, errMCPToolInvalid):
		// Held by an operation under way, whoever may open it hears which.
		if busy := pageHeldForMember(event.App, user.Id, pageID); busy != "" {
			return apiError(event, http.StatusLocked, errorCodePageBusy, pageBusyMessage(busy))
		}
		return apiError(event, http.StatusNotFound, errorCodePageNotFound, "Page not found.")
	case errors.Is(err, errNotionPageMarkdownChanged):
		return apiError(event, http.StatusConflict, errorCodePageMarkdownChanged, "The page changed while it was being read. Read it again.")
	default:
		return failed(err)
	}
}

// nativePageReader is who a call of the native API reads a page as: an
// agent's leafen_call, its connection as it stands; a key's, its person
// within the workspaces it reaches, which authenticateUserKey judged with
// its scope and its organizations' rules before the call came here; and a
// person in the app, themselves in the page's workspace.
func nativePageReader(event *core.RequestEvent, userID, pageID string) (mcpAuthority, error) {
	key, keyed := userKeyOf(event)
	if keyed && key.MCP != nil {
		return key.MCP.Authority, nil
	}
	reader := mcpAuthority{
		PrincipalID: userID, Resource: requestOrigin(event.Request) + apiRoot, Clock: personLocation(event.App, userID), nativeCall: true,
	}
	if keyed {
		reader.WorkspaceIDs, reader.connectionNarrowing = slices.Clone(key.WorkspaceIDs), key.connectionNarrowing
	} else {
		page, err := findRecordRemembered(event.App, pagesCollection, pageID)
		if storageFailure(err) {
			return mcpAuthority{}, err
		}
		if err == nil {
			// Whether they may open it there is decided as it is read.
			reader.WorkspaceIDs = []string{page.GetString("workspace")}
			reader.asPerson = true
		}
	}
	for _, workspaceID := range reader.WorkspaceIDs {
		reader.ScopedWorkspaces = append(reader.ScopedWorkspaces, mcpGovernanceWorkspace{ID: workspaceID})
	}
	return reader, nil
}
