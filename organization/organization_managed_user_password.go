package organization

import (
	"net/http"
	"strings"
	"time"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Password resets for managed users (and the Identity row that forces a
// reset at every managed user's next sign-in): one person's or everyone's
// but the admin's, each told
// by email. In Leafen the person sets a new password the
// next time they open the app, as after a server administrator's reset
// (must_change_password), their current one still signing them in until
// then.

// resetManagedUserPassword asks one person for a new password and queues the
// email telling them, from their connection.
func resetManagedUserPassword(app core.App, authorization managedAuthorization, userID string, now int64) error {
	if err := leafen.SetMustChangePasswordInTransaction(app, userID, authorization.PrincipalID, leafen.AccountPasswordReasonReset); err != nil {
		return err
	}
	if authorization.ConnectionID == "" {
		connectionID, err := managedPersonConnection(app, authorization.Scope, userID)
		if err != nil {
			return err
		}
		authorization.Scope, authorization.ConnectionID = scopeOf(connectionID), connectionID
	}
	if err := queueManagedUserNotice(app, authorization.ConnectionID, userID, managedUserNoticePasswordReset, ""); err != nil {
		return err
	}
	return recordManagedUserAudit(app, authorization, "managed_user.password_reset", userID, nil, now)
}

func resetOrganizationManagedUserPassword(event *core.RequestEvent) error {
	authorization, ok := authorizeManagedUsers(event)
	if !ok {
		return nil
	}
	userID := strings.TrimSpace(event.Request.PathValue("userId"))
	change := func(txApp core.App) error {
		if err := authorizeManagedUserTarget(txApp, authorization, userID); err != nil {
			return err
		}
		return resetManagedUserPassword(txApp, authorization, userID, time.Now().UTC().UnixMilli())
	}
	// A key's call asks its person only for a reset that would be made
	// (internal/app/user_key_acting_ask.go).
	err := leafen.RehearseBeforeAsking(event, change)
	if err == nil {
		if asked, askErr := leafen.AskBeforeActing(event); asked {
			return askErr
		}
		err = event.App.RunInTransaction(change)
	}
	if err != nil {
		return managedUsersError(event, err, "password-reset")
	}
	return respondOrganizationManagedUser(event, authorization, userID)
}

// resetOrganizationManagedUserPasswords asks everyone on the connections'
// domains for a new password but those an admin doesn't act on: the admin
// and anyone their connection keeps out of its reach.
func resetOrganizationManagedUserPasswords(event *core.RequestEvent) error {
	authorization, ok := authorizeManagedUsers(event)
	if !ok {
		return nil
	}
	users := 0
	change := func(txApp core.App) error {
		ids := []string{}
		if err := txApp.DB().NewQuery(`SELECT [[id]] FROM (` + organizationManagedUsersSQL + `)`).Bind(dbx.Params{
			"ssoScope": authorization.Scope, "query": "", "id": "",
		}).Column(&ids); err != nil {
			return err
		}
		ids, err := managedTargetsOf(txApp, authorization, ids)
		if err != nil {
			return err
		}
		now := time.Now().UTC().UnixMilli()
		for _, id := range ids {
			if err := resetManagedUserPassword(txApp, authorization, id, now); err != nil {
				return err
			}
			users++
		}
		return nil
	}
	// A key's call asks its person only for a reset that would be made
	// (internal/app/user_key_acting_ask.go).
	err := leafen.RehearseBeforeAsking(event, change)
	if err == nil {
		if asked, askErr := leafen.AskBeforeActing(event); asked {
			return askErr
		}
		users = 0
		err = event.App.RunInTransaction(change)
	}
	if err != nil {
		return managedUsersError(event, err, "password-reset-all")
	}
	return event.JSON(http.StatusOK, map[string]int{"users": users})
}
