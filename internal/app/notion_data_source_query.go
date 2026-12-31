package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// POST /v1/data_sources/{id}/query returns the row pages the official filter
// and sorts select, a page at a time. A request runs the native query afresh
// unless its cursor goes on through the rows an earlier answer to the same
// query kept, and a cursor names the row page the next page starts at
// (notion_data_source_query_cursor.go, notion_data_source_query_snapshot.go). Rows that are not archived answer
// by default and archived rows with is_archived; the archive partition
// applies before filter and sorts. Leafen data sources hold only
// pages, so a query for data source results answers with an empty list.

type notionDataSourceQueryRequest struct {
	Filter      json.RawMessage    `json:"filter"`
	Sorts       json.RawMessage    `json:"sorts"`
	StartCursor *string            `json:"start_cursor"`
	PageSize    *notionWholeNumber `json:"page_size"`
	IsArchived  *bool              `json:"is_archived"`
	ResultType  *string            `json:"result_type"`
}

func serveNotionDataSourceQuery(event *core.RequestEvent, publicID string) error {
	workspace, ok, err := authorizeNotionWorkspaceOperation(event, "pages:read", permissionWorkspaceRead)
	if err != nil || !ok {
		return err
	}
	identity, err := resolveNotionObjectIdentity(event.App, notionObjectIdentityDataSource, publicID)
	if errors.Is(err, errInvalidNotionObjectIdentity) ||
		err == nil && identity.Workspace != workspace.Identity.WorkspaceID {
		return notionPageNotFound(event)
	}
	if err != nil {
		return notionDataSourceReadError(event, err)
	}
	authorization, err := authorizeNotionDataSourceParentCurrent(
		event.App, workspace.Identity, identity.InternalID, permissionWorkspaceRead,
	)
	if err == nil {
		// One under a page in the trash isn't found for a query either
		// (notion_trash_reads.go).
		var place notionTrashPlace
		if place, err = notionPageTrashPlace(event.App, authorization.Container.PageID); err == nil && place.inTrash() {
			err = errDatabaseRowPageNotFound
		}
	}
	if err != nil {
		return notionDataSourceReadError(event, err)
	}
	input := notionDataSourceQueryRequest{}
	if err := bindNotionStrictJSON(event, &input); err != nil && !errors.Is(err, io.EOF) {
		return notionBindRefused(event, err)
	}
	pageSize := 100
	if input.PageSize != nil {
		// Here 0 is refused, though a list's own size elsewhere (seen 2026-11-04).
		if *input.PageSize < 1 {
			return notionPageValidationError(event, "page_size must be 1 or more.")
		}
		pageSize = min(int(*input.PageSize), 100)
	}
	if input.ResultType != nil && *input.ResultType != "page" && *input.ResultType != "data_source" {
		return notionPageValidationError(event, "result_type must be page or data_source.")
	}
	// A property the connection sees in no row is one the source doesn't
	// have, a property Notion's finds none of (seen 2026-10-12).
	scope, err := notionViewReaderScope(event.App, notionViewLocation{
		WorkspaceID: workspace.Identity.WorkspaceID, DataSourceID: identity.InternalID,
		SourcePageID: authorization.Container.PageID,
	}, workspace.Identity.PrincipalID)
	if err != nil {
		return notionDataSourceReadError(event, err)
	}
	scope = scope.withTimestampSorts()
	scope.statusGroups = notionAPIReadingOf(event.Request).StatusGroups
	if name, unknown := notionUnknownAnsweredProperty(event.Request.URL.Query(), scope); unknown {
		return notionPageValidationError(event, fmt.Sprintf("No property of this data source has the name or ID %q, which filter_properties names.", name))
	}
	filterGroup, err := scope.nativeViewFilterGroup(input.Filter)
	if err != nil {
		return notionDataSourceMutationError(event, err)
	}
	sorts, err := scope.nativeViewSorts(input.Sorts)
	if err != nil {
		return notionDataSourceMutationError(event, err)
	}
	// A row is archived itself or with the archived page holding its
	// database, which archives every row.
	wantArchived := input.IsArchived != nil && *input.IsArchived
	_, containerArchived, err := loadPageArchiveEffect(event.App, authorization.Container.PageID)
	if err != nil {
		return notionDataSourceReadError(event, err)
	}
	archiveScope := databaseArchiveScopeActive
	if wantArchived && containerArchived {
		archiveScope = databaseArchiveScopeAll
	} else if wantArchived {
		archiveScope = databaseArchiveScopeArchived
	}
	queriesRows := (wantArchived || !containerArchived) && (input.ResultType == nil || *input.ResultType == "page")
	// The name the answer goes on under (notion_data_source_query_cursor.go).
	name, row, query := "", "", notionQuerySnapshotQuery(workspace.Identity, identity.InternalID, input)
	if input.StartCursor != nil && *input.StartCursor != "" {
		var refused string
		var read bool
		if name, row, refused, read = readNotionQueryCursor(*input.StartCursor); !read {
			return notionStartCursorRefused(event, refused)
		}
	}
	standing, kept, incomplete, named := heldNotionQuerySnapshot(event.App, name, query, row)
	answer, next := []string{}, ""
	if standing == notionQuerySnapshotOwn && queriesRows {
		// What the name kept, from the row its cursor names.
		if named == "" {
			if named, err = notionQueryCursorRowID(event.App, workspace.Identity, row); err != nil {
				return notionDataSourceReadError(event, err)
			}
		}
		offset := slices.Index(kept, named)
		if named == "" || offset < 0 {
			return notionStartCursorRefused(event, row)
		}
		answer, next, err = notionQuerySnapshotPage(
			event.App, workspace.Identity.PrincipalID, authorization.Container.PageID, identity.InternalID,
			archiveScope, kept, offset, pageSize,
		)
		if err != nil {
			return notionDataSourceReadError(event, err)
		}
	} else {
		rows := []string{}
		incomplete = false
		if queriesRows {
			rows, incomplete, err = collectNotionDataSourceRows(
				event.App, workspace.Identity, authorization.Container.PageID, identity.InternalID,
				filterGroup, sorts, nil, archiveScope,
			)
			if err != nil {
				return notionDataSourceMutationError(event, err)
			}
		}
		offset := 0
		if row != "" {
			start, starts, refused, err := notionDataSourceQueryOffset(event.App, workspace.Identity, rows, name, row)
			if err != nil {
				return notionDataSourceReadError(event, err)
			}
			if !starts {
				return notionStartCursorRefused(event, refused)
			}
			offset = start
		}
		end := min(offset+pageSize, len(rows))
		answer = rows[offset:end]
		if end < len(rows) {
			next = rows[end]
			if name == "" {
				name = newNotionQuerySnapshotName()
				standing = notionQuerySnapshotUnknown
			}
			if standing == notionQuerySnapshotUnknown {
				keepNotionQuerySnapshot(event.App, name, query, rows, incomplete)
				standing = notionQuerySnapshotOwn
			}
		}
	}
	answered := notionAnsweredProperties(event.Request)
	results := make([]any, 0, len(answer))
	recordAPIReads(event.App, workspace.Identity, sortedReadIDs("row", contentReadList, answer))
	pages, err := loadNotionDatabaseRowPageResponses(event, workspace.Identity, answer, permissionWorkspaceRead)
	if err != nil {
		return notionDataSourceReadError(event, err)
	}
	for _, page := range pages {
		page["properties"] = answered(page["properties"])
		results = append(results, page)
	}
	var nextCursor any
	if next != "" {
		publicID, err := ensureNotionObjectIdentity(event.App, notionObjectIdentityRowPage, workspace.Identity.WorkspaceID, next)
		if err != nil {
			return notionDataSourceReadError(event, err)
		}
		if standing == notionQuerySnapshotOwn {
			noteNotionQuerySnapshotCursor(event.App, name, publicID, next)
		}
		nextCursor = notionDataSourceQueryCursor(name, publicID)
	}
	// Notion's answer names a request_status only when it stopped short
	// (seen 2026-10-04: a complete query answer has none), and its request.
	response := map[string]any{
		"object": "list", "results": results, "next_cursor": nextCursor, "has_more": nextCursor != nil,
		"type": "page_or_data_source", "page_or_data_source": map[string]any{},
	}
	if incomplete {
		response["request_status"] = map[string]any{"type": "incomplete", "incomplete_reason": "query_result_limit_reached"}
	}
	return writeNotionJSON(event, http.StatusOK, response)
}

