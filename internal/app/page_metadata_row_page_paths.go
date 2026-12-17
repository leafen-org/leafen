package app

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database row's page changes by its page id as any page does (2026-11-22,
// a public issue: an agent locking a row's page took five calls — the lock
// read, the row's whole snapshot for its revision, the row's own lock route
// and a read again — as the page's path refused the lock and named the
// row's). PATCH /pages/{id}/metadata on a row's page goes on, inside, to its
// row's own route for a lock, an archive, the trash, a restore, a move or its
// title (its title value), with the row's revision, expectedAuthorityRevision, which GET /pages/{id}
// and GET /pages/{id}/lock read beside the page (authorityRevision, and the
// row's own state, pageResponseAsItsRow): the
// revision stays the check that no other change came between, as on the
// row's route, whose refusals it passes on. Its icon, cover and style went on
// there before (page_metadata_row_page.go), its favorite is the page's
// (PUT /pages/{pageId}/favorite), and the row's routes stay as they are. The
// rule for every page path given a row's page is page_row_paths.go's.

// rowPageChange is a change a row's own route makes: run is its handler, and
// body what it takes beside the row's revision — but for one whose route
// takes none (its title, a value), which the revision is held to here.
type rowPageChange struct {
	run             func(*core.RequestEvent) error
	body            map[string]any
	takesNoRevision bool
	// made is how long ago the change was made, for one a device kept.
	made *int64
}

const rowPageRevisionMessage = "A database row's page changes with its row's revision: send expectedAuthorityRevision as " +
	"GET /pages/{id} or GET /pages/{id}/lock reads it (authorityRevision)."

const rowPageOneChangeMessage = "Change a database row's page's title, lock, archive, trash or place one at a time, " +
	"and its icon, cover and style in a change of their own."

const rowPageRevisionConflictMessage = "The database row changed since its revision was read: read authorityRevision again " +
	"with GET /pages/{id} and send the change with it."

// changeRowPageOnItsRoutes makes a metadata change that sends the row's
// revision on its row's routes; changed is false where it asks nothing of
// them, which the look's path answers.
func changeRowPageOnItsRoutes(
	event *core.RequestEvent, principalID string, page *core.Record, input pageMetadataInput, sent pageMetadataSentFields,
	rooms workspaceRoomInvalidator, ygo *pocketBaseYgoPersistence,
) (changed bool, err error) {
	// A place kept on a device is of where the page was: moved into its
	// database since, the page stays there (page_state_changes.go).
	if made := input.MadeMsAgo; made != nil && made.ParentID != nil {
		if sent.ParentID != nil || input.TeamspaceID != nil {
			if err := admitPageMove(event.App, page.Id, pageMetadataStateChange(input, made.ParentID)); err != nil {
				return true, answerRowPageStateChanged(event, err)
			}
		}
		input.Position = nil
	}
	// A place among pages or a display has no row route by the page's id.
	if input.Position != nil || input.BacklinksDisplay != nil || input.PageCommentsDisplay != nil || input.InlineCommentsDisplay != nil {
		return true, apiError(event, http.StatusBadRequest, errorCodeInvalidInput, rowPageMetadataRefusal)
	}
	authority, err := authorizeDatabaseRowOrTemplatePage(event.App, principalID, page.Id, permissionWorkspaceRead)
	if errors.Is(err, errDatabaseRowPageNotFound) || isPermissionDenied(err) {
		return true, answerPageMetadataMissing(event, principalID, page.Id)
	}
	if err != nil {
		return true, apiErrorFrom(event, http.StatusInternalServerError, errorCodePageMetadataUpdateFailed, "Couldn't save the page details.", err)
	}
	if sent.ParentID != nil {
		if crossing := rowPageParentCrossing(event.App, principalID, authority, input.ParentID); crossing != nil {
			return true, apiErrorFrom(event, http.StatusBadRequest, errorCodeInvalidInput, "Check parentId.", crossing)
		}
	}
	changes, refusal, err := rowPageChangesAsked(event.App, page, authority, input, sent, rooms, ygo)
	if err != nil {
		return true, apiErrorFrom(event, http.StatusInternalServerError, errorCodePageMetadataUpdateFailed, "Couldn't save the page details.", err)
	}
	looks := input.Icon != nil || input.IconType != nil || input.Cover != nil || input.CoverPosition != nil || input.Font != nil ||
		input.SmallText != nil || input.FullWidth != nil || input.TableOfContentsDisplay != nil
	switch {
	case refusal != "":
		return true, apiError(event, http.StatusBadRequest, errorCodeInvalidInput, refusal)
	case len(changes) == 0:
		return false, nil
	case len(changes) > 1 || looks:
		return true, apiError(event, http.StatusBadRequest, errorCodeInvalidInput, rowPageOneChangeMessage)
	case changes[0].takesNoRevision && input.ExpectedAuthorityRevision != authority.AuthorityRevision:
		return true, apiError(event, http.StatusConflict, errorCodeDatabaseRowPageConflict, rowPageRevisionConflictMessage)
	}
	return true, runRowPageChange(event, principalID, page.Id, input, changes[0])
}

