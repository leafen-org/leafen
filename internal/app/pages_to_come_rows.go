package app

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database's item cut and pasted on a page leaves its database as it comes
// (page_row_conversion_out_of_trash.go), and takes the place its paste put
// for it. Taken back, it goes into its database again where it stood, which
// the job says once it has brought it (cutRowsOf).

// bringRow takes a database's item cut out of the trash and its database, as
// a page in its place (convertDatabaseRowToPage); one not in the trash any
// more is linked to there.
func (turn *pagesToComeTurnOf) bringRow(index int, place pageToComePlace, rowID string) (pageToComeOutcome, error) {
	authority, err := authorizeDatabaseRowPageInTrash(turn.app, turn.job.Owner, rowID, permissionWorkspaceWrite)
	if errors.Is(err, errDatabaseRowPageNotFound) || err == nil && authority.TrashedAt == 0 {
		return turn.leave(index)
	}
	if err == nil {
		mutationID := pageToComeRequestID(turn.job.ID, index)
		_, err = turn.ygo.convertDatabaseRowToPage(context.Background(), databaseRowToPageRequest{
			PrincipalID: turn.job.Owner, RowID: rowID, ContainerPageID: authority.ContainerPageID, ParentID: place.PageID,
			PlaceID: turn.items[index].BlockID, OutOfTrash: true, Lock: pageLockEnforced,
			MutationID: mutationID, RequestHash: automationDigest(mutationID),
		})
	}
	if err == nil {
		return pageToComeDone, nil
	}
	if sqliteOperationalErrorClass(err) != sqliteOperationalNone {
		return pageToComeWaits, err
	}
	turn.app.Logger().Info("database page to come not moved", "page", place.PageID, "source", rowID, "error", err)
	return turn.leaveUnlessHeld(index, place)
}

// putCutRowBack takes a database's item out of the trash where it was, for
// one who may: whoever restores it there themself (changeDatabaseRowTrash).
func putCutRowBack(app core.App, actorID, rowID string) error {
	authority, err := authorizeDatabaseRowPageInTrash(app, actorID, rowID, permissionWorkspaceWrite)
	if err != nil {
		return err
	}
	_, byOwnShare, err := authorizeRowChange(app, actorID, authority, permissionWorkspaceWrite)
	if err != nil {
		return err
	}
	if byOwnShare {
		if err := databaseRowTrashEventChangedByShare(app, actorID, rowID); err != nil {
			return err
		}
	}
	_, err = restoreDatabaseRowEvent(app, rowID, actorID, time.Now().UTC())
	return err
}

// databaseRowTrashedAlone is whether a database's item is in the trash, sent
// there itself.
func databaseRowTrashedAlone(app core.App, rowID string) (bool, error) {
	trashed := 0
	err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_database_row_trash}} WHERE [[row_id]]={:id} AND [[root_row_id]]={:id}`).
		Bind(dbx.Params{"id": rowID}).Row(&trashed)
	return trashed > 0, err
}

// placeConvertedPage puts the block of a page that left its database in the
// body of the page it went under: in its place where a block holds that
// (placeID), at the body's end otherwise.
func placeConvertedPage(app core.App, ownerID, workspaceID, parentPageID, pageID, actorID, placeID string) error {
	stands := 0
	if placeID != "" {
		if err := app.DB().NewQuery(`
			SELECT COUNT(*) FROM {{leafen_blocks}} WHERE [[id]]={:id} AND [[page_id]]={:pageId} AND [[type]]={:type}
		`).Bind(dbx.Params{"id": placeID, "pageId": parentPageID, "type": graphBlockTypeLinkToPage}).Row(&stands); err != nil {
			return err
		}
	}
	if stands == 0 {
		return placeChildPageBlock(app, ownerID, workspaceID, parentPageID, pageID, actorID, pageBodyPlacement{Type: "end"})
	}
	if err := putPageInItsPlace(app, ownerID, workspaceID, parentPageID, placeID, pageID, actorID); err != nil {
		return err
	}
	return alignPageCome(app, ownerID, workspaceID, parentPageID, pageID)
}

// noteCutRows has the items that are a database's, cut, say where they were.
func noteCutRows(app core.App, items []pageToComeItem) error {
	cut := map[string]int{}
	for index, item := range items {
		if item.Asked.Moves {
			cut[item.SourcePageID] = index
		}
	}
	if len(cut) == 0 {
		return nil
	}
	ids, err := json.Marshal(slices.Collect(maps.Keys(cut)))
	if err != nil {
		return err
	}
	rows := []struct {
		ID           string `db:"id"`
		DataSourceID string `db:"data_source_id"`
		Position     string `db:"position"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[id]], [[data_source_id]], [[position]] FROM {{leafen_database_rows}}
		WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids}))
	`).Bind(dbx.Params{"ids": string(ids)}).All(&rows); err != nil {
		return err
	}
	for _, row := range rows {
		items[cut[row.ID]].Row = &jobCutRow{RowID: row.ID, DataSourceID: row.DataSourceID, Position: row.Position}
	}
	return nil
}

// cutRowsOf are the databases' items cut a job brought, once it is done, in
// the paste's order: those standing on the page they were pasted in as its
// sub-pages, or as a wiki's page there. A wiki's page stands there as a link,
// which anyone may write to any page: one its person can't read isn't told of.
func cutRowsOf(app core.App, job storedJob) ([]jobCutRow, error) {
	if job.Status == durableJobStatusQueued {
		return nil, nil
	}
	payload, _, err := decodePagesToCome(job.PayloadJSON, job.Cursor)
	if err != nil || !slices.ContainsFunc(payload.Items, func(item pageToComeItem) bool { return item.Row != nil }) {
		return nil, err
	}
	standing := []struct {
		PageID string `db:"standing_id"`
		Linked bool   `db:"linked"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT CASE [[type]] WHEN {:page} THEN [[id]] ELSE json_extract([[content]], '$.childPageId') END AS [[standing_id]], [[type]]={:link} AS [[linked]]
		FROM {{leafen_blocks}}
		WHERE [[page_id]]={:pageId} AND ([[type]]={:page} OR [[type]]={:link} AND json_extract([[content]], '$.wikiPage')=1)
	`).Bind(dbx.Params{"pageId": job.PageID, "page": graphBlockTypeChildPage, "link": graphBlockTypeLinkToPage}).All(&standing); err != nil {
		return nil, err
	}
	linked := map[string]bool{}
	for _, one := range standing {
		linked[one.PageID] = one.Linked
	}
	rows := []jobCutRow{}
	for _, item := range payload.Items {
		if item.Row == nil {
			continue
		}
		link, stands := linked[item.Row.RowID]
		if stands && link {
			if _, err := authorizePage(app, job.Owner, item.Row.RowID, permissionWorkspaceRead); isPermissionDenied(err) {
				continue
			} else if err != nil {
				return nil, err
			}
		}
		if stands {
			rows = append(rows, *item.Row)
		}
	}
	return rows, nil
}
