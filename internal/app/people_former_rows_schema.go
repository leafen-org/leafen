package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// People keeps someone who stops being a workspace's guest: a guest removed
// from the workspace stays a row, its Membership Type "Deactivated", left
// out by the views' filter and shown when it is lifted; shared a page
// again, the same row is a guest again. Their kept
// row (leafen_people_guests) turns 'deactivated' instead of going
// (readPeopleGuestsAgain), and People lists them (peopleFormerPeopleSQL).
// A member who leaves still goes unless they stay as a guest.

// peopleMembershipKeptDeactivated is a kept row of someone no longer the
// workspace's guest.
const peopleMembershipKeptDeactivated = "deactivated"

// peopleFormerPeopleSQL selects, as People's rows, the people the workspace
// bound as workspaceId keeps as former guests: not its owner, a member nor
// a guest again — the look turns them back before People reads them, and
// a write meanwhile is read here as it stands. They read by the name,
// picture and address they had as they stopped being its guest
// (keepFormerPeopleGuest): what they make of their account afterwards isn't
// the workspace's to learn, as of a member who left. Its columns are those of
// readPeopleDirectoryList's rows, each deactivated.
func peopleFormerPeopleSQL(shown string) string {
	return `
	SELECT [[user]].[[id]] AS [[id]], [[user]].[[name]] AS [[name]], [[user]].[[profile_avatar]] AS [[profile_avatar]], 1, 0, [[user]].[[email]] AS [[email]]
	FROM (SELECT [[former]].[[user_id]] AS [[id]], [[former]].[[name]] AS [[name]], [[former]].[[avatar]] AS [[profile_avatar]], ` + accountEmailSQL("former") + ` AS [[email]]
		FROM {{leafen_people_guests}} [[former]] JOIN {{users}} [[account]] ON [[account]].[[id]] = [[former]].[[user_id]]
		WHERE [[former]].[[workspace_id]] = {:workspaceId} AND [[former]].[[membership]] = '` + peopleMembershipKeptDeactivated + `') [[user]]
	WHERE [[user]].[[id]] NOT IN (SELECT [[workspace_owner]] FROM {{leafen_workspaces}} WHERE [[id]] = {:workspaceId}
			UNION SELECT [[user_id]] FROM {{leafen_workspace_memberships}} WHERE [[workspace_id]] = {:workspaceId})
		AND [[user]].[[id]] NOT IN (SELECT [[account_id]] FROM [[guest_share]] WHERE [[account_id]] IS NOT NULL)` + shown + `
	`
}

// ensureFormerPeopleNamesSchema has the workspace's kept former guests keep
// who they were. When those kept already left isn't known by what name: they
// keep the one they have as the update comes. Beside it, the people a
// workspace asks its owner about say whether a move brought the question
// (workspace_move_rules_in.go).
func ensureFormerPeopleNamesSchema(app core.App) error {
	for _, statement := range []string{
		`ALTER TABLE {{leafen_people_guests}} ADD COLUMN [[name]] TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE {{leafen_people_guests}} ADD COLUMN [[avatar]] TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE {{leafen_people_guests}} ADD COLUMN [[email]] TEXT NOT NULL DEFAULT ''`,
		keepFormerPeopleNamesSQL + ` WHERE [[membership]] = '` + peopleMembershipKeptDeactivated + `'`,
		`ALTER TABLE {{leafen_workspace_left_members}} ADD COLUMN [[brought]] INTEGER NOT NULL DEFAULT 0 CHECK ([[brought]] IN (0, 1))`,
	} {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateFormerPeopleNamesSchema(app)
}

// keepFormerPeopleNamesSQL keeps, of the rows its caller narrows it to, who
// each person is now.
var keepFormerPeopleNamesSQL = `UPDATE {{leafen_people_guests}} SET ([[name]], [[avatar]], [[email]]) = (
	SELECT COALESCE(MAX([[name]]), ''), COALESCE(MAX([[profile_avatar]]), ''), COALESCE(MAX(` + accountEmailSQL("account") + `), '') FROM {{users}} [[account]]
	WHERE [[account]].[[id]] = {{leafen_people_guests}}.[[user_id]])`

func validateFormerPeopleNamesSchema(app core.App) error {
	var columns int
	if err := app.DB().NewQuery(`SELECT
		(SELECT COUNT(*) FROM pragma_table_info('leafen_people_guests') WHERE [[name]] IN ('name', 'avatar', 'email') AND [[notnull]] = 1)
		+ (SELECT COUNT(*) FROM pragma_table_info('leafen_workspace_left_members') WHERE [[name]] = 'brought' AND [[notnull]] = 1)`).Row(&columns); err != nil {
		return err
	}
	if columns != 4 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
