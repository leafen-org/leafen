package app

import (
	"encoding/json"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The page paths whose request a database row's page takes on its row's own
// route said as that route takes it (page_row_paths.go): its copy beside it,
// its deletion for good and its going into another database, each with the
// row's revision as it stands unless the request sends one (each path's
// record holds it, read for a row's page alone — database_row_action_fields.go),
// answered as the page's path answers; its content as a whole,
// which a row's page keeps in its body, is refused with the ways it changes
// (2026-11-30: a copy of an item by its page's id was refused as one under a
// page it couldn't be added to, and its deletion for good, its content and
// its turning into a row answered that it wasn't there).

const itemCopyRefusal = "A database row's page is copied beside it, in its database, with its own title and content, as " +
	"POST /database-rows/{rowId}/page/duplicate copies it: send no title and no withoutContent, and rename the copy after " +
	"with PATCH /pages/{id}/metadata. To copy it out as a page, send destinationParentId, destinationTeamspaceId or toPrivatePages."

const itemIntoDatabaseRefusal = "This page is a database row already: it goes into another database with dataSourceId alone " +
	"(and preview, acceptDroppedPropertyIds or omitMissingProperties), at that database's end, as POST /database-rows/{rowId}/page/move moves it."

// itemRevision is the row's revision a request sends, or the row's as it
// stands.
func itemRevision(sent int, item databaseRowPageAuthority) int {
	if sent > 0 {
		return sent
	}
	return item.AuthorityRevision
}

func itemPageYgo(event *core.RequestEvent) *pocketBaseYgoPersistence {
	persistence, _ := event.App.Store().Get(ygoPersistenceStoreKey).(*pocketBaseYgoPersistence)
	return persistence
}

// itemCopiedBeside is a page's copy (POST /pages/{pageId}/duplicate) of a
// row's page: beside it, where a page's copy goes unless told, or in its own
// database named, it is its database's copy of the row; elsewhere — under
// another page, at a place's top, in private pages — a page's copy, as
// before. A template's copy is a page's.
func itemCopiedBeside(event *core.RequestEvent, item databaseRowPageAuthority) (*rowRouteRequest, bool, error) {
	ygo := itemPageYgo(event)
	if item.Template || ygo == nil || rereadableRequestBody(event) != nil {
		return nil, false, nil
	}
	input := pageDuplicationInput{}
	sent := struct {
		DestinationParentID *string `json:"destinationParentId"`
	}{}
	// One it can't read, or with no request ID, the page's path refuses.
	if event.BindBody(&input) != nil || event.BindBody(&sent) != nil || strings.TrimSpace(input.RequestID) == "" ||
		input.ToPrivatePages || input.DestinationWorkspaceID != "" || input.DestinationTeamspaceID != "" || input.DestinationDataSourceID != "" {
		return nil, false, nil
	}
	if sent.DestinationParentID != nil {
		parent := notionDashedUUID(strings.TrimPrefix(strings.TrimSpace(*sent.DestinationParentID), mcpDataSourceURLPrefix))
		sources, err := rowPageMoveSources(event.App, item, parent)
		if err != nil {
			return nil, true, err
		}
		if len(sources) != 1 || sources[0] != item.DataSourceID {
			return nil, false, nil
		}
	}
	if strings.TrimSpace(input.Title) != "" || input.WithoutContent {
		return nil, true, apiError(event, http.StatusBadRequest, errorCodePageDuplicationInvalid, itemCopyRefusal)
	}
	return &rowRouteRequest{
		run: ygo.duplicateDatabaseRowPage,
		body: map[string]any{"requestId": strings.TrimSpace(input.RequestID),
			"expectedAuthorityRevision": itemRevision(input.ExpectedAuthorityRevision, item)},
		answer: answerItemCopy,
	}, false, nil
}

// itemCopyResponse is a row's copy answered as a page's: done, its copy the
// row's, with the row's own answer beside it.
type itemCopyResponse struct {
	pageDuplicationResponse
	RowID             string `json:"rowId"`
	ContainerPageID   string `json:"containerPageId"`
	AuthorityRevision int    `json:"authorityRevision"`
	CopyingDatabases  bool   `json:"copyingDatabases,omitzero"`
}

func answerItemCopy(event *core.RequestEvent, answer *rowRouteAnswer) error {
	copied := databaseRowPageActionResponse{}
	if json.Unmarshal(answer.body.Bytes(), &copied) != nil {
		return answer.passOn(event)
	}
	return event.JSON(http.StatusOK, itemCopyResponse{
		pageDuplicationResponse: pageDuplicationResponse{
			SourceRootPageID: strings.TrimSpace(event.Request.PathValue("pageId")), TargetRootPageID: copied.RowID,
			Status: pageDuplicationStatusCompleted, Phase: pageDuplicationPhaseCompleted, Duplicate: copied.Duplicate,
		},
		RowID: copied.RowID, ContainerPageID: copied.ContainerPageID, AuthorityRevision: copied.AuthorityRevision,
		CopyingDatabases: copied.CopyingDatabases,
	})
}

// itemDeletedForGood is a page's deletion for good (POST
// /pages/{pageId}/permanent-delete) of a row's page in the trash, a
// template's too: its row's own, which asks its person as the page's does.
func itemDeletedForGood(event *core.RequestEvent, item databaseRowPageAuthority) (*rowRouteRequest, bool, error) {
	if rereadableRequestBody(event) != nil {
		return nil, false, nil
	}
	sent := pagePermanentDeleteInput{}
	// One it can't read, or with no request ID, the page's path refuses.
	if event.BindBody(&sent) != nil || strings.TrimSpace(sent.RequestID) == "" {
		return nil, false, nil
	}
	return &rowRouteRequest{
		run: deleteDatabaseRowPagePermanently,
		body: map[string]any{"requestId": strings.TrimSpace(sent.RequestID),
			"expectedAuthorityRevision": itemRevision(sent.ExpectedAuthorityRevision, item)},
		answer: answerItemDeleted,
	}, false, nil
}

// itemDeletedResponse is a row's deletion for good answered as a page's,
// with the row's own answer beside it.
type itemDeletedResponse struct {
	pagePermanentDeleteResponse
	RowID             string `json:"rowId"`
	ContainerPageID   string `json:"containerPageId"`
	AuthorityRevision int    `json:"authorityRevision"`
}

func answerItemDeleted(event *core.RequestEvent, answer *rowRouteAnswer) error {
	deleted := databaseRowPageActionResponse{}
	if json.Unmarshal(answer.body.Bytes(), &deleted) != nil {
		return answer.passOn(event)
	}
	phase := pagePermanentDeletePhaseCompleted
	if deleted.Status != pagePermanentDeleteStatusCompleted {
		phase = pagePermanentDeletePhaseCleaning
	}
	return event.JSON(answer.status, itemDeletedResponse{
		pagePermanentDeleteResponse: pagePermanentDeleteResponse{
			JobID: deleted.JobID, RootPageID: deleted.RowID, Status: deleted.Status, Phase: phase, Duplicate: deleted.Duplicate,
		},
		RowID: deleted.RowID, ContainerPageID: deleted.ContainerPageID, AuthorityRevision: deleted.AuthorityRevision,
	})
}

// itemIntoDatabase is a page's turning into a database's row (POST
// /pages/{pageId}/database-row) asked of a row's page: into another
// database, its row's move there; into its own, the row as it is.
func itemIntoDatabase(event *core.RequestEvent, item databaseRowPageAuthority) (*rowRouteRequest, bool, error) {
	ygo := itemPageYgo(event)
	if item.Template || ygo == nil || rereadableRequestBody(event) != nil {
		return nil, false, nil
	}
	input := databaseRowPageFromPageInput{}
	// One it can't read, or that names no database, the page's path refuses.
	if event.BindBody(&input) != nil || strings.TrimSpace(input.RequestID) == "" ||
		strings.TrimSpace(input.DataSourceID) == "" {
		return nil, false, nil
	}
	if input.First || input.Checked != nil || input.CheckedPropertyID != "" || input.Position != "" {
		return nil, true, apiError(event, http.StatusBadRequest, errorCodeDatabaseRowPageInvalid, itemIntoDatabaseRefusal)
	}
	sources, err := rowPageMoveSources(event.App, item,
		notionDashedUUID(strings.TrimPrefix(strings.TrimSpace(input.DataSourceID), mcpDataSourceURLPrefix)))
	if err != nil {
		return nil, true, err
	}
	switch {
	case len(sources) != 1:
		// No database of this workspace's, or one of more data sources: the move says which.
		sources = []string{strings.TrimSpace(input.DataSourceID)}
	case sources[0] == item.DataSourceID:
		return nil, true, event.JSON(http.StatusOK, databaseRowPageActionResponse{
			RowID: item.RowID, ContainerPageID: item.ContainerPageID, AuthorityRevision: item.AuthorityRevision,
		})
	}
	body := map[string]any{"requestId": strings.TrimSpace(input.RequestID), "targetDataSourceId": sources[0],
		"expectedAuthorityRevision": itemRevision(input.ExpectedAuthorityRevision, item)}
	if input.Preview {
		body["preview"] = true
	}
	if len(input.AcceptDroppedPropertyIDs) > 0 {
		body["acceptDroppedPropertyIds"] = input.AcceptDroppedPropertyIDs
	}
	// Told to make none, it makes the other database no property for a value
	// it has none for, as the row's move and an agent's notion-move-pages do.
	if input.OmitMissingProperties {
		body["omitMissingProperties"] = true
	}
	return &rowRouteRequest{run: ygo.moveDatabaseRowPage, body: body}, false, nil
}

// itemContentReplaced refuses a page's content written whole (PATCH
// /pages/{id}) for a row's page, which keeps it in its body, naming the ways
// it changes.
func itemContentReplaced(event *core.RequestEvent, _ databaseRowPageAuthority) (*rowRouteRequest, bool, error) {
	id := strings.TrimSpace(firstPathValue(event, "pageId", "id"))
	return nil, true, apiError(event, http.StatusBadRequest, errorCodeInvalidInput, "This is a database row's page: its body changes with "+
		"POST /pages/"+id+"/content-graph/mutations, its title with PATCH /pages/"+id+"/metadata (with expectedAuthorityRevision, as "+
		"GET /pages/"+id+" reads it) and its other values with POST /database-rows/"+id+"/page/values.")
}
