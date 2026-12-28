package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database deleted for good from the trash takes the 30 days a page does
// (page_deletion_hold_kinds.go), under the ID the trash lists it by: a
// database whose block left its page, or one in a page in the trash taken out
// of it so (deleted_databases.go), a source database whose block is in the
// trash of deleted blocks, or a source its database keeps in the trash where
// it stands (deleted_database_containers.go). From the press it is out of
// everyone's sight — its items, their pages and its templates behind the
// hold's fence, it out of the trash, and read as not found — for 30 days in
// the workspace owner's list, where it can be brought back to the trash or
// deleted at once, and only then away with its items and the pages under
// them. It went at once before, the pages under its items left at the top of
// the trash on their own, and never showed in that list. A database deleted
// from its page whose 30 days in the trash are up takes the same 30 days, as
// do a source kept in its database (database_source_trash_in_place_retention.go)
// and a source database whose block is in the trash, by its retention's
// first turn (database_container_trash_hold.go). One a legal hold keeps, by
// its page, stays in the trash in every form until the hold ends
// (trashedDatabaseLegalHoldSQL), as a page, a row and a template do.
//
// A source kept in its database leaves it to be held: its database lets it
// go at once, as a database of its own whose block is in the trash, or with
// its database's block, as when its days there end, and the hold then keeps
// that database (holdRetiredSourceDatabase). Until it has, a moment after
// the press, the hold keeps it by its own ID, its pages behind the fence.

// trashedDatabaseForm is how the trash keeps a database.
type trashedDatabaseForm string

const (
	heldDatabaseDeleted      trashedDatabaseForm = "deleted"
	heldDatabaseInBlockTrash trashedDatabaseForm = "container"
	heldDatabaseInPlace      trashedDatabaseForm = "in_place"
)

// heldDatabase is a database in the trash, or in its 30 days, by the ID the
// trash lists it by: its form, its workspace, the page holding it, and its
// own data sources as a JSON array.
type heldDatabase struct {
	ID          string              `db:"id"`
	Form        trashedDatabaseForm `db:"form"`
	WorkspaceID string              `db:"workspace_id"`
	PageID      string              `db:"page_id"`
	Sources     string              `db:"sources"`
}

// heldDatabaseSQL reads a database in the trash by its ID, {:id}: a deleted
// database first, as the trash lists one in both lists once
// (readDeletedDatabaseWindow).
const heldDatabaseSQL = `
	SELECT * FROM (
		SELECT [[block_id]] AS [[id]], 'deleted' AS [[form]], [[workspace_id]], [[page_id]], [[data_source_ids]] AS [[sources]]
		FROM {{leafen_deleted_databases}} WHERE [[block_id]] = {:id}
		UNION ALL
		SELECT [[trash]].[[root_block_id]], 'container', [[tombstone]].[[workspace_id]], [[tombstone]].[[page_id]],
			(SELECT json_group_array([[member]].[[data_source_id]]) FROM {{leafen_database_container_sources}} AS [[member]]
				WHERE [[member]].[[container_id]] = [[trash]].[[container_id]] AND [[member]].[[source_container_id]] = '')
		FROM {{leafen_database_container_trash}} AS [[trash]]
		JOIN {{leafen_block_trash_tombstones}} AS [[tombstone]] ON [[tombstone]].[[root_block_id]] = [[trash]].[[root_block_id]]
		WHERE [[trash]].[[root_block_id]] = {:id} AND [[trash]].[[container_id]] = [[trash]].[[root_block_id]]
			AND [[trash]].[[kind]] = 'source'
		UNION ALL
		SELECT [[kept]].[[data_source_id]], 'in_place', [[container]].[[workspace_id]], [[kept]].[[page_id]],
			json_array([[kept]].[[data_source_id]])
		FROM {{leafen_data_source_trash_in_place}} AS [[kept]]
		JOIN {{leafen_database_containers}} AS [[container]] ON [[container]].[[id]] = [[kept]].[[container_id]]
		WHERE [[kept]].[[data_source_id]] = {:id}
	) LIMIT 1`

