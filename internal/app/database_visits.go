package app

import (
	"database/sql"
	"errors"
	"net/http"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database held in a page's body that its reader opens alone, as its own
// page, is a visit of theirs too, apart from the page holding it, as
// Notion's: its "전체 페이지로 열기" puts the database among the reader's
// recent pages and its search window leads it by its name thereafter, where
// opening only the page holding it does neither (seen 2026-12-08 in Chrome,
// two tabs at different times: "qzxtrom", one source, led after it was
// opened alone and not before; an untitled one of "qzxmsa" and "qzxmsb" so
// too, by its sources' rows; "qzxpelk", its page opened only, never). The
// visits a database's page list reads (readPageVisitsRoute) carry them
// apart, by its name, its first source's icon and its sources as a search
// result names them (workspaceSearchDatabaseOf), for the lists that read
// them as Notion's search window does (searchVisits.ts); the other lists of
// visits read pages alone. Kept the newest pageVisitsKept per person, while
// the database is in its page and out of the trash, for whoever may read it.

// inlineDatabaseVisitHolder is the page holding a database an ID opens alone:
// one in a page's body — of its own sources' or a linked view of another's,
// which Notion's recent pages and library list once opened alone too (seen
// 2026-12-08 in Chrome, two tabs at different times) — not a full-page
// database's own; none for any other ID.
func inlineDatabaseVisitHolder(app core.App, id string) (string, bool, error) {
	holderID := ""
	err := app.DB().NewQuery(`
		SELECT [[container]].[[page_id]] FROM {{leafen_database_containers}} [[container]]
		JOIN {{leafen_pages}} [[holder]] ON [[holder]].[[id]] = [[container]].[[page_id]]
		WHERE [[container]].[[id]] = {:id} AND [[container]].[[kind]] IN ({:source}, {:linked}) AND [[holder]].[[kind]] != {:kind}
	`).Bind(dbx.Params{"id": id, "kind": pageKindDatabase, "source": databaseContainerKindSource, "linked": databaseContainerKindLinked}).Row(&holderID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return holderID, err == nil, err
}

// recordDatabaseVisit keeps the reader's visit to a database opened alone,
// for one who may read it (databaseVisitReadable).
func recordDatabaseVisit(event *core.RequestEvent, userID, containerID, holderID string) error {
	if err := databaseVisitReadable(event.App, userID, holderID, containerID); err != nil {
		if isPermissionDenied(err) {
			return apiError(event, http.StatusNotFound, errorCodePageVisitNotFound, "Page not found.")
		}
		return pageVisitFailure(event, err)
	}
	now := time.Now()
	err := event.App.RunInTransaction(func(txApp core.App) error {
		params := dbx.Params{"ownerId": userID, "containerId": containerID, "now": now.UnixMilli(), "kept": pageVisitsKept}
		if _, err := txApp.DB().NewQuery(`
			INSERT INTO {{leafen_database_visits}} ([[owner_id]], [[container_id]], [[visited_at]])
			VALUES ({:ownerId}, {:containerId}, {:now})
			ON CONFLICT ([[owner_id]], [[container_id]]) DO UPDATE SET [[visited_at]] = excluded.[[visited_at]]
		`).Bind(params).Execute(); err != nil {
			return err
		}
		_, err := txApp.DB().NewQuery(`
			DELETE FROM {{leafen_database_visits}}
			WHERE [[owner_id]] = {:ownerId} AND [[container_id]] NOT IN (
				SELECT [[container_id]] FROM {{leafen_database_visits}}
				WHERE [[owner_id]] = {:ownerId} ORDER BY [[visited_at]] DESC, [[container_id]] ASC LIMIT {:kept}
			)
		`).Bind(params).Execute()
		return err
	})
	if err != nil {
		return pageVisitFailure(event, err)
	}
	return event.JSON(http.StatusOK, pageVisitWire{PageID: containerID, VisitedAt: now.UTC().Format(time.RFC3339Nano)})
}

// readDatabaseVisits lists the reader's visits to databases opened alone in
// a workspace, newest first, pageVisitsListed at most: each still in its
// page — out of the trash, and its page with it — for a reader who may read
// it (databaseVisitReadable), named as they read it, a view block said so
// (libraryDatabaseVisit).
func readDatabaseVisits(app core.App, userID, workspaceID string) ([]databaseVisitWire, error) {
	stored := []struct {
		ContainerID       string `db:"container_id"`
		HolderID          string `db:"holder_id"`
		VisitedAt         int64  `db:"visited_at"`
		Icon              string `db:"icon"`
		IconType          string `db:"icon_type"`
		Kind              string `db:"kind"`
		DataSourceID      string `db:"data_source_id"`
		SourceContainerID string `db:"source_container_id"`
		SourcePageID      string `db:"source_page_id"`
		ViewBlock         bool   `db:"view_block"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[visit]].[[container_id]], [[container]].[[page_id]] AS [[holder_id]], [[visit]].[[visited_at]],
			COALESCE(` + dataSourceIconSQL("[[source]]") + `, '') AS [[icon]], COALESCE(` + dataSourceIconTypeSQL("[[source]]") + `, '') AS [[icon_type]],
			[[container]].[[kind]], COALESCE([[source]].[[id]], '') AS [[data_source_id]], [[container]].[[source_container_id]],
			COALESCE([[source_container]].[[page_id]], '') AS [[source_page_id]], ` + databaseViewBlockSQL("[[container]]") + ` AS [[view_block]]
		FROM {{leafen_database_visits}} [[visit]]
		CROSS JOIN {{leafen_database_containers}} [[container]] ON [[container]].[[id]] = [[visit]].[[container_id]]
		CROSS JOIN {{leafen_pages}} [[holder]] ON [[holder]].[[id]] = [[container]].[[page_id]]
		LEFT JOIN {{leafen_data_sources}} [[source]] ON [[source]].[[id]] = ` + searchFirstSourceSQL("[[container]]") + `
		LEFT JOIN {{leafen_database_containers}} [[source_container]] ON [[source_container]].[[id]] = [[container]].[[source_container_id]]
		WHERE [[visit]].[[owner_id]] = {:ownerId} AND [[container]].[[workspace_id]] = {:workspaceId}
			AND [[container]].[[kind]] IN ({:source}, {:linked}) AND [[holder]].[[kind]] != {:kind}
			AND [[holder]].[[workspace]] = {:workspaceId} AND +[[holder]].[[in_trash]] = 0
			AND NOT EXISTS (SELECT 1 FROM {{leafen_database_container_trash}} [[trash]] WHERE [[trash]].[[container_id]] = [[container]].[[id]])
		ORDER BY [[visit]].[[visited_at]] DESC, [[visit]].[[container_id]] ASC
		LIMIT {:kept}
	`).Bind(dbx.Params{"ownerId": userID, "workspaceId": workspaceID, "kind": pageKindDatabase, "kept": pageVisitsKept,
		"source": databaseContainerKindSource, "linked": databaseContainerKindLinked}).All(&stored); err != nil {
		return nil, err
	}
	holderIDs := make([]string, 0, len(stored))
	for _, row := range stored {
		holderIDs = append(holderIDs, row.HolderID)
	}
	// A page under a page in the trash went there with it, its databases too.
	trashed, err := loadPageTrashEffects(app, holderIDs)
	if err != nil {
		return nil, err
	}
	closer := readerCloser(app, userID)
	visits := []databaseVisitWire{}
	shown := []string{}
	sourcePages := map[string]bool{}
	for _, row := range stored {
		if len(visits) == pageVisitsListed {
			break
		}
		if _, inTrash := trashed[row.HolderID]; inTrash {
			continue
		}
		if err := databaseVisitReadable(app, userID, row.HolderID, row.ContainerID); err != nil {
			if isPermissionDenied(err) {
				continue
			}
			return nil, err
		}
		// A linked view whose source is closed to the reader isn't listed (sidebar_inline_linked_views.go).
		if readable, err := linkedViewSourceReadable(app, userID, inlineDatabaseContainer{
			ID: row.ContainerID, PageID: row.HolderID, WorkspaceID: workspaceID, Kind: row.Kind,
			SourceContainerID: row.SourceContainerID, SourcePageID: row.SourcePageID,
		}, sourcePages); err != nil || !readable {
			if err != nil {
				return nil, err
			}
			continue
		}
		database, err := workspaceSearchDatabaseOf(app, closer, storedWorkspaceSearchResult{
			PageID: row.ContainerID, ParentID: row.HolderID, InlineDatabase: true,
		}, pageResponse{})
		if err != nil {
			return nil, err
		}
		if row.Kind == databaseContainerKindLinked {
			database.Sources = []workspaceSearchDatabaseSource{{DataSourceID: row.DataSourceID, Linked: true}}
		}
		visits = append(visits, databaseVisitWire{
			VisitedAt: time.UnixMilli(row.VisitedAt).UTC().Format(time.RFC3339Nano),
			Icon:      row.Icon, IconType: row.IconType, Database: *database, ViewBlock: row.ViewBlock,
		})
		shown = append(shown, row.ContainerID)
	}
	titles, _, err := databaseContainerNamesAsRead(app, closer, shown)
	if err != nil {
		return nil, err
	}
	linked, err := linkedViewOwnHeads(app, closer, shown)
	if err != nil {
		return nil, err
	}
	for index := range visits {
		visit := &visits[index]
		visit.Title = titles[visit.Database.ContainerID]
		// A linked view by its own name and icon, its source's name marked
		// linked standing in while it has none, as the sidebar lists it.
		if own, isLinked := linked[visit.Database.ContainerID]; isLinked {
			visit.Database.Sources[0].Title, visit.Title = visit.Title, own.Name.Title
			visit.Icon, visit.IconType = own.Icon, own.IconType
		}
	}
	return visits, nil
}

// libraryDatabaseVisit is what the library shows of a database a page's body
// holds that the reader opened alone, as Notion's library "최근" lists it among
// the pages (seen 2026-12-08 in Chrome, two tabs at different times: "qzxgivo"
// under its page's name as its "출처", made by and last edited as its block
// was, visited when it was opened alone): its name as read, its first
// source's icon, the page holding it, its block's maker and last edit
// (pageBlockLastEdit, else the database's own times) and the reader's visit,
// and whether it is a view block, which goes by "제목 없음" while it has no
// name, as the sidebar names it (database_view_block.go; Notion's library,
// seen 2026-12-08 in Chrome, two tabs at different times: an untitled
// dashboard and a link still waiting for its source opened alone).
// None for a database out of the workspace or one the reader may not read
// (databaseVisitReadable).
func libraryDatabaseVisit(
	app core.App, userID, workspaceID, containerID, holderID string,
) (row libraryPageWire, creatorID, editorID string, ok bool, err error) {
	if err := databaseVisitReadable(app, userID, holderID, containerID); err != nil {
		if isPermissionDenied(err) {
			return row, "", "", false, nil
		}
		return row, "", "", false, err
	}
	stored := struct {
		Created           int64  `db:"created"`
		Updated           int64  `db:"updated"`
		DataSourceID      string `db:"data_source_id"`
		Icon              string `db:"icon"`
		IconType          string `db:"icon_type"`
		VisitedAt         int64  `db:"visited_at"`
		Kind              string `db:"kind"`
		SourceContainerID string `db:"source_container_id"`
		SourcePageID      string `db:"source_page_id"`
		ViewBlock         bool   `db:"view_block"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[container]].[[created]], [[container]].[[updated]], COALESCE([[source]].[[id]], '') AS [[data_source_id]],
			COALESCE(` + dataSourceIconSQL("[[source]]") + `, '') AS [[icon]], COALESCE(` + dataSourceIconTypeSQL("[[source]]") + `, '') AS [[icon_type]],
			COALESCE([[visit]].[[visited_at]], 0) AS [[visited_at]], [[container]].[[kind]], [[container]].[[source_container_id]],
			COALESCE([[source_container]].[[page_id]], '') AS [[source_page_id]], ` + databaseViewBlockSQL("[[container]]") + ` AS [[view_block]]
		FROM {{leafen_database_containers}} [[container]]
		LEFT JOIN {{leafen_data_sources}} [[source]] ON [[source]].[[id]] = ` + searchFirstSourceSQL("[[container]]") + `
		LEFT JOIN {{leafen_database_visits}} [[visit]] ON [[visit]].[[container_id]] = [[container]].[[id]] AND [[visit]].[[owner_id]] = {:ownerId}
		LEFT JOIN {{leafen_database_containers}} [[source_container]] ON [[source_container]].[[id]] = [[container]].[[source_container_id]]
		WHERE [[container]].[[id]] = {:containerId} AND [[container]].[[workspace_id]] = {:workspaceId}
	`).Bind(dbx.Params{"ownerId": userID, "containerId": containerID, "workspaceId": workspaceID}).One(&stored); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return row, "", "", false, nil
		}
		return row, "", "", false, err
	}
	// A linked view whose source is closed to the reader isn't listed (sidebar_inline_linked_views.go).
	if readable, err := linkedViewSourceReadable(app, userID, inlineDatabaseContainer{
		ID: containerID, PageID: holderID, WorkspaceID: workspaceID, Kind: stored.Kind,
		SourceContainerID: stored.SourceContainerID, SourcePageID: stored.SourcePageID,
	}, map[string]bool{}); err != nil || !readable {
		return row, "", "", false, err
	}
	closer := readerCloser(app, userID)
	titles, sources, err := databaseContainerNamesAsRead(app, closer, []string{containerID})
	if err != nil {
		return row, "", "", false, err
	}
	// A linked view by its own name and icon, its source's name marked
	// linked standing in while it has none, as the sidebar lists it.
	linked, err := linkedViewOwnHeads(app, closer, []string{containerID})
	if err != nil {
		return row, "", "", false, err
	}
	if own, isLinked := linked[containerID]; isLinked {
		sources[containerID] = []databaseSourceTitle{{Title: titles[containerID], Linked: true}}
		titles[containerID] = own.Name.Title
		stored.Icon, stored.IconType = own.Icon, own.IconType
	}
	edit, err := pageBlockLastEdit(app, holderID, []string{containerID})
	if err != nil {
		return row, "", "", false, err
	}
	createdAt, updatedAt := stored.Created, stored.Updated
	if edit.CreatedAt > 0 {
		createdAt = edit.CreatedAt
	}
	if edit.EditedAt > 0 {
		updatedAt = edit.EditedAt
	}
	row = libraryPageWire{PageID: containerID, Database: &libraryRowPageWire{
		Title: titles[containerID], Icon: stored.Icon, IconType: stored.IconType, SourceTitles: sources[containerID],
		ContainerPageID: holderID, DataSourceID: stored.DataSourceID,
		CreatedAt: databaseRowPageTime(createdAt), UpdatedAt: databaseRowPageTime(updatedAt),
		CreatedBy: edit.CreatorID, LastEditedBy: edit.EditorID, ViewBlock: stored.ViewBlock,
	}}
	if stored.VisitedAt > 0 {
		row.VisitedAt = time.UnixMilli(stored.VisitedAt).UTC().Format(time.RFC3339Nano)
	}
	return row, edit.CreatorID, edit.EditorID, true, nil
}

// removeDatabaseVisits forgets the person's visits to the databases opened
// alone among the IDs, in the workspace, as "최근 항목에서 제거" takes them off
// the library's "최근" with the pages (removePageVisits).
func removeDatabaseVisits(app core.App, ownerID, workspaceID string, ids []any) (int, error) {
	result, err := app.DB().Delete(databaseVisitsTable, dbx.And(
		dbx.HashExp{"owner_id": ownerID},
		dbx.In("container_id", ids...),
		dbx.NewExp(`[[container_id]] IN (SELECT [[id]] FROM {{leafen_database_containers}} WHERE [[workspace_id]] = {:workspaceId})`,
			dbx.Params{"workspaceId": workspaceID}),
	)).Execute()
	if err != nil {
		return 0, err
	}
	removed, err := result.RowsAffected()
	return int(removed), err
}