// notionDataSourceQueryProperties reads filter_properties, which names
// properties by name or by public ID, encoded or not (seen 2026-11-09: Notion
// takes "Num", "y%7C%3B%5C" and "y|;\"); nil keeps every property.
func notionDataSourceQueryProperties(query url.Values) map[string]struct{} {
	names := notionFilterPropertyNames(query)
	if len(names) == 0 {
		return nil
	}
	wanted := make(map[string]struct{}, len(names)*2)
	for _, name := range names {
		wanted[name] = struct{}{}
		wanted[notionPropertyIDKey(name)] = struct{}{}
	}
	return wanted
}

func notionFilterPropertyNames(query url.Values) []string {
	return append(query["filter_properties[]"], query["filter_properties"]...)
}

// notionAnsweredProperties picks the properties a query or a search gives of
// each database page: those filter_properties names, or without it every one,
// or the title alone where the request's version gives that.
func notionAnsweredProperties(request *http.Request) func(properties any) any {
	wanted := notionDataSourceQueryProperties(request.URL.Query())
	switch {
	case wanted != nil:
		return func(properties any) any { return notionDataSourceQuerySelectedProperties(properties, wanted) }
	case notionAPIReadingOf(request).TitlesAlone:
		return notionTitleAlone
	}
	return func(properties any) any { return properties }
}

// notionUnknownAnsweredProperty is the first name in a data source query's
// filter_properties that no property of it has, which every version refuses; a
// search, whose pages come of many data sources, passes it over at each.
func notionUnknownAnsweredProperty(query url.Values, scope notionViewFilterScope) (string, bool) {
	for _, name := range notionFilterPropertyNames(query) {
		if _, found := scope.named(name); !found {
			return name, true
		}
	}
	return "", false
}

func notionTitleAlone(properties any) any {
	title := notionPropertyObjects{}
	all, ok := properties.(notionPropertyObjects)
	if !ok {
		all, _ = properties.(map[string]any)
	}
	for name, value := range all {
		if object, _ := value.(map[string]any); object["type"] == "title" {
			title[name] = value
		}
	}
	return title
}

func notionDataSourceQuerySelectedProperties(properties any, wanted map[string]struct{}) notionPropertyObjects {
	selected := notionPropertyObjects{}
	all, ok := properties.(notionPropertyObjects)
	if !ok {
		all, _ = properties.(map[string]any)
	}
	for name, value := range all {
		id := ""
		if object, ok := value.(map[string]any); ok {
			id, _ = object["id"].(string)
		}
		_, byName := wanted[name]
		_, byID := wanted[notionPropertyIDKey(id)]
		if byName || byID {
			selected[name] = value
		}
	}
	return selected
}