// loadHeldDatabase reads a database in the trash, or in its 30 days, by
// its ID; sql.ErrNoRows for none.
func loadHeldDatabase(app core.App, id string) (heldDatabase, error) {
	database := heldDatabase{}
	err := app.DB().NewQuery(heldDatabaseSQL).Bind(dbx.Params{"id": id}).One(&database)
	return database, err
}

// heldDatabaseTitleSQL is the name of a database the ID the expression names
// keeps: its own, or its first source's.
func heldDatabaseTitleSQL(id string) string {
	return `COALESCE(
		(SELECT NULLIF([[titled]].[[title]], '') FROM {{leafen_deleted_databases}} AS [[titled]] WHERE [[titled]].[[block_id]] = ` + id + `),
		(SELECT [[titled_source]].[[title]] FROM {{leafen_data_sources}} AS [[titled_source]] WHERE [[titled_source]].[[id]] = ` + id + `),
		(SELECT [[member_source]].[[title]] FROM {{leafen_database_container_sources}} AS [[titled_member]]
			JOIN {{leafen_data_sources}} AS [[member_source]] ON [[member_source]].[[id]] = [[titled_member]].[[data_source_id]]
			WHERE [[titled_member]].[[container_id]] = ` + id + ` AND [[titled_member]].[[source_container_id]] = ''
			ORDER BY [[titled_member]].[[position]], [[titled_member]].[[data_source_id]] LIMIT 1),
		(SELECT [[first_source]].[[title]] FROM {{leafen_deleted_databases}} AS [[titled_first]]
			JOIN {{leafen_data_sources}} AS [[first_source]]
				ON [[first_source]].[[id]] = json_extract([[titled_first]].[[data_source_ids]], '$[0]')
			WHERE [[titled_first]].[[block_id]] = ` + id + `),
		'')`
}

// dataSourceHeldSQL says the data source the expression names is one of a
// database in its 30 days, by any form the trash kept it in.
func dataSourceHeldSQL(source string) string {
	return `(` + deletionHeldSQL(source) + ` OR ` + deletedDatabaseHoldingSQL(source, `
			AND `+deletionHeldSQL("[[deleted_source_holder]].[[block_id]]")) + ` OR EXISTS (
		SELECT 1 FROM {{leafen_database_containers}} AS [[held_container]]
		JOIN {{leafen_database_container_sources}} AS [[held_own]] ON [[held_own]].[[container_id]] = [[held_container]].[[id]]
		JOIN {{leafen_database_container_trash}} AS [[held_trash]] ON [[held_trash]].[[container_id]] = [[held_container]].[[id]]
			AND [[held_trash]].[[kind]] = 'source'
		WHERE [[held_container]].[[kind]] = 'source' AND [[held_own]].[[source_container_id]] = ''
			AND [[held_own]].[[data_source_id]] = ` + source + `
			AND ` + deletionHeldSQL("[[held_trash]].[[root_block_id]]") + `
	))`
}

