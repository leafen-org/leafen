package organization

import (
	"database/sql"
	"encoding/json"
	"errors"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a directory's change of a group leaves in the group's record
// (internal/app/company_group_changes.go), a turn's people with each turn:
// who the new list adds as it is put together, and who the old one loses as
// it is cleared, so a group of everyone writes no more at once than it did.

// claimedGroup is the connection's group its sign-ins' claim filled that the
// directory now sends — by its externalId, as a provider whose claim names
// groups by ID keeps the same ID in both, else by its name — or "".
func (handler *enterpriseSCIMGroupHandler) claimedGroup(payload leafen.SCIMGroupMutationPayload) (string, error) {
	var id string
	err := handler.app.DB().NewQuery(`SELECT [[id]] FROM {{leafen_company_groups}}
		WHERE [[connection_id]] = {:connection} AND [[source]] = 'claim' AND [[deleted_at]] = 0
			AND ([[external_id]] IN ({:external}, {:name}) AND [[external_id]] <> '' OR [[display_name]] = {:name})
		ORDER BY [[external_id]] = {:external} DESC, [[external_id]] = {:name} DESC, [[id]] LIMIT 1`).
		Bind(dbx.Params{"connection": handler.connectionID, "external": payload.ExternalID, "name": payload.DisplayName}).Row(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return id, err
}

// makeSCIMGroup makes the group a directory sends, or takes over the one its
// id names where the connection's sign-ins filled it, its people staying
// until the directory's list is in use. It answers the generation in use.
func makeSCIMGroup(app core.App, connectionID, groupID string, payload leafen.SCIMGroupMutationPayload, now int64) (int, error) {
	change := leafen.CompanyGroupChange{GroupID: groupID, ConnectionID: connectionID,
		Change: leafen.CompanyGroupTakenOver, Source: leafen.CompanyGroupChangeBySCIM}
	var generation int
	err := app.DB().NewQuery(`UPDATE {{leafen_company_groups}}
		SET [[source]] = 'scim', [[external_id]] = {:external}, [[current_payload_hash]] = '', [[updated_at]] = max([[updated_at]] + 1, {:now})
		WHERE [[id]] = {:id} AND [[connection_id]] = {:connection} AND [[source]] = 'claim' AND [[deleted_at]] = 0
		RETURNING [[active_generation]]`).Bind(dbx.Params{
		"id": groupID, "connection": connectionID, "external": payload.ExternalID, "now": now,
	}).Row(&generation)
	if err == nil {
		return generation, leafen.RecordCompanyGroupChange(app, change, now)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	if _, err := app.DB().Insert(leafen.CompanyGroupsTable, dbx.Params{
		"id": groupID, "connection_id": connectionID, "source": leafen.CompanyGroupSourceSCIM,
		"display_name": payload.DisplayName, "normalized_name": normalizeSCIMGroupName(payload.DisplayName),
		"external_id": payload.ExternalID, "active_generation": 0, "current_payload_hash": "",
		"deleted_at": 0, "created_by": "", "created_at": now, "updated_at": now, "synced_at": now,
	}).Execute(); err != nil {
		return 0, err
	}
	change.Change, change.Detail = leafen.CompanyGroupMade, payload.DisplayName
	return 0, leafen.RecordCompanyGroupChange(app, change, now)
}

func scimGroupPeopleChange(operation storedSCIMOperation, change string) leafen.CompanyGroupChange {
	return leafen.CompanyGroupChange{GroupID: operation.ResourceID, ConnectionID: operation.ConnectionID,
		Change: change, Source: leafen.CompanyGroupChangeBySCIM, OperationID: operation.ID}
}

// recordSCIMGroupArrivals keeps, of the people a turn puts on the group's new
// list, those who aren't on the one in use.
func recordSCIMGroupArrivals(app core.App, operation storedSCIMOperation, members []storedSCIMOperationMember, now int64) error {
	ids := make([]string, 0, len(members))
	for _, member := range members {
		ids = append(ids, member.UserID)
	}
	encoded, err := json.Marshal(ids)
	if err != nil || len(ids) == 0 {
		return err
	}
	came := []string{}
	if err := app.DB().NewQuery(`SELECT [[given]].[[value]] FROM json_each({:ids}) [[given]]
		WHERE NOT EXISTS (SELECT 1 FROM {{leafen_company_groups}} [[group]]
			JOIN {{leafen_company_group_members}} [[member]] ON [[member]].[[group_id]] = [[group]].[[id]] AND ` +
		leafen.CompanyGroupMemberNowSQL("[[member]]", "[[group]]") + `
			WHERE [[group]].[[id]] = {:group} AND [[member]].[[user_id]] = [[given]].[[value]])`).
		Bind(dbx.Params{"ids": string(encoded), "group": operation.ResourceID}).Column(&came); err != nil {
		return err
	}
	return leafen.RecordCompanyGroupPeople(app, scimGroupPeopleChange(operation, leafen.CompanyGroupJoined), came, now)
}

// countSCIMGroupChange counts who came on a group's list and who goes as the
// operation's is put in use: those it noted (recordSCIMGroupArrivals), and
// those on the list until now the new one doesn't name.
func countSCIMGroupChange(app core.App, operation storedSCIMOperation) (came, went int, err error) {
	var before int
	err = app.DB().NewQuery(`SELECT
			(SELECT COUNT(*) FROM {{leafen_company_group_changes}} WHERE `+leafen.PartialIndexKey(`[[operation_id]]`, ` = {:operation}`)+` AND [[change]] = 'joined'),
			(SELECT COUNT(*) FROM {{leafen_company_group_members}} [[member]] WHERE [[member]].[[group_id]] = [[group]].[[id]]
				AND `+leafen.CompanyGroupMemberNowSQL("[[member]]", "[[group]]")+`)
		FROM {{leafen_company_groups}} [[group]] WHERE [[group]].[[id]] = {:group}`).
		Bind(dbx.Params{"operation": operation.ID, "group": operation.ResourceID}).Row(&came, &before)
	return came, max(0, before-(operation.Total-came)), err
}

// recordSCIMGroupItself keeps that the directory renamed the group or took it
// away.
func recordSCIMGroupItself(app core.App, operation storedSCIMOperation, payload leafen.SCIMGroupOperationMetadata, priorName string, now int64) error {
	change := scimGroupPeopleChange(operation, leafen.CompanyGroupRenamed)
	change.Detail = payload.DisplayName
	if payload.Deleted {
		change.Change = leafen.CompanyGroupDeleted
	} else if payload.DisplayName == priorName {
		return nil
	}
	return leafen.RecordCompanyGroupChange(app, change, now)
}

// recordSCIMGroupLeavings keeps, of the old list's people a turn clears,
// those the list in use doesn't have. A group that went says so once, not
// for each of its people.
func recordSCIMGroupLeavings(app core.App, operation storedSCIMOperation, rows []storedSCIMOldGenerationMember, now int64) error {
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.UserID)
	}
	encoded, err := json.Marshal(ids)
	if err != nil || len(ids) == 0 {
		return err
	}
	went := []string{}
	if err := app.DB().NewQuery(`SELECT DISTINCT [[given]].[[value]] FROM json_each({:ids}) [[given]]
		JOIN {{leafen_company_groups}} [[group]] ON [[group]].[[id]] = {:group} AND [[group]].[[deleted_at]] = 0
		WHERE NOT EXISTS (SELECT 1 FROM {{leafen_company_group_members}} [[member]]
			WHERE [[member]].[[group_id]] = {:group} AND [[member]].[[generation]] = {:generation} AND [[member]].[[user_id]] = [[given]].[[value]])`).
		Bind(dbx.Params{"ids": string(encoded), "group": operation.ResourceID, "generation": operation.TargetGeneration}).Column(&went); err != nil {
		return err
	}
	return leafen.RecordCompanyGroupPeople(app, scimGroupPeopleChange(operation, leafen.CompanyGroupLeft), went, now)
}

// forgetSCIMGroupArrivals takes away a turn of what an operation given up
// noted of people who never came, and says how many it took.
func forgetSCIMGroupArrivals(app core.App, operationID string) (int64, error) {
	result, err := app.DB().NewQuery(`DELETE FROM {{leafen_company_group_changes}} WHERE [[id]] IN (
		SELECT [[id]] FROM {{leafen_company_group_changes}} WHERE ` + leafen.PartialIndexKey(`[[operation_id]]`, ` = {:operation}`) + ` AND [[change]] = 'joined' LIMIT {:limit})`).
		Bind(dbx.Params{"operation": operationID, "limit": leafen.SCIMOperationBatchSize}).Execute()
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}
