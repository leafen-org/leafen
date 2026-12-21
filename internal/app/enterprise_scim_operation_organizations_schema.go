package app

import (
	"context"
	"encoding/json"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// 964: the organizations a directory's change of a company group reaches,
// gathered as its turns go. A group's new list goes in a turn of people at a
// time, and the turn that puts it in use told every organization of every
// person on the old list and the new one — read in that one write, three
// times over, however large the group (the group's own row's trigger joined
// all its people; the turn read them all again, and then their
// memberships). Each turn now notes the organizations of the people it puts
// on the new list, the turn that puts it in use tells those, and each turn
// that clears the old list tells the organizations of the people it clears:
// every write does as much as its own turn of people. The group's own row
// tells its organizations itself only when its name changes or it goes.

const scimOperationOrganizationsTable = "leafen_scim_operation_organizations"

const companyGroupsSettingsUpdateTrigger = companyGroupsTable + "_settings_UPDATE"

func ensureNativeSCIMOperationOrganizationsSchema(app core.App) error {
	for _, statement := range []string{
		`CREATE TABLE {{leafen_scim_operation_organizations}} (
			[[operation_id]] TEXT NOT NULL REFERENCES {{leafen_scim_operations}} ([[id]]) ON DELETE CASCADE,
			[[organization_id]] TEXT NOT NULL,
			PRIMARY KEY ([[operation_id]], [[organization_id]])
		) WITHOUT ROWID`,
		`DROP TRIGGER IF EXISTS [[` + companyGroupsSettingsUpdateTrigger + `]]`,
		// A name changed or the group gone shows in the settings of the
		// organizations that used it: those of the people on the list it had.
		`CREATE TRIGGER [[` + companyGroupsSettingsUpdateTrigger + `]] AFTER UPDATE ON {{leafen_company_groups}}
			WHEN OLD.[[display_name]] IS NOT NEW.[[display_name]] OR OLD.[[deleted_at]] IS NOT NEW.[[deleted_at]]
			BEGIN UPDATE {{leafen_organization_policy_state}} SET [[settings_revision]] = [[settings_revision]] + 1
				WHERE [[organization_id]] IN (SELECT [[membership]].[[organization]] FROM {{leafen_company_group_members}} [[link]]
					JOIN {{leafen_organization_memberships}} [[membership]] ON [[membership]].[[user]] = [[link]].[[user_id]]
					WHERE [[link]].[[group_id]] = NEW.[[id]] AND [[link]].[[generation]] = OLD.[[active_generation]]); END`,
	} {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateNativeSCIMOperationOrganizationsSchema(app)
}

func validateNativeSCIMOperationOrganizationsSchema(app core.App) error {
	if err := requireTableColumns(app, scimOperationOrganizationsTable, []string{"operation_id", "organization_id"}); err != nil {
		return err
	}
	var guarded int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM sqlite_master WHERE [[type]] = 'trigger' AND [[name]] = {:name}
		AND [[sql]] LIKE '%OLD.%active_generation%'`).Bind(dbx.Params{"name": companyGroupsSettingsUpdateTrigger}).Row(&guarded); err != nil {
		return err
	}
	if guarded != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}

// noteSCIMOperationOrganizations keeps, for a company group's change, the
// organizations of the accounts a turn of it puts on the group's new list.
func noteSCIMOperationOrganizations(ctx context.Context, app core.App, operationID string, userIDs []string) error {
	if len(userIDs) == 0 {
		return nil
	}
	encoded, err := json.Marshal(userIDs)
	if err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`INSERT OR IGNORE INTO {{leafen_scim_operation_organizations}} ([[operation_id]], [[organization_id]])
		SELECT DISTINCT {:operationId}, [[organization]] FROM {{leafen_organization_memberships}}
		WHERE [[user]] IN (SELECT [[value]] FROM json_each({:users}))`).
		Bind(dbx.Params{"operationId": operationID, "users": string(encoded)}).WithContext(ctx).Execute()
	return err
}

// tellSCIMOperationOrganizations tells the organizations a change of the
// company group noted (noteSCIMOperationOrganizations) that the group's list
// in use changed, as its own row told them before — their settings read the
// group again — and as a change of its people does (companyPeopleChanged):
// their access is read again, the databases the group reaches follow, and the
// apps given to the group follow its people. The notes go with it.
func tellSCIMOperationOrganizations(ctx context.Context, app core.App, operationID, groupID string, now int64) error {
	organizations := []string{}
	if err := app.DB().NewQuery(`SELECT [[organization_id]] FROM {{leafen_scim_operation_organizations}}
		WHERE [[operation_id]] = {:operationId} ORDER BY [[organization_id]]`).
		Bind(dbx.Params{"operationId": operationID}).WithContext(ctx).Column(&organizations); err != nil {
		return err
	}
	// The people of its new list are read a turn at a time, not here.
	if err := companyGroupOrganizationsChanged(ctx, app, organizations, groupID, nil, now); err != nil {
		return err
	}
	_, err := app.DB().NewQuery(`DELETE FROM {{leafen_scim_operation_organizations}} WHERE [[operation_id]] = {:operationId}`).
		Bind(dbx.Params{"operationId": operationID}).WithContext(ctx).Execute()
	return err
}

// tellSCIMClearedOrganizations tells the organizations of the accounts a
// turn of a change of the company group takes off its old list that the
// group changed, as tellSCIMOperationOrganizations tells those of the new
// list.
func tellSCIMClearedOrganizations(ctx context.Context, app core.App, groupID string, userIDs []string, now int64) error {
	if len(userIDs) == 0 {
		return nil
	}
	encoded, err := json.Marshal(userIDs)
	if err != nil {
		return err
	}
	organizations := []string{}
	if err := app.DB().NewQuery(`SELECT DISTINCT [[organization]] FROM {{leafen_organization_memberships}}
		WHERE [[user]] IN (SELECT [[value]] FROM json_each({:users})) ORDER BY [[organization]]`).
		Bind(dbx.Params{"users": string(encoded)}).WithContext(ctx).Column(&organizations); err != nil {
		return err
	}
	return companyGroupOrganizationsChanged(ctx, app, organizations, groupID, userIDs, now)
}

// forgetSCIMOperationOrganizations drops what a change that won't be put in
// use noted.
func forgetSCIMOperationOrganizations(ctx context.Context, app core.App, operationID string) error {
	_, err := app.DB().NewQuery(`DELETE FROM {{leafen_scim_operation_organizations}} WHERE [[operation_id]] = {:operationId}`).
		Bind(dbx.Params{"operationId": operationID}).WithContext(ctx).Execute()
	return err
}

// companyGroupOrganizationsChanged tells the organizations of a change of
// the company group's list, people the ones it moved where they are known.
func companyGroupOrganizationsChanged(ctx context.Context, app core.App, organizations []string, groupID string, people []string, now int64) error {
	for _, organizationID := range organizations {
		if _, err := app.DB().NewQuery(`UPDATE {{leafen_organization_policy_state}} SET [[settings_revision]] = [[settings_revision]] + 1
			WHERE [[organization_id]] = {:organizationId}`).Bind(dbx.Params{"organizationId": organizationID}).WithContext(ctx).Execute(); err != nil {
			return err
		}
		if err := bumpOrganizationPolicyContext(ctx, app, organizationID, now); err != nil {
			return err
		}
		if err := announceCompanyGroupsChange(app, organizationID, []string{groupID}, people); err != nil {
			return err
		}
		appsChangedWithPeople(app, organizationID)
	}
	return nil
}

// For the organization module's directory turns.
var (
	NoteSCIMOperationOrganizations   = noteSCIMOperationOrganizations
	TellSCIMOperationOrganizations   = tellSCIMOperationOrganizations
	TellSCIMClearedOrganizations     = tellSCIMClearedOrganizations
	ForgetSCIMOperationOrganizations = forgetSCIMOperationOrganizations
)