// answerRowPageStateChanged answers a change of a row's page's state
// overtaken by a later one, or one that couldn't be judged.
func answerRowPageStateChanged(event *core.RequestEvent, err error) error {
	if refused := (*graphRequestError)(nil); errors.As(err, &refused) {
		return apiError(event, refused.status, refused.code, refused.message)
	}
	return apiErrorFrom(event, http.StatusInternalServerError, errorCodePageMetadataUpdateFailed, "Couldn't save the page details.", err)
}

// pageResponseAsItsRow is a database row's page as its row has it: in the
// trash when its row is — a row's trash is kept with the row
// (database_row_trash.go), which its page record doesn't say, so a page read
// said a trashed row's page wasn't in the trash (2026-11-22) — and with its
// row's revision, which a change of it sends. Its lock and archive are its
// page record's.
func pageResponseAsItsRow(app core.App, response pageResponse) pageResponse {
	if !response.DatabaseRow {
		return response
	}
	authority, err := loadDatabaseRowPageAuthority(app, response.ID)
	// dropped read: the answer's look only; unread, the page answers as itself
	if err != nil {
		return response
	}
	response.AuthorityRevision = authority.AuthorityRevision
	if authority.TrashedAt != 0 && !response.InTrash {
		trashedAt := time.UnixMilli(authority.TrashedAt).UTC().Format(time.RFC3339Nano)
		response.InTrash, response.TrashedAt = true, &trashedAt
	}
	return response
}

// rowPageAuthorityRevision is a row's page's revision as its reader reads it,
// 0 where the page is no row's or the reader can't open it.
func rowPageAuthorityRevision(app core.App, principalID, pageID string) int {
	authority, err := authorizeDatabaseRowOrTemplatePage(app, principalID, pageID, permissionWorkspaceRead)
	// dropped read: the answer's revision only; unread, none is given and the next change asks it
	if err != nil {
		return 0
	}
	return authority.AuthorityRevision
}

