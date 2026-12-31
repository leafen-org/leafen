package organization

import (
	"net/http"
	"strings"
	"time"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A managed user's suspension: the
// person can't sign in or hear of anything until unsuspended, while their
// content, comments and the connections they set up stay as they are and
// others may still share pages with them and add them to workspaces. In
// Leafen every way they had in ends — their sessions, personal access tokens
// and AI connections, none of which comes back when the suspension is lifted
// (internal/app/account_access_end.go) — and no notification email or digest
// reaches them; a connection, which answers as its own bot, goes on. An SSO
// connection lifts only its own suspension, even once the person's email
// leaves its domains.

func suspendOrganizationManagedUser(event *core.RequestEvent) error {
	authorization, ok := authorizeManagedUsers(event)
	if !ok {
		return nil
	}
	userID := strings.TrimSpace(event.Request.PathValue("userId"))
	change := func(txApp core.App) error {
		if err := authorizeManagedUserTarget(txApp, authorization, userID); err != nil {
			return err
		}
		// Suspended already, by this organization or another, People shows
		// them deactivated as before.
		var before int
		if err := txApp.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_managed_user_suspensions}} WHERE [[user_id]] = {:userId}`).
			Bind(dbx.Params{"userId": userID}).Row(&before); err != nil {
			return err
		}
		now := time.Now().UTC().UnixMilli()
		result, err := txApp.DB().NewQuery(`
			INSERT INTO {{leafen_managed_user_suspensions}}
				([[connection_id]], [[user_id]], [[suspended_by]], [[suspended_at]])
			VALUES ({:connectionId}, {:userId}, {:actorId}, {:now})
			ON CONFLICT ([[connection_id]], [[user_id]]) DO NOTHING
		`).Bind(dbx.Params{
			"connectionId": authorization.ConnectionID, "userId": userID,
			"actorId": authorization.PrincipalID, "now": now,
		}).Execute()
		if err != nil {
			return err
		}
		if changed, err := result.RowsAffected(); err != nil || changed == 0 {
			return err
		}
		// Every way in ends, its AI connections too, and none comes back when the suspension is lifted.
		revoked, err := leafen.EndAccountAccess(txApp, userID)
		if err != nil {
			return err
		}
		if before == 0 {
			if err := leafen.AccountStandingChanged(txApp, userID, authorization.PrincipalID, now); err != nil {
				return err
			}
		}
		return recordManagedUserAudit(txApp, authorization, "managed_user.suspend", userID,
			map[string]any{"revokedSessions": revoked}, now)
	}
	// A key's call asks its person only for a suspension that would be made
	// (internal/app/user_key_acting_ask.go).
	err := leafen.RehearseBeforeAsking(event, change)
	if err == nil {
		if asked, askErr := leafen.AskBeforeActing(event); asked {
			return askErr
		}
		err = event.App.RunInTransaction(change)
	}
	if err != nil {
		return managedUsersError(event, err, "suspend")
	}
	return respondOrganizationManagedUser(event, authorization, userID)
}

// unsuspendOrganizationManagedUser lifts the connection's own suspension; the
// server's administrators lift every one the person has — another
// connection's, or one a connection taken away left: what a connection
// decided stays with the server, not with whoever next keeps its domain. A
// connection's administrator is told who lifts another's.
func unsuspendOrganizationManagedUser(event *core.RequestEvent) error {
	authorization, ok := authorizeManagedUsers(event)
	if !ok {
		return nil
	}
	userID := strings.TrimSpace(event.Request.PathValue("userId"))
	// Whose suspensions the call lifts: the connection's, or for the
	// server's administrators any.
	held := `[[user_id]] = {:userId} AND ({:everyConnection} OR [[connection_id]] = {:connectionId})`
	params := dbx.Params{"connectionId": authorization.ConnectionID, "userId": userID, "everyConnection": authorization.Administrator}
	change := func(txApp core.App) error {
		result, err := txApp.DB().NewQuery(`DELETE FROM {{leafen_managed_user_suspensions}}
			WHERE ` + held + ` AND [[deletion_job_id]] = ''`).Bind(params).Execute()
		if err != nil {
			return err
		}
		changed, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if changed == 0 {
			// A person to be deleted is restored instead (organization_managed_user_deletion.go).
			var scheduled, elsewhere int
			if err := txApp.DB().NewQuery(`SELECT
					(SELECT COUNT(*) FROM {{leafen_managed_user_suspensions}} WHERE `+held+`),
					(SELECT COUNT(*) FROM {{leafen_managed_user_suspensions}} WHERE [[user_id]] = {:userId})`).
				Bind(params).Row(&scheduled, &elsewhere); err != nil {
				return err
			}
			if scheduled > 0 {
				return errManagedUserDeletionScheduled
			}
			if elsewhere > 0 {
				return errManagedUserHeldElsewhere
			}
			// Nothing to lift: the person must still be one to manage.
			return authorizeManagedUserTarget(txApp, authorization, userID)
		}
		// No other suspension left: People shows them by their membership again.
		now := time.Now().UTC().UnixMilli()
		var still int
		if err := txApp.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_managed_user_suspensions}} WHERE [[user_id]] = {:userId}`).
			Bind(dbx.Params{"userId": userID}).Row(&still); err != nil {
			return err
		}
		if still == 0 {
			if err := leafen.AccountStandingChanged(txApp, userID, authorization.PrincipalID, now); err != nil {
				return err
			}
		}
		return recordManagedUserAudit(txApp, authorization, "managed_user.unsuspend", userID, nil, now)
	}
	// A key's call asks its person only for a lift that would be made
	// (internal/app/user_key_acting_ask.go).
	err := leafen.RehearseBeforeAsking(event, change)
	if err == nil {
		if asked, askErr := leafen.AskBeforeActing(event); asked {
			return askErr
		}
		err = event.App.RunInTransaction(change)
	}
	if err != nil {
		return managedUsersError(event, err, "unsuspend")
	}
	return respondOrganizationManagedUser(event, authorization, userID)
}

