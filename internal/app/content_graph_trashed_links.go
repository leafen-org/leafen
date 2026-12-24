package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An inline database alone in the trash that also showed other databases'
// sources opens there with its tabs of them too, as it stood
// (content_graph_trashed_database.go): the tabs as the trash kept them, in
// the database's order, each with its source's properties and rows while its
// reader opens that source, its database out of the trash or in it, and
// naming nothing of one closed to them, as on a page. Before, they were left
// out, and what the database would come back with was seen only once it was
// back.

// readTrashedLinks adds to a page's read the sources of other databases its
// database alone in the trash shows that the reader opens, and which of them
// are in the trash.
func (scope *linkedDatabaseReadScope) readTrashedLinks(
	app core.App, principalID string, current pageAuthorization, pageID string,
) error {
	if scope.trashed == nil || len(scope.trashed.linkedIDs) == 0 {
		return nil
	}
	encoded, err := json.Marshal(scope.trashed.linkedIDs)
	if err != nil {
		return err
	}
	linked := []struct {
		ID      string `db:"id"`
		PageID  string `db:"page_id"`
		InTrash bool   `db:"in_trash"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[source]].[[id]], [[source]].[[page_id]], NOT EXISTS (
			SELECT 1 FROM {{leafen_database_container_sources}} AS [[own]]
			JOIN {{leafen_database_containers}} AS [[container]] ON [[container]].[[id]] = [[own]].[[container_id]]
			WHERE [[own]].[[data_source_id]] = [[source]].[[id]] AND [[own]].[[source_container_id]] = ''
				AND [[container]].[[kind]] = 'source'
				AND NOT EXISTS (SELECT 1 FROM {{leafen_database_container_trash}} AS [[trash]]
					WHERE [[trash]].[[container_id]] = [[container]].[[id]])
		) AS [[in_trash]]
		FROM {{leafen_data_sources}} AS [[source]]
		WHERE [[source]].[[id]] IN (SELECT [[value]] FROM json_each({:ids}))
			AND [[source]].[[owner]] = {:owner} AND [[source]].[[workspace_id]] = {:workspaceId}
			AND NOT ` + dataSourceHeldSQL("[[source]].[[id]]") + `
	`).Bind(dbx.Params{
		"ids": string(encoded), "owner": current.Workspace.OwnerID, "workspaceId": current.Workspace.WorkspaceID,
	}).All(&linked); err != nil {
		return err
	}
	access := newRelationTargetPageAccess(app, principalID, current, pageID)
	for _, source := range linked {
		if principalID == "" || !access.readableSource(source.PageID, source.ID) {
			continue
		}
		if source.PageID != pageID {
			if scope.relationSourcePages == nil {
				scope.relationSourcePages = map[string]string{}
			}
			scope.relationSourcePages[source.ID] = source.PageID
		}
		if source.InTrash && !slices.Contains(scope.sourcesInTrash, source.ID) {
			scope.sourcesInTrash = append(scope.sourcesInTrash, source.ID)
		}
	}
	return access.failed
}

// readViews puts the views the trash kept of it in the window, first of the
// page's views, each by its place among them.
func (trashed *graphTrashedDatabase) readViews(window *graphWindowRead, keys []string) error {
	if trashed == nil || len(trashed.views) == 0 || keys != nil && keys[0] != "" {
		return nil
	}
	next := 0
	if keys != nil {
		read, err := strconv.Atoi(keys[1])
		if err != nil {
			return errors.New("a trashed database's views are read by their place")
		}
		next = read + 1
	}
	for ; next < len(trashed.views) && window.room > 0; next++ {
		view := trashed.views[next]
		var containerID *string
		if view.ContainerID != "" {
			containerID = &view.ContainerID
		}
		payload, err := json.Marshal(map[string]any{
			"id": view.ID, "dataSourceId": view.DataSourceID, "containerId": containerID, "type": view.Type,
			"name": view.Name, "position": view.Position, "config": view.Config,
		})
		if err != nil {
			return err
		}
		window.items = append(window.items, storedGraphReadItem{
			Kind: graphReadKindView, Payload: string(payload),
			SortKey: encodeGraphWindowCursor(graphWindowViews, []string{"", fmt.Sprintf("%06d", next)}),
		})
		window.room--
	}
	return nil
}

// trashedLinkIDs are the sources of other databases a database block's
// content links.
func trashedLinkIDs(content json.RawMessage) []string {
	parsed, err := parseDatabaseContainerBlockContent(content)
	if err != nil {
		return nil
	}
	ids := []string{}
	for _, member := range parsed.linkedMemberList() {
		if strings.TrimSpace(member.DataSourceID) != "" {
			ids = append(ids, member.DataSourceID)
		}
	}
	return ids
}
