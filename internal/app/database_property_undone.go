package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Undoing the making of a property, or of a copy of one, takes it away as
// deleting it does, and making it again brings it back as it was, with all
// that names it. But no one deleted it, so Deleted properties doesn't list
// it: undone one after another, names no one had deleted filled that list
// and went with "Permanently delete all". It is kept in the same place,
// deleted by no one.
//
// Only one that holds nothing and is its maker's alone goes so. Where someone
// wrote a value in it meanwhile, commented on one or changed its settings (a
// formula, its options), it goes as deleted by whoever undid its making,
// listed for anyone to restore: what others wrote is never out of reach. A
// key, an app or an agent has no undo of its own, and what it deletes its
// person isn't asked about, so it is always listed.

// databasePropertyDeletedByNoOne is who deleted a property whose making was
// undone.
const databasePropertyDeletedByNoOne = ""

// databasePropertyUndoneSQL holds for a property whose making was undone.
func databasePropertyUndoneSQL(propertyExpression string) string {
	return `EXISTS (SELECT 1 FROM {{leafen_database_property_trash}} AS [[undone_marker]]
		WHERE [[undone_marker]].[[property_id]] = ` + propertyExpression + ` AND [[undone_marker]].[[deleted_by]] = '` + databasePropertyDeletedByNoOne + `' AND [[undone_marker]].[[deleting]] = 0)`
}

// databasePropertyMakingUndone reports whether undoing the making of a
// property leaves it out of Deleted properties: it holds nothing, nor does
// what goes with it — the other side of its two-way relation, in its own
// database or another, or the other of a Verification and its Owner — all
// made with it, and whoever undoes it made it. An ID's numbers are the
// server's own and count for nothing.
func databasePropertyMakingUndone(app core.App, target databasePropertyTrashTarget, actorID string) (bool, error) {
	along, err := loadDatabasePropertyAlong(app, target, actorID)
	if err != nil {
		return false, err
	}
	going := append([]string{target.ID}, along.ids()...)
	other, _, _, paired, err := loadDatabaseRelationPartner(app, target)
	if err != nil {
		return false, err
	}
	if paired {
		// One kept from this person, or under a hold, stays, and this one goes as deleted.
		for _, refused := range []error{refuseUnderHold(app, other.PageID), refuseRestrictedPropertyEdit(app, actorID, other.ID)} {
			if storageFailure(refused) {
				return false, refused
			}
			if refused != nil {
				return false, nil
			}
		}
		going = append(going, other.ID)
	}
	ids, err := json.Marshal(going)
	if err != nil {
		return false, err
	}
	if own, err := databasePropertiesOnlyMadeBy(app, target, string(ids), actorID); err != nil || !own {
		return false, err
	}
	var held bool
	err = app.DB().NewQuery(`
		SELECT EXISTS (
			SELECT 1 FROM json_each({:ids}) AS [[going]]
			CROSS JOIN {{leafen_database_properties}} AS [[property]] ON [[property]].[[id]] = [[going]].[[value]]
			WHERE [[property]].[[created]] < (SELECT [[made]].[[created]] FROM {{leafen_database_properties}} AS [[made]] WHERE [[made]].[[id]] = {:id})
				OR [[property]].[[type]] != {:uniqueId} AND EXISTS (
					SELECT 1 FROM {{leafen_database_row_values}} AS [[cell]]
					WHERE [[cell]].[[owner]] = [[property]].[[owner]] AND [[cell]].[[page_id]] = [[property]].[[page_id]]
						AND [[cell]].[[property_id]] = [[property]].[[id]] AND [[cell]].[[value]] NOT IN ` + databaseEmptyCellValuesSQL + `)
				OR EXISTS (
					SELECT 1 FROM {{leafen_database_row_kept_values}} AS [[kept]]
					WHERE [[kept]].[[property_id]] = [[property]].[[id]] AND [[kept]].[[value]] NOT IN ` + databaseEmptyCellValuesSQL + `)
				OR EXISTS (
					SELECT 1 FROM {{leafen_comments}} AS [[comment]] INDEXED BY [[idx_leafen_comments_page_thread]]
					WHERE [[comment]].[[workspace_id]] = [[property]].[[workspace_id]] AND [[comment]].[[page_id]] = [[property]].[[page_id]]
						AND [[comment]].[[parent_id]] = '' AND [[comment]].[[target_kind]] = {:row} AND json_extract([[comment]].[[body_json]], '$.propertyId') = [[property]].[[id]])
		)
	`).Bind(dbx.Params{
		"ids": string(ids), "id": target.ID, "uniqueId": graphValueTypeUniqueID, "row": commentTargetDatabaseRow,
	}).Row(&held)
	return err == nil && !held, err
}

// databasePropertiesOnlyMadeBy reports whether a person made a property by
// hand and no one else changed it or those going with it since, by the
// workspace's activity (workspace_activity_database.go). One whose making is
// no longer kept there is no making just undone.
func databasePropertiesOnlyMadeBy(app core.App, target databasePropertyTrashTarget, goingIDs, actorID string) (bool, error) {
	var own bool
	err := app.DB().NewQuery(`
		SELECT EXISTS (
			SELECT 1 FROM {{leafen_workspace_activity}} AS [[making]]
			WHERE [[making]].[[workspace_id]] = {:workspace} AND [[making]].[[subject_id]] = {:id}
				AND [[making]].[[subject_type]] = 'property' AND [[making]].[[action]] = 'create'
				AND [[making]].[[actor_id]] = {:actor} AND json_extract([[making]].[[metadata_json]], '$.through') IS NULL
		) AND NOT EXISTS (
			SELECT 1 FROM json_each({:ids}) AS [[going]]
			CROSS JOIN {{leafen_workspace_activity}} AS [[change]]
				ON [[change]].[[workspace_id]] = {:workspace} AND [[change]].[[subject_id]] = [[going]].[[value]]
			WHERE [[change]].[[subject_type]] = 'property'
				AND ([[change]].[[actor_id]] != {:actor} OR json_extract([[change]].[[metadata_json]], '$.through') IS NOT NULL)
		)
	`).Bind(dbx.Params{"workspace": target.WorkspaceID, "id": target.ID, "actor": actorID, "ids": goingIDs}).Row(&own)
	return own, err
}
