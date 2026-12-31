package app

import (
	"cmp"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The pages of a data source in the trash are each a line of the trash
// ("H one row 1 · 〈test page〉 / … / H one"), placed through their
// source. Restoring one takes it out of its database to the person's private
// pages, after asking first, warning that the page goes to
// private pages and loses the access its deleted parent gave; deleting one
// forever deletes that row. A source is in the trash where its
// database keeps it (database_source_trash_in_place.go), with its database's
// block in the trash of deleted blocks (database_container_trash.go), or with
// its database deleted (deleted_databases.go), or with a page in the trash
// that holds its database, however deep. A row sent to the trash on its own
// before its source lists with the source's.

// trashedDataSourcesCTE names, for a WITH clause, a workspace's data sources
// in the trash as [[trashed_source]], each with when it went there, how many
// sources its database holds (an untitled one is called after that,
// databaseTitles.ts) and who sent it there (an empty string where the trash kept no name);
// a source in two of them lists twice. A page sent to
// the trash takes the databases in it, and in the pages under it, there with
// it, the trash then listing their pages ("K row 1 · … / K one" beside "K
// one", a full-page database sent there; "P inline row 1 · … / P inline",
// "P full row 1 · … / P full" and "P sub inline row 1 · … / P sub inline"
// beside "W674 P page", the page holding them).
func trashedDataSourcesCTE() string {
	return trashedPageTreeCTE() + `, [[trashed_source]]([[data_source_id]], [[deleted_at]], [[source_count]], [[deleted_by]]) AS (
		SELECT [[kept]].[[data_source_id]], [[kept]].[[deleted_at]], (
			SELECT COUNT(*) FROM {{leafen_database_container_sources}} AS [[kept_sibling]]
			WHERE [[kept_sibling]].[[container_id]] = [[kept]].[[container_id]] AND [[kept_sibling]].[[source_container_id]] = ''
		), [[kept]].[[deleted_by]]
		FROM {{leafen_data_source_trash_in_place}} AS [[kept]]
		JOIN {{leafen_database_containers}} AS [[kept_container]]
			ON [[kept_container]].[[id]] = [[kept]].[[container_id]] AND [[kept_container]].[[kind]] = 'source'
		WHERE [[kept_container]].[[workspace_id]] = {:workspaceId} AND [[kept]].[[expires_at]] > {:now}
			AND NOT ` + deletionHeldSQL("[[kept]].[[data_source_id]]") + `
			AND ` + databaseSourceTrashedInPlaceSQL("[[kept]].[[data_source_id]]") + `
		UNION ALL
		SELECT [[membership]].[[data_source_id]], [[tombstone]].[[deleted_at]], (
			SELECT COUNT(*) FROM {{leafen_database_container_sources}} AS [[trash_sibling]]
			WHERE [[trash_sibling]].[[container_id]] = [[trash]].[[container_id]] AND [[trash_sibling]].[[source_container_id]] = ''
		), [[tombstone]].[[deleted_by]]
		FROM {{leafen_database_container_trash}} AS [[trash]]
		JOIN {{leafen_block_trash_tombstones}} AS [[tombstone]]
			ON [[tombstone]].[[root_block_id]] = [[trash]].[[root_block_id]]
		JOIN {{leafen_database_container_sources}} AS [[membership]]
			ON [[membership]].[[container_id]] = [[trash]].[[container_id]] AND [[membership]].[[source_container_id]] = ''
		WHERE [[trash]].[[kind]] = 'source' AND [[trash]].[[container_id]] = [[trash]].[[root_block_id]]
			AND [[tombstone]].[[workspace_id]] = {:workspaceId} AND [[tombstone]].[[expires_at]] > {:now}
			AND NOT ` + deletionHeldSQL("[[trash]].[[root_block_id]]") + `
		UNION ALL
		SELECT [[listed]].[[value]], [[deleted]].[[deleted_at]], json_array_length([[deleted]].[[data_source_ids]]),
			[[deleted]].[[deleted_by]]
		FROM {{leafen_deleted_databases}} AS [[deleted]], json_each([[deleted]].[[data_source_ids]]) AS [[listed]]
		WHERE [[deleted]].[[workspace_id]] = {:workspaceId} AND [[deleted]].[[expires_at]] > {:now}
			AND NOT ` + deletionHeldSQL("[[deleted]].[[block_id]]") + `
		UNION ALL
		SELECT [[tree_source]].[[id]], [[trashed_tree]].[[deleted_at]], COALESCE((
			SELECT COUNT(*) FROM {{leafen_database_container_sources}} AS [[tree_sibling]]
			WHERE [[tree_sibling]].[[source_container_id]] = '' AND [[tree_sibling]].[[container_id]] = (
				SELECT [[tree_own]].[[container_id]] FROM {{leafen_database_container_sources}} AS [[tree_own]]
				WHERE [[tree_own]].[[data_source_id]] = [[tree_source]].[[id]] AND [[tree_own]].[[source_container_id]] = ''
				LIMIT 1)
		), 0), [[trashed_tree]].[[deleted_by]]
		FROM [[trashed_tree]]
		JOIN {{leafen_data_sources}} AS [[tree_source]] ON [[tree_source]].[[page_id]] = [[trashed_tree]].[[id]]
		)`
}

// trashedSource is a data source in the trash, with where its rows are kept
// and who sent it there.
type trashedSource struct {
	DataSourceID string `db:"data_source_id"`
	DeletedAt    int64  `db:"deleted_at"`
	DeletedBy    string `db:"deleted_by"`
	SourceCount  int    `db:"source_count"`
	Owner        string `db:"owner"`
	PageID       string `db:"page_id"`
	Title        string `db:"title"`
}

// listTrashedSourceRows reads the pages of a workspace's data sources in the
// trash, newest source first from after on, up to limit, as the trash's row
// list reads its own: the sources in the trash first, then up to limit rows
// of each in its own order of the rows its database keeps, so a page reads
// as many rows as it lists, however many the workspace's databases hold.
func listTrashedSourceRows(app core.App, workspaceID string, after timeIDCursor, limit int, titled bool) ([]storedDatabaseRowTrash, error) {
	sources := []trashedSource{}
	if err := app.DB().NewQuery(`
		WITH ` + trashedDataSourcesCTE() + `
		SELECT [[source]].[[id]] AS [[data_source_id]], MAX([[trashed_source]].[[deleted_at]]) AS [[deleted_at]],
			MAX([[trashed_source]].[[source_count]]) AS [[source_count]], ` + trashedSourceLatestBySQL("[[source]].[[id]]") + ` AS [[deleted_by]],
			[[source]].[[owner]], [[source]].[[page_id]], [[source]].[[title]]
		FROM [[trashed_source]]
		JOIN {{leafen_data_sources}} AS [[source]] ON [[source]].[[id]] = [[trashed_source]].[[data_source_id]]
		GROUP BY [[source]].[[id]]
		ORDER BY [[deleted_at]] DESC, [[source]].[[id]]
	`).Bind(dbx.Params{"workspaceId": workspaceID, "now": time.Now().UTC().UnixMilli()}).All(&sources); err != nil {
		return nil, err
	}
	stored := []storedDatabaseRowTrash{}
	// Sources sent there at one moment list their rows in one order.
	for start := 0; start < len(sources) && len(stored) < limit; {
		end := start + 1
		for end < len(sources) && sources[end].DeletedAt == sources[start].DeletedAt {
			end++
		}
		at := sources[start].DeletedAt
		if after.ID != "" && at > after.At {
			start = end
			continue
		}
		afterID := ""
		if after.ID != "" && at == after.At {
			afterID = after.ID
		}
		moment := []storedDatabaseRowTrash{}
		for _, source := range sources[start:end] {
			rows, err := readTrashedSourceRows(app, workspaceID, source, afterID, limit-len(stored), titled)
			if err != nil {
				return nil, err
			}
			moment = append(moment, rows...)
		}
		slices.SortFunc(moment, func(a, b storedDatabaseRowTrash) int { return strings.Compare(a.RowID, b.RowID) })
		stored = append(stored, moment[:min(len(moment), limit-len(stored))]...)
		start = end
	}
	return stored, nil
}

// readTrashedSourceRows reads up to limit pages of a data source in the
// trash after the row afterID, in their IDs' order, where its database keeps
// them (idx_leafen_database_row_pages_container), each with its own last
// edit, where the trash places it, sent there by whoever sent its source
// (pageTrashedByOrSourceSQL), or by its last editor where the trash kept no
// name.
func readTrashedSourceRows(
	app core.App, workspaceID string, source trashedSource, afterID string, limit int, titled bool,
) ([]storedDatabaseRowTrash, error) {
	rows := []storedDatabaseRowTrash{}
	err := app.DB().NewQuery(`
		SELECT [[row_page]].[[row_id]], [[row_page]].[[container_page_id]] AS [[page_id]], [[row_page]].[[data_source_id]],
			{:deletedAt} AS [[trashed_at]], COALESCE(NULLIF({:deletedBy}, ''), [[row_record]].[[last_edited_by]]) AS [[trashed_by]],
			[[row_record]].[[icon]], [[row_record]].[[icon_type]], [[row_page]].[[authority_revision]],
			` + databaseRowTrashTitleSQL("[[row_page]].[[row_id]]", titled) + ` AS [[title]], FALSE AS [[template]], TRUE AS [[source_in_trash]],
			{:sourceTitle} AS [[source_title]], {:sourceCount} AS [[source_count]], [[row_page]].[[updated]] AS [[edited_at]]
		FROM {{leafen_database_row_pages}} AS [[row_page]] INDEXED BY [[idx_leafen_database_row_pages_container]]
		JOIN {{leafen_pages}} AS [[row_record]] ON [[row_record]].[[id]] = [[row_page]].[[row_id]]
		WHERE [[row_page]].[[owner]] = {:owner} AND [[row_page]].[[workspace_id]] = {:workspaceId}
			AND [[row_page]].[[container_page_id]] = {:pageId} AND [[row_page]].[[data_source_id]] = {:sourceId}
			AND [[row_page]].[[row_id]] > {:afterId} AND [[row_record]].[[deletion_job_id]] = ''
			-- One sent to the trash before its source lists with it
			-- ("H one row 2 · … / H one").
			AND NOT EXISTS (SELECT 1 FROM {{leafen_database_row_trash}} AS [[own]]
				WHERE [[own]].[[row_id]] = [[row_page]].[[row_id]] AND [[own]].[[deleting]] = 1)
			-- One being deleted for good is gone from the trash.
			AND NOT EXISTS (
				SELECT 1 FROM {{leafen_database_mutation_jobs}} AS [[deleting]]
				WHERE [[deleting]].[[owner_id]] = [[row_page]].[[owner]] AND [[deleting]].[[page_id]] = [[row_page]].[[container_page_id]]
					AND [[deleting]].[[target_kind]] = 'row' AND [[deleting]].[[target_id]] = [[row_page]].[[row_id]]
					AND [[deleting]].[[status]] = 'pending'
			)
		ORDER BY [[row_page]].[[row_id]]
		LIMIT {:limit}
	`).Bind(dbx.Params{
		"owner": source.Owner, "workspaceId": workspaceID, "pageId": source.PageID, "sourceId": source.DataSourceID,
		"afterId": afterID, "deletedAt": source.DeletedAt, "deletedBy": source.DeletedBy, "sourceTitle": source.Title,
		"sourceCount": source.SourceCount,
		"limit":       limit,
	}).All(&rows)
	return rows, err
}

// trashedSourceRowAuthority reads a row whose data source is in the trash and
// authorizes the person on it.
func trashedSourceRowAuthority(
	app core.App, principalID, rowID string, requirement permissionRequirement,
) (databaseRowPageAuthority, error) {
	authority, _, err := trashedSourceRowAuthorityAt(app, principalID, rowID, requirement)
	return authority, err
}

// trashedSourceRowAuthorityAt is trashedSourceRowAuthority with when its
// source went to the trash.
func trashedSourceRowAuthorityAt(
	app core.App, principalID, rowID string, requirement permissionRequirement,
) (databaseRowPageAuthority, int64, error) {
	authority, sent, err := trashedSourceRowAuthoritySent(app, principalID, rowID, requirement)
	return authority, sent.At, err
}

// trashedSourceRowAuthoritySent is trashedSourceRowAuthority with when its
// source went to the trash and who sent it.
func trashedSourceRowAuthoritySent(
	app core.App, principalID, rowID string, requirement permissionRequirement,
) (databaseRowPageAuthority, trashedSourceSent, error) {
	authority, _, sent, err := trashedSourceRowContainer(app, principalID, rowID, requirement)
	return authority, sent, err
}

// trashedSourceRowContainer is trashedSourceRowAuthoritySent with the page
// holding its database, which answers for it.
func trashedSourceRowContainer(
	app core.App, principalID, rowID string, requirement permissionRequirement,
) (databaseRowPageAuthority, pageAuthorization, trashedSourceSent, error) {
	authority, err := readDatabaseRowPageAuthorityWhere(app, rowID, "TRUE")
	if err != nil {
		return databaseRowPageAuthority{}, pageAuthorization{}, trashedSourceSent{}, err
	}
	container, sent, err := trashedSourceContainer(app, principalID, rowID, trashedSourcePlace{
		OwnerID: authority.OwnerID, WorkspaceID: authority.WorkspaceID,
		DataSourceID: authority.DataSourceID, ContainerPageID: authority.ContainerPageID,
	}, requirement)
	if err != nil {
		return databaseRowPageAuthority{}, pageAuthorization{}, trashedSourceSent{}, err
	}
	return authority, container, sent, nil
}

// trashedSourceLatestBySQL is who sent the data source the expression names
// to the trash the last time [[trashed_source]] lists, an empty string for no name.
func trashedSourceLatestBySQL(source string) string {
	return `COALESCE((SELECT [[latest_sent]].[[deleted_by]] FROM [[trashed_source]] AS [[latest_sent]]
		WHERE [[latest_sent]].[[data_source_id]] = ` + source + ` ORDER BY [[latest_sent]].[[deleted_at]] DESC LIMIT 1), '')`
}

// authorizeDatabaseRowPageRead authorizes reading a row's or a template's
// own page, the page of a data source in the trash among them: the one read
// for the page (loadDatabaseRowPageWindowInTransaction) and for what shows
// beside it — its comments, address and the reader's visit — so a page
// opened from the trash shows them as a page in the trash does. inTrash says
// it is such a page.
func authorizeDatabaseRowPageRead(app core.App, principalID, rowID string) (databaseRowPageAuthority, bool, error) {
	authority, err := authorizeDatabaseRowOrTemplatePage(app, principalID, rowID, permissionWorkspaceRead)
	return readTrashedSourceRowPage(app, principalID, rowID, authority, err)
}

// authorizeTrashedSourceRowPageRecord authorizes reading the page of a data
// source in the trash as a page, which a row's own page authority leaves out
// with its source (databaseRowPageContainer): through the page holding its
// database, as authorizeDatabaseRowPageRead does. It reads where the row
// sits from the row itself, not its authority, which leaves out a row in its
// 30 days after a deletion for good: every other road refuses such a row by
// its fence first, and the workspace owner's list of them judges it here as
// it judges a row of a source out of the trash (personReadsListedPage).
func authorizeTrashedSourceRowPageRecord(app core.App, principalID string, rowPage *core.Record) (pageAuthorization, error) {
	place, err := databaseRowPlace(app, rowPage.Id)
	if err != nil {
		return pageAuthorization{}, err
	}
	if place.OwnerID != rowPage.GetString("owner") || place.WorkspaceID != rowPage.GetString("workspace") ||
		place.DataSourceID != rowPage.GetString("data_source_id") {
		return pageAuthorization{}, permissionDenied()
	}
	life, withSource, err := itemTrashLifeWithSource(app, rowPage.Id, place)
	if err != nil {
		return pageAuthorization{}, err
	}
	if !withSource || life.TrashedAt == "" {
		return pageAuthorization{}, permissionDenied()
	}
	container, err := authorizeTrashedSourceContainer(app, principalID, place, permissionWorkspaceRead)
	if errors.Is(err, errDatabaseRowPageNotFound) {
		return pageAuthorization{}, permissionDenied()
	}
	if err != nil {
		return pageAuthorization{}, err
	}
	return pageAuthorization{Workspace: container.Workspace, Page: rowPage, AccessRole: container.AccessRole}, nil
}

type databaseRowPlaceMemoKey struct{ rowID string }

// databaseRowPlace is where a database item sits, read from the item itself:
// nothing for one that is not there. It is read once a read scope; many may be
// read ahead together (primeTrashedSourceRows).
func databaseRowPlace(app core.App, rowID string) (trashedSourcePlace, error) {
	return remembered(app, databaseRowPlaceMemoKey{rowID}, func() (trashedSourcePlace, error) {
		places, err := readDatabaseRowPlaces(app, []string{rowID})
		return places[rowID], err
	})
}

func readDatabaseRowPlaces(app core.App, rowIDs []string) (map[string]trashedSourcePlace, error) {
	encoded, err := json.Marshal(rowIDs)
	if err != nil {
		return nil, err
	}
	stored := []struct {
		RowID string `db:"id"`
		trashedSourcePlace
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[id]], [[owner]], [[workspace_id]], [[data_source_id]], [[page_id]] FROM {{leafen_database_rows}}
		WHERE [[id]] IN (SELECT [[value]] FROM json_each({:rows}))
	`).Bind(dbx.Params{"rows": string(encoded)}).All(&stored); err != nil {
		return nil, err
	}
	places := make(map[string]trashedSourcePlace, len(stored))
	for _, row := range stored {
		places[row.RowID] = row.trashedSourcePlace
	}
	return places, nil
}

// primeTrashedSourceRows reads into a read scope's memo, at once, what
// authorizing the pages of data sources in the trash asks of each: where it
// sits and its life with its trash. Asked one at a time, the trash's
// legal-hold list took 6.8 s for one data source of 10,000 pages there.
func primeTrashedSourceRows(app core.App, rowIDs []string) error {
	holder, ok := app.(accessMemoHolder)
	if !ok || len(rowIDs) == 0 {
		return nil
	}
	places, err := readDatabaseRowPlaces(app, rowIDs)
	if err != nil {
		return err
	}
	memo := holder.accessMemo()
	for _, rowID := range rowIDs {
		memo[databaseRowPlaceMemoKey{rowID}] = accessMemoEntry{value: places[rowID]}
	}
	return primePageLivesRemembered(app, rowIDs)
}

// restoreTrashedSourceRow takes the page of a data source in the trash out of
// its database to the person's private pages.
func (p *pocketBaseYgoPersistence) restoreTrashedSourceRow(
	event *core.RequestEvent, userID, rowID string, input databaseRowPageActionInput,
) (databaseRowPageActionResponse, error) {
	authority, err := trashedSourceRowAuthority(event.App, userID, rowID, permissionWorkspaceWrite)
	if err != nil {
		return databaseRowPageActionResponse{}, err
	}
	if authority.AuthorityRevision != input.ExpectedAuthorityRevision {
		return databaseRowPageActionResponse{}, errDatabaseRowPageConflict
	}
	receipt, err := p.convertDatabaseRowToPage(event.Request.Context(), databaseRowToPageRequest{
		PrincipalID: userID, RowID: rowID, ContainerPageID: authority.ContainerPageID, FromTrashedSource: true,
		MutationID:  databaseRowPageActionIdentity("restore-from-source", userID, rowID, input.RequestID),
		RequestHash: databaseRowPageActionRequestHash("restore-from-source", rowID, input),
	})
	if err != nil {
		return databaseRowPageActionResponse{}, err
	}
	return databaseRowPageActionResponse{RowID: rowID, Duplicate: receipt.Duplicate}, nil
}

// deleteTrashedSourceRowForever deletes the page of a data source in the
// trash for good as every deletion for good goes: out of everyone's sight at
// once, for 30 days in the workspace owner's list of deleted pages, where it
// can be brought back or deleted at once, and only then away, with the pages
// under it (page_deletion_hold.go). It went at once before, by a database
// deletion job, and never showed in that list (2026-11-30), where a row
// deleted for good from the trash, or a page, keeps its 30 days. A row whose
// own trash event holds it keeps that event's 30 days, as from the row trash;
// one in the trash only with its source becomes a trash event of its own,
// since its source went there, so its 30 days hold it alone and, brought
// back, it is in the trash on its own. Who may is as for a page in the trash
// (page_permanent_delete_access.go), and a legal hold refuses it.
func deleteTrashedSourceRowForever(
	app core.App, userID, rowID string, input databaseRowPageActionInput,
) (databaseRowPageActionResponse, error) {
	response := databaseRowPageActionResponse{RowID: rowID, Status: databaseRowPageDeletionCompleted}
	err := app.RunInTransaction(func(txApp core.App) error {
		authority, sent, err := authorizeTrashedSourceRowDeletionForGood(txApp, userID, rowID)
		if err != nil {
			return err
		}
		if authority.AuthorityRevision != input.ExpectedAuthorityRevision {
			return errDatabaseRowPageConflict
		}
		root := authority.TrashRootID
		if authority.TrashedAt == 0 || root == "" {
			root = rowID
			if _, err := txApp.DB().NewQuery(`
				INSERT INTO {{leafen_database_row_trash}}
					([[row_id]], [[owner]], [[workspace_id]], [[root_row_id]],
					 [[trashed_by]], [[trashed_at]], [[expires_at]], [[deleting]])
				SELECT [[id]], [[owner]], [[workspace_id]], [[id]], {:trashedBy}, {:trashedAt}, {:expiresAt}, 0
				FROM {{leafen_database_rows}} WHERE [[id]] = {:rowId}
			`).Bind(dbx.Params{
				"rowId": rowID, "trashedBy": cmp.Or(sent.By, authority.LastEditedBy), "trashedAt": sent.At,
				"expiresAt": sent.At + databaseRowTrashRetention.Milliseconds(),
			}).Execute(); err != nil {
				return err
			}
		}
		// Its 30 days are a row's, named as one's are (deleteDatabaseRowPageForever).
		response.ContainerPageID, response.AuthorityRevision = authority.ContainerPageID, authority.AuthorityRevision
		response.JobID = pageDeletionHoldFencePrefix + root
		return holdDatabaseRowTrashEvent(txApp, root, userID, authority.WorkspaceID, "trashed-source-row-delete:"+root)
	})
	return response, err
}

// trashedSourceRow reports whether the row is a page of a data source in the
// trash the person may read; its trash actions are its own, before a row's.
func trashedSourceRow(app core.App, principalID, rowID string) (bool, error) {
	_, err := trashedSourceRowAuthority(app, principalID, rowID, permissionWorkspaceRead)
	if errors.Is(err, errDatabaseRowPageNotFound) {
		return false, nil
	}
	return err == nil, err
}