// rowPageChangesAsked are the changes a metadata change asks of a row's own
// routes, each differing from the row as it is; refusal names a change
// asked that has none, a wiki's row's place among its pages.
func rowPageChangesAsked(
	app core.App, page *core.Record, authority databaseRowPageAuthority, input pageMetadataInput, sent pageMetadataSentFields,
	rooms workspaceRoomInvalidator, ygo *pocketBaseYgoPersistence,
) (changes []rowPageChange, refusal string, err error) {
	made := pageStateMadeMsAgo{}
	if input.MadeMsAgo != nil {
		made = *input.MadeMsAgo
	}
	// Its title is its row's title value (2026-11-30: an agent renaming an
	// item by its page's id was sent to the values route).
	if sent.Title != nil && input.Title != page.GetString("title") {
		title, err := rowPageTitleChange(app, authority, input, ygo)
		if title == nil || err != nil {
			return nil, rowPageMetadataRefusal, err
		}
		changes = append(changes, *title)
	}
	if input.IsLocked != nil && *input.IsLocked != authority.Locked {
		changes = append(changes, rowPageChange{
			run:  func(event *core.RequestEvent) error { return setDatabaseRowPageLock(event, rooms) },
			body: map[string]any{"locked": *input.IsLocked}, made: made.IsLocked,
		})
	}
	if input.IsArchived != nil && *input.IsArchived != (authority.ArchivedAt != "") {
		changes = append(changes, rowPageChange{run: setDatabaseRowPageArchive, body: map[string]any{"archived": *input.IsArchived}, made: made.IsArchived})
	}
	// Out of the trash and under a page, or to the top of a place, it is one
	// move that takes it out of the trash as it goes, as a cut row's paste
	// (page_row_conversion_out_of_trash.go); into a database, one at a time.
	restoring := sent.InTrash != nil && !input.InTrash && authority.TrashedAt != 0
	if sent.InTrash != nil && input.InTrash != (authority.TrashedAt != 0) && ygo != nil {
		run := ygo.restoreDatabaseRowPage
		if input.InTrash {
			run = ygo.trashDatabaseRowPage
		}
		changes = append(changes, rowPageChange{run: run, body: map[string]any{"requestId": input.MutationID}, made: made.InTrash})
	}
	// Its parent as a read gives it: its data source; named as an agent's
	// tools name one too, without dashes or as collection://.
	parentID := notionDashedUUID(strings.TrimPrefix(strings.TrimSpace(input.ParentID), mcpDataSourceURLPrefix))
	if (sent.ParentID != nil && parentID != page.GetString("parent_id") || input.TeamspaceID != nil) && ygo != nil {
		var wiki bool
		if _, err := queryRow(app.DB().NewQuery(`SELECT [[wiki]] FROM {{leafen_data_sources}} WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"id": authority.DataSourceID}), &wiki); err != nil {
			return nil, "", err
		}
		if wiki {
			return nil, rowPageMetadataRefusal, nil
		}
		body := map[string]any{"requestId": input.MutationID}
		sources, err := rowPageMoveSources(app, authority, parentID)
		if err != nil {
			return nil, "", err
		}
		switch {
		case len(sources) == 1 && sources[0] == authority.DataSourceID && input.TeamspaceID == nil:
			// Its own database, named by its data source, its full page or its container.
			return changes, "", nil
		case parentID == "":
			body["targetTopLevel"], body["leaveDatabase"] = true, input.LeaveDatabase
			if input.TeamspaceID != nil {
				body["targetTeamspaceId"] = *input.TeamspaceID
			}
		case len(sources) == 1:
			body["targetDataSourceId"] = sources[0]
		case len(sources) > 1:
			return nil, "That database has more than one data source: move the row with POST /database-rows/{rowId}/page/move and targetDataSourceId.", nil
		default:
			// The page it goes under decides its teamspace; it leaves its
			// database as its route has it, when the change says so.
			body["targetPageId"], body["leaveDatabase"] = parentID, input.LeaveDatabase
		}
		if _, out := body["leaveDatabase"]; out && restoring {
			body["fromTrash"], changes = true, changes[:len(changes)-1]
		}
		changes = append(changes, rowPageChange{run: ygo.moveDatabaseRowPage, body: body, made: made.ParentID})
	}
	return changes, "", nil
}

// rowPageParentCrossing refuses a row's page's new parent in another
// workspace — a page there, or a database there by its data source — as such
// (other_workspace_refusal.go), before its row's route reads it as a parent
// it can't find.
func rowPageParentCrossing(app core.App, principalID string, authority databaseRowPageAuthority, parentID string) error {
	parentID = notionDashedUUID(strings.TrimPrefix(strings.TrimSpace(parentID), mcpDataSourceURLPrefix))
	if parentID == "" {
		return nil
	}
	to := pageInOtherWorkspace(app, principalID, parentID, authority.WorkspaceID)
	if to == "" {
		to, _ = dataSourceInOtherWorkspace(app, principalID, databaseRowPageMoveSource(app, parentID), authority.WorkspaceID)
	}
	if to == "" {
		return nil
	}
	return otherWorkspaceRefused(app, "parentId", workspaceCrossing{
		subject: "this row", from: authority.WorkspaceID, place: "its new parent " + parentID, to: to, whole: authority.ContainerPageID,
	})
}

// rowPageMoveSources are the data sources a parent named for a row's page
// is: itself, or those of the database it names by its full page or its
// container (the address an agent's tools give a database). A page holding
// databases in its body is a page the row goes under, not its databases
// (2026-11-27: a row's page given the page holding its database answered 200
// and stayed, and one given a page holding two was said to name a database
// of two data sources).
func rowPageMoveSources(app core.App, authority databaseRowPageAuthority, parentID string) ([]string, error) {
	sources := []string{}
	if parentID == "" {
		return sources, nil
	}
	// A data source's public API ID, as the MCP tools give it.
	if identity, err := resolveNotionObjectIdentity(app, notionObjectIdentityDataSource, parentID); err == nil {
		parentID = identity.InternalID
	}
	// Each way the parent names its sources is read by its key, not by
	// reading the workspace's every source for any of them.
	err := queryColumn(app.DB().NewQuery(`
		SELECT [[id]] FROM {{leafen_data_sources}}
		WHERE [[id]] IN (
				SELECT {:parent}
				UNION ALL SELECT [[on_page]].[[id]] FROM {{leafen_data_sources}} AS [[on_page]]
				WHERE [[on_page]].[[owner]] = {:owner} AND [[on_page]].[[page_id]] = {:parent}
					AND EXISTS (SELECT 1 FROM {{leafen_pages}} WHERE [[id]] = {:parent} AND [[kind]] = {:database})
				UNION ALL SELECT [[data_source_id]] FROM {{leafen_database_container_sources}} WHERE [[container_id]] = {:parent})
			AND +[[owner]] = {:owner} AND +[[workspace_id]] = {:workspace}
		ORDER BY [[id]]
	`).Bind(dbx.Params{"parent": parentID, "owner": authority.OwnerID, "workspace": authority.WorkspaceID, "database": pageKindDatabase}), &sources)
	return sources, err
}

// revisionConflict is a refusal for a revision that changed meanwhile, said
// with where to read it again.
func (answer *rowRouteAnswer) revisionConflict() (map[string]any, bool) {
	refused := map[string]map[string]any{}
	if json.Unmarshal(answer.body.Bytes(), &refused) != nil || refused["error"]["code"] != errorCodeDatabaseRowPageConflict {
		return nil, false
	}
	refused["error"]["message"] = rowPageRevisionConflictMessage
	return map[string]any{"error": refused["error"]}, true
}

// runRowPageChange runs the change on its row's route, as if it were asked
// there with the row's id and revision (askItsRowRoute), and answers as a
// page metadata change does: with the page as it is after it and the row's
// revision; the route's refusal is passed on, a revision that changed
// meanwhile said with where to read it.
func runRowPageChange(event *core.RequestEvent, principalID, pageID string, input pageMetadataInput, change rowPageChange) error {
	switch {
	case change.made != nil:
		change.body["mutationId"], change.body["madeMsAgo"], change.body["after"] = input.MutationID, *change.made, pageMetadataNamedAfter(input)
		if _, action := change.body["requestId"]; action {
			delete(change.body, "mutationId")
			change.body["asHeld"] = true
		}
	case !change.takesNoRevision:
		change.body["expectedAuthorityRevision"] = input.ExpectedAuthorityRevision
	}
	answer, err := askItsRowRoute(event, pageID, rowRouteRequest{run: change.run, body: change.body})
	if answer.status == 0 {
		return err
	}
	if answer.status >= http.StatusBadRequest {
		if conflict, ok := answer.revisionConflict(); ok {
			return event.JSON(answer.status, conflict)
		}
		return answer.passOn(event)
	}
	updated, err := event.App.FindRecordById(pagesCollection, pageID)
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodePageMetadataUpdateFailed, "Couldn't read the page after the change.", err)
	}
	page, err := pageRecordResponseWithWiki(event.App, updated)
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodePageMetadataUpdateFailed, "Couldn't read the page after the change.", err)
	}
	pageResponseAsRead(event.App, principalID, &page)
	return event.JSON(http.StatusOK, pageMetadataResponse{
		Page:    page,
		Receipt: pageMetadataReceipt{MutationID: input.MutationID, Cursor: updated.GetInt("cursor")},
	})
}

// rowPageTitleChange is a row's page's new title as its row's values route
// writes it: its database's title value, with its spans where the change
// sends them; nil for a template's, whose name its database's templates
// keep.
func rowPageTitleChange(app core.App, authority databaseRowPageAuthority, input pageMetadataInput, ygo *pocketBaseYgoPersistence) (*rowPageChange, error) {
	if authority.Template || ygo == nil {
		return nil, nil
	}
	var propertyID string
	found, err := queryRow(app.DB().NewQuery(`SELECT [[id]] FROM {{leafen_database_properties}}
		WHERE [[data_source_id]] = {:sourceId} AND [[type]] = 'title' LIMIT 1`).
		Bind(dbx.Params{"sourceId": authority.DataSourceID}), &propertyID)
	if err != nil || !found {
		return nil, err
	}
	title := map[string]any{"type": "title", "value": input.Title}
	if input.TitleSpans != nil {
		title["spans"] = *input.TitleSpans
	}
	return &rowPageChange{
		run:             writeDatabaseRowPageValues(ygo),
		body:            map[string]any{"mutationId": input.MutationID, "values": map[string]any{propertyID: title}},
		takesNoRevision: true,
	}, nil
}