func recordManagedUserAudit(
	app core.App, authorization managedAuthorization, action, userID string, metadata map[string]any, now int64,
) error {
	return recordManagedAudit(app, authorization, leafen.OrganizationAuditEvent{
		ActorID: authorization.PrincipalID, Action: action, TargetType: "user", TargetID: userID, Metadata: metadata, OccurredAt: now,
	})
}

func respondOrganizationManagedUser(event *core.RequestEvent, authorization managedAuthorization, userID string) error {
	users, _, err := queryOrganizationManagedUsers(event.App, authorization.Scope,
		organizationManagedUserFilter{UserID: userID}, 1)
	if err != nil {
		return managedUsersError(event, err, "read")
	}
	if len(users) != 1 {
		return managedUsersError(event, errManagedUserNotFound, "read")
	}
	return event.JSON(http.StatusOK, users[0])
}

// suspendedUserSQL is an SQL expression, true when an SSO connection has
// suspended the user the given expression names, or its directory turned
// them off (scim_people.go) while they aren't out of its reach — someone
// it turned off before becoming a server or connection administrator, or
// moved from an organization's directory as such, signs in.
func suspendedUserSQL(userExpression string) string {
	return `(EXISTS (SELECT 1 FROM {{leafen_managed_user_suspensions}} [[suspension]]
		WHERE [[suspension]].[[user_id]] = ` + userExpression + `)
		OR EXISTS (SELECT 1 FROM {{leafen_sso_people}} [[turned_off]]
			WHERE [[turned_off]].[[user_id]] = ` + userExpression + ` AND [[turned_off]].[[active]] = 0
				AND NOT ` + leafen.SSOProtectedAccountSQL("[[turned_off]].[[connection_id]]", userExpression) + `))`
}