// withoutHeldDatabaseItems takes out of a window of a page's graph the
// sources of a database in its 30 days, with their properties and rows: the
// page that held it, and the databases linking it, read it as gone, as one
// deleted for good is (database_gone_links_read.go), where they read it as in
// the trash, its rows with it.
func withoutHeldDatabaseItems(app core.App, items []graphReadItem) ([]graphReadItem, error) {
	ids := []string{}
	for _, item := range items {
		key := "dataSourceId"
		if item.Kind == graphReadKindDataSource {
			key = "id"
		} else if item.Kind != graphReadKindProperty && item.Kind != graphReadKindRow {
			continue
		}
		if id, _ := item.Value[key].(string); id != "" {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return items, nil
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	heldIDs := []string{}
	if err := app.DB().NewQuery(`
		SELECT DISTINCT [[named]].[[value]] FROM json_each({:ids}) AS [[named]]
		WHERE ` + dataSourceHeldSQL("[[named]].[[value]]") + `
	`).Bind(dbx.Params{"ids": string(encoded)}).Column(&heldIDs); err != nil || len(heldIDs) == 0 {
		return items, err
	}
	kept := items[:0]
	for _, item := range items {
		key := "dataSourceId"
		if item.Kind == graphReadKindDataSource {
			key = "id"
		}
		id, _ := item.Value[key].(string)
		if (item.Kind == graphReadKindDataSource || item.Kind == graphReadKindProperty || item.Kind == graphReadKindRow) &&
			slices.Contains(heldIDs, id) {
			continue
		}
		kept = append(kept, item)
	}
	return kept, nil
}

// heldDatabasePagesSQL selects the pages of a held database's sources, {:sources}.
var heldDatabasePagesSQL = databasePagesOfSQL("{:sources}")

// databasePagesOfSQL selects the pages of data sources, a JSON array the
// expression names: their items', read by each source's owner and page as the
// row indexes begin (database_source_rows.go), and their templates'.
func databasePagesOfSQL(sources string) string {
	return `
	SELECT [[held_row]].[[id]] FROM json_each(` + sources + `) AS [[held]]
	JOIN {{leafen_data_sources}} AS [[held_source]] ON [[held_source]].[[id]] = [[held]].[[value]]
	CROSS JOIN {{leafen_database_rows}} AS [[held_row]] ON [[held_row]].[[owner]] = [[held_source]].[[owner]]
		AND [[held_row]].[[page_id]] = [[held_source]].[[page_id]] AND [[held_row]].[[data_source_id]] = [[held_source]].[[id]]
	UNION ALL
	SELECT [[id]] FROM {{leafen_database_templates}} WHERE [[data_source_id]] IN (SELECT [[value]] FROM json_each(` + sources + `))`
}

// holdTrashedDatabase takes a database in the trash out of everyone's sight
// for its 30 days, as the actor asked or the trash's own 30 days. A deleted
// database that stays in the trash (deletedDatabaseStaysSQL) is refused.
func holdTrashedDatabase(app core.App, id, actorID, requestID string) error {
	database, err := loadHeldDatabase(app, id)
	if errors.Is(err, sql.ErrNoRows) {
		return errDatabaseRowPageNotFound
	}
	if err != nil {
		return err
	}
	if database.Form == heldDatabaseDeleted {
		if there, err := database.settleInTrash(app); err != nil || !there {
			return err
		}
		if err := refuseStayingDeletedDatabase(app, database); err != nil {
			return err
		}
	}
	now := time.Now().UTC()
	purgeAt := now.Add(pageDeletionHoldPeriod).UnixMilli()
	if _, err := app.DB().Insert("leafen_page_deletion_holds", dbx.Params{
		"page_id": id, "workspace_id": database.WorkspaceID, "actor_id": actorID, "request_id": requestID,
		"held_at": now.UnixMilli(), "purge_at": purgeAt, "retry_at": 0,
	}).Execute(); err != nil {
		return err
	}
	if err := fenceHeldDatabasePages(app, database, pageDeletionFence(id)); err != nil {
		return err
	}
	if database.Form == heldDatabaseInPlace {
		// Its database lets it go at once, to be held so.
		err = deleteDatabaseSourceTrashedInPlaceForever(app, id)
	} else {
		// Its time in the trash runs to the end of its 30 days, so the
		// trash's own retention leaves it to them.
		err = setTrashedDatabaseExpiry(app, database, purgeAt)
	}
	if err != nil {
		return err
	}
	return auditPageDeletionHold(app, database.WorkspaceID, actorID, pageDeletionAuditHeld, id)
}

// holdRetiredSourceDatabase holds the database a source kept in its
// database in the trash became as its database let it go, rootID: the hold
// a person's deletion for good took of the source goes on as that database's,
// with its days, else its own 30 days in the trash are up and it takes them
// now.
func holdRetiredSourceDatabase(app core.App, rootID, sourceID, actorID string) error {
	hold, err := loadPageDeletionHold(app, sourceID)
	if errors.Is(err, sql.ErrNoRows) {
		return holdTrashedDatabase(app, rootID, actorID, pageTrashRetentionRequestPrefix+rootID)
	}
	if err != nil {
		return err
	}
	if _, err := app.DB().NewQuery(`
		UPDATE {{leafen_page_deletion_holds}} SET [[page_id]] = {:rootId} WHERE [[page_id]] = {:sourceId}
	`).Bind(dbx.Params{"rootId": rootID, "sourceId": sourceID}).Execute(); err != nil {
		return err
	}
	if _, err := app.DB().NewQuery(`
		UPDATE {{leafen_pages}} SET [[deletion_job_id]] = {:fence}
		WHERE [[workspace]] = {:workspaceId} AND ` + partialIndexKey(`[[deletion_job_id]]`, `={:sourceFence}`) + `
	`).Bind(dbx.Params{
		"fence": pageDeletionFence(rootID), "workspaceId": hold.WorkspaceID, "sourceFence": pageDeletionFence(sourceID),
	}).Execute(); err != nil {
		return err
	}
	database, err := loadHeldDatabase(app, rootID)
	if err != nil {
		return err
	}
	return setTrashedDatabaseExpiry(app, database, hold.PurgeAt)
}

// fenceHeldDatabasePages puts the fence on its items' and templates' pages
// that have none of their own: one in its own 30 days keeps those.
func fenceHeldDatabasePages(app core.App, database heldDatabase, fence string) error {
	_, err := app.DB().NewQuery(`
		UPDATE {{leafen_pages}} SET [[deletion_job_id]] = {:fence}
		WHERE [[id]] IN (` + heldDatabasePagesSQL + `) AND [[workspace]] = {:workspaceId} AND [[deletion_job_id]] = ''
	`).Bind(dbx.Params{"fence": fence, "sources": database.Sources, "workspaceId": database.WorkspaceID}).Execute()
	return err
}

// setTrashedDatabaseExpiry sets when a database's time in the trash ends,
// in milliseconds, in each place its form keeps it.
func setTrashedDatabaseExpiry(app core.App, database heldDatabase, expiresAt int64) error {
	statements := map[trashedDatabaseForm][]string{
		heldDatabaseDeleted: {`UPDATE {{leafen_deleted_databases}} SET [[expires_at]] = {:expires} WHERE [[block_id]] = {:id}`},
		heldDatabaseInBlockTrash: {
			`UPDATE {{leafen_block_trash_tombstones}} SET [[expires_at]] = MAX({:expires}, [[deleted_at]] + 1) WHERE [[root_block_id]] = {:id}`,
			`UPDATE {{leafen_database_container_trash}} SET [[expires_at]] = MAX({:expires}, [[deleted_at]] + 1) WHERE [[root_block_id]] = {:id}`,
			`UPDATE {{leafen_database_mutation_jobs}} SET [[not_before]] = {:expires}, [[updated_at]] = {:now}
				WHERE ` + blockTrashRetentionJobsSQL("{:id}"),
		},
		heldDatabaseInPlace: {
			`UPDATE {{leafen_data_source_trash_in_place}} SET [[expires_at]] = MAX({:expires}, [[deleted_at]] + 1)
				WHERE [[data_source_id]] = {:id}`,
		},
	}
	for _, statement := range statements[database.Form] {
		if _, err := app.DB().NewQuery(statement).Bind(dbx.Params{
			"expires": expiresAt, "id": database.ID, "now": time.Now().UTC().UnixMilli(),
		}).Execute(); err != nil {
			return err
		}
	}
	return nil
}

// deletedDatabaseRelatedSQL says another database still relates to the
// deleted database whose sources, a JSON array, the expression names: one
// whose relation property points at one of them from a source not among
// them. Such a database waits, in the trash, for those relations to go.
func deletedDatabaseRelatedSQL(sources string) string {
	return `EXISTS (
		SELECT 1 FROM {{leafen_database_relation_property_targets}} AS [[relating]]
		WHERE [[relating]].[[target_source_id]] IN (SELECT [[value]] FROM json_each(` + sources + `))
			AND [[relating]].[[source_id]] NOT IN (SELECT [[value]] FROM json_each(` + sources + `))
	)`
}

// deletedDatabaseStaysSQL is, in SQL, why a deleted database stays in the
// trash rather than taking its 30 days, when its days there end or a person
// deletes it for good: an active legal hold keeps it, by its page or
// something in it (trashedDatabaseLegalHoldSQL), or another database relates to it. The
// expressions name its page, its workspace and its sources; each reason is
// true of one that stays.
func deletedDatabaseStaysSQL(app core.App, page, workspace, sources string) (legal, related string, err error) {
	legal, err = trashedDatabaseLegalHoldSQL(app, page, workspace, sources)
	return legal, deletedDatabaseRelatedSQL(sources), err
}

// refuseStayingDeletedDatabase refuses a deleted database that stays in the
// trash: a legal hold's refusal first, as its deletion for good asks.
func refuseStayingDeletedDatabase(app core.App, database heldDatabase) error {
	legal, related, err := deletedDatabaseStaysSQL(app, "{:pageId}", "{:workspaceId}", "{:members}")
	if err != nil {
		return err
	}
	stays := struct {
		Legal   bool `db:"legal"`
		Related bool `db:"related"`
	}{}
	if err := app.DB().NewQuery(`SELECT ` + legal + ` AS [[legal]], ` + related + ` AS [[related]]`).Bind(dbx.Params{
		"pageId": database.PageID, "workspaceId": database.WorkspaceID, "members": database.Sources,
	}).One(&stays); err != nil {
		return err
	}
	switch {
	case stays.Legal:
		return errLegalHoldPreventsPermanentDelete
	case stays.Related:
		return errDeletedDatabaseRelated
	}
	return nil
}

// refuseRelatedDeletedDatabase refuses a deleted database another database
// still relates to, as its deletion for good does (purgeDeletedDatabase).
func refuseRelatedDeletedDatabase(app core.App, sources string) error {
	var related bool
	if err := app.DB().NewQuery(`SELECT ` + deletedDatabaseRelatedSQL("{:members}")).
		Bind(dbx.Params{"members": sources}).Row(&related); err != nil {
		return err
	}
	if related {
		return errDeletedDatabaseRelated
	}
	return nil
}

// recoverHeldTrashedDatabase puts a held database back in the trash for its
// own 30 days there, from now; its restore takes it from there.
func recoverHeldTrashedDatabase(app core.App, workspaceID, id string) error {
	database, err := loadHeldDatabase(app, id)
	if err != nil {
		return err
	}
	if err := endPageDeletionHold(app, workspaceID, id); err != nil {
		return err
	}
	return setTrashedDatabaseExpiry(app, database, time.Now().UTC().Add(deletedDatabaseRetention).UnixMilli())
}

// deleteHeldTrashedDatabase ends a held database's 30 days and deletes it,
// in one step with no moment between. The pages under its items and
// templates each take their own deletion job, behind its fence from this
// step on, as those under a row deleted for good do
// (admitDatabaseRowSubPagesDeletion), where they went to the top of the
// trash on their own; an item in its own 30 days ends them here and goes with
// it. A deleted database goes at once with its items; one whose block is in
// the trash keeps the fence on its items until its retention, due now, takes
// them away (deleteTrashedDatabaseContainerForever).
func deleteHeldTrashedDatabase(app core.App, workspaceID, id string, subject pageAccessSubject) error {
	database, err := loadHeldDatabase(app, id)
	if err != nil {
		return err
	}
	if database.Form == heldDatabaseInPlace {
		// Its database hasn't let it go yet (its page in the trash, or a
		// legal hold): it goes once it has, held then as that database.
		return errPagePermanentDeleteConflict
	}
	// A hold placed since it left the trash keeps it, as its line says.
	if held, err := legalHoldKeepsTrashedDatabase(app, workspaceID, database.PageID, database.Sources); err != nil {
		return err
	} else if held {
		return errLegalHoldPreventsPermanentDelete
	}
	// The end of its days alone takes no rows whose database's block stands on
	// its page: they wait for the block to go, or for who deletes them there.
	if _, itself := subject.(systemJobSubject); itself && database.Form == heldDatabaseDeleted {
		if stands, err := database.standsOnItsPage(app); err != nil {
			return err
		} else if stands {
			return errPagePermanentDeleteConflict
		}
	}
	if err := endPageDeletionHold(app, workspaceID, id); err != nil {
		return err
	}
	owned := []string{}
	if err := app.DB().NewQuery(`
		SELECT DISTINCT [[kept]].[[page_id]] FROM {{leafen_page_deletion_holds}} AS [[kept]]
		JOIN {{leafen_database_row_trash}} AS [[trash]] ON [[trash]].[[root_row_id]] = [[kept]].[[page_id]]
		WHERE [[trash]].[[row_id]] IN (` + heldDatabasePagesSQL + `) ORDER BY [[kept]].[[page_id]]
	`).Bind(dbx.Params{"sources": database.Sources}).Column(&owned); err != nil {
		return err
	}
	for _, root := range owned {
		if err := endPageDeletionHold(app, workspaceID, root); err != nil {
			return err
		}
	}
	holders := []string{}
	if err := app.DB().NewQuery(`
		SELECT DISTINCT [[sub]].[[parent_id]] FROM {{leafen_pages}} AS [[sub]]
		WHERE [[sub]].[[parent_id]] IN (` + heldDatabasePagesSQL + `) AND [[sub]].[[data_source_id]] = ''
		ORDER BY [[sub]].[[parent_id]]
	`).Bind(dbx.Params{"sources": database.Sources}).Column(&holders); err != nil {
		return err
	}
	if err := admitDatabaseRowSubPagesDeletion(app, subject, workspaceID, holders); err != nil {
		return err
	}
	switch database.Form {
	case heldDatabaseDeleted:
		stored := storedDeletedDatabase{}
		if err := app.DB().NewQuery(`
			SELECT [[block_id]],[[owner]],[[workspace_id]],[[page_id]],[[data_source_ids]],[[block_content]],[[title]],
				[[deleted_at]],[[expires_at]]
			FROM {{leafen_deleted_databases}} WHERE [[block_id]]={:id}
		`).Bind(dbx.Params{"id": id}).One(&stored); err != nil {
			return err
		}
		return purgeDeletedDatabase(app, stored)
	}
	if err := fenceHeldDatabasePages(app, database, pageDeletionFence(id)); err != nil {
		return err
	}
	return deleteTrashedDatabaseContainerForever(app, trashedDatabaseContainer{RootBlockID: id})
}

// holdExpiredDeletedDatabases takes a few deleted databases whose time in
// the trash is over into their 30 days, oldest first, as the workspace's
// permission owner. One that stays in the trash (deletedDatabaseStaysSQL) —
// kept by a legal hold, or another database relating to it — and one whose
// block stands on its page (database_half_back.go) is passed over
// before the few are taken, so however many stay, the next in line still
// go, call by call; it goes at the first call after it no longer stays.
func holdExpiredDeletedDatabases(app core.App, now int64) error {
	legal, related, err := deletedDatabaseStaysSQL(app,
		"[[deleted]].[[page_id]]", "[[deleted]].[[workspace_id]]", "[[deleted]].[[data_source_ids]]")
	if err != nil {
		return err
	}
	expired := []struct {
		BlockID     string `db:"block_id"`
		WorkspaceID string `db:"workspace_id"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[deleted]].[[block_id]], [[deleted]].[[workspace_id]]
		FROM {{leafen_deleted_databases}} AS [[deleted]] INDEXED BY [[idx_leafen_deleted_databases_expiry]]
		WHERE [[deleted]].[[expires_at]] > 0 AND [[deleted]].[[expires_at]] <= {:now}
			AND NOT ` + deletionHeldSQL("[[deleted]].[[block_id]]") + `
			AND NOT ` + legal + ` AND NOT ` + related + `
			AND NOT ` + deletedDatabaseStandsSQL("[[deleted]].[[block_id]]", "[[deleted]].[[page_id]]") + `
		ORDER BY [[deleted]].[[expires_at]], [[deleted]].[[block_id]] LIMIT {:limit}
	`).Bind(dbx.Params{"now": now, "limit": deletedDatabasesPurgedPerCall}).All(&expired); err != nil {
		return err
	}
	for _, database := range expired {
		err := app.RunInTransaction(func(txApp core.App) error {
			workspace, err := txApp.FindRecordById(workspacesCollection, database.WorkspaceID)
			if err != nil {
				return err
			}
			return holdTrashedDatabase(txApp, database.BlockID, workspacePermissionOwnerID(workspace),
				pageTrashRetentionRequestPrefix+database.BlockID)
		})
		// One that came to stay since the read waits for a later call.
		if err != nil && !errors.Is(err, errDeletedDatabaseRelated) && !errors.Is(err, errLegalHoldPreventsPermanentDelete) {
			return err
		}
	}
	return nil
}
