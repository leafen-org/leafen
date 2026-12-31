package app

import (
	"database/sql"
	"errors"
	"strconv"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The server has one owner, one of its administrators: the person or
// company the server belongs to. Its administrators all run the server
// (backups, sign-in, accounts, settings), but only the owner makes another
// active account a server administrator or removes one, and only the owner
// hands the seat on, to another active administrator, staying an
// administrator themselves. No other administrator changes the owner's
// account in any way — removing it as an administrator, suspending it,
// signing it out, resetting its password or turning off its 2-step
// verification, making a device code for it or deleting it — so the seat is
// never taken or emptied from outside; the owner deletes their own account
// only once they have handed the seat on (account_deletion.go). The first
// setup's administrator is the owner from the start (administrator.go), a
// server set up before the seat was gets its owner by migration 953
// (server_owner_schema.go), and an owner lost for good is named again only
// on the server's own computer, by `leafen account set-owner`
// (account_owner_command.go): whoever holds that computer holds the server.
// Every change is kept in the server audit log, the accounts' open screens
// learn it at once (noteServerSettingsChangedTo), and whoever is given a
// role is told in their inbox (server_role_notices.go). This is the one
// place these rules are decided, for the server's page, its API and the
// agents that use them.

const (
	accountAuditOwnerHandover = "owner-handover"
	accountAuditOwnerCommand  = "owner-command"
)

var (
	errAdministratorServerOwnerOnly               = errors.New(errorCodeAdministratorServerOwnerOnly)
	errAdministratorAccountServerOwner            = errors.New(errorCodeAdministratorAccountServerOwner)
	errAdministratorServerOwnerNeedsAdministrator = errors.New(errorCodeAdministratorServerOwnerNeedsAdministrator)
)

// What each refusal says, the same on the server's page (its catalogs say
// these in the reader's language), its API and an agent's call.
const (
	serverOwnerOnlyMessage               = "Only the server's owner adds and removes server administrators and hands the server's ownership on."
	serverOwnerAccountMessage            = "This is the server owner's account, which only its owner changes."
	serverOwnerNeedsAdministratorMessage = "The server's ownership goes only to another active server administrator."
	serverOwnerAccountDeletionRefusal    = "You're this server's owner. Hand the server's ownership to another administrator before you delete your account."
)

// serverOwner is the server's owner, or "" on a server without one (none of
// its administrators was active when the seat came in).
func serverOwner(app core.App) (string, error) {
	owner := ""
	err := app.DB().NewQuery(`SELECT [[user_id]] FROM {{leafen_administrators}} WHERE [[server_owner]] = 1`).Row(&owner)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return owner, err
}

// refuseUnlessServerOwner refuses an administrator's change only the owner
// makes.
func refuseUnlessServerOwner(app core.App, actorID string) error {
	owner, err := serverOwner(app)
	if err != nil {
		return err
	}
	if owner == "" || owner != actorID {
		return errAdministratorServerOwnerOnly
	}
	return nil
}

// serverOwnerActions are the changes of an account only the owner makes.
var serverOwnerActions = map[string]bool{
	"administrator-grant": true, "administrator-revoke": true, accountAuditOwnerHandover: true,
}

// refuseAdministratorAccountChange refuses an administrator's change to
// another account that is the owner's to make, or made to the owner's
// account, before anything else of the change is weighed: whether the
// account changed meanwhile says nothing to one who may not make it.
func refuseAdministratorAccountChange(app core.App, action, actorID, targetID string) error {
	if serverOwnerActions[action] {
		if err := refuseUnlessServerOwner(app, actorID); err != nil {
			return err
		}
	}
	return refuseServerOwnerAccount(app, actorID, targetID)
}

// refuseServerOwnerAccount refuses an administrator's change to the owner's
// account, unless the owner makes it.
func refuseServerOwnerAccount(app core.App, actorID, targetID string) error {
	owner, err := serverOwner(app)
	if err != nil {
		return err
	}
	if owner != "" && owner == targetID && actorID != owner {
		return errAdministratorAccountServerOwner
	}
	return nil
}

func updateAdministratorAccountRole(event *core.RequestEvent) error {
	input := administratorAccountRoleInput{}
	if err := event.BindBody(&input); err != nil {
		return administratorAccountBodyError(event, "account change", err, "role-bind")
	}
	action := "administrator-revoke"
	if input.Administrator {
		action = "administrator-grant"
	}
	return applyAdministratorAccountMutation(event, input.RequestID, input.ExpectedRevision, action, strconv.FormatBool(input.Administrator),
		func(txApp core.App, targetID string, state storedAdministratorAccountState) (string, error) {
			noteServerSettingsChangedTo(txApp, []string{targetID})
			if input.Administrator {
				if state.Status != administratorAccountStatusActive {
					return "", errAdministratorAccountDisabled
				}
				already, err := isAdministrator(txApp, targetID)
				if err != nil || already {
					return state.Status, err
				}
				if err := grantServerAdministrator(txApp, targetID); err != nil {
					return "", err
				}
				actor, _ := authenticatedUser(event)
				return state.Status, tellServerRole(txApp, serverAdministratorActivityPrefix, actor.Id, targetID)
			}
			if _, err := txApp.DB().NewQuery(`DELETE FROM {{leafen_administrators}} WHERE [[user_id]] = {:userId}`).
				Bind(dbx.Params{"userId": targetID}).Execute(); err != nil {
				return "", err
			}
			return state.Status, untellServerRole(txApp, serverAdministratorActivityPrefix, targetID)
		})
}

func grantServerAdministrator(app core.App, userID string) error {
	_, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_administrators}} ([[user_id]], [[created_at]]) VALUES ({:userId}, {:now})
		ON CONFLICT ([[user_id]]) DO NOTHING
	`).Bind(dbx.Params{"userId": userID, "now": time.Now().UTC().UnixMilli()}).Execute()
	return err
}

// handOnServerOwnership has the owner hand the seat to another active
// administrator; the owner stays an administrator.
func handOnServerOwnership(event *core.RequestEvent) error {
	input := administratorAccountMutationInput{}
	if err := event.BindBody(&input); err != nil {
		return administratorAccountBodyError(event, "account change", err, "owner-bind")
	}
	return applyAdministratorAccountMutation(event, input.RequestID, input.ExpectedRevision, accountAuditOwnerHandover, "",
		func(txApp core.App, targetID string, state storedAdministratorAccountState) (string, error) {
			actor, _ := authenticatedUser(event)
			if state.Status != administratorAccountStatusActive {
				return "", errAdministratorServerOwnerNeedsAdministrator
			}
			if err := moveServerOwnership(txApp, targetID); err != nil {
				return "", err
			}
			noteServerSettingsChangedTo(txApp, []string{actor.Id, targetID})
			// The one who hands it on was told of theirs as they got it, if they did.
			if err := untellServerRole(txApp, serverOwnerActivityPrefix, actor.Id); err != nil {
				return "", err
			}
			return state.Status, tellServerRole(txApp, serverOwnerActivityPrefix, actor.Id, targetID)
		})
}

// moveServerOwnership makes an administrator the owner, the seat leaving
// whoever had it.
func moveServerOwnership(app core.App, userID string) error {
	administrator, err := isAdministrator(app, userID)
	if err != nil {
		return err
	}
	if !administrator {
		return errAdministratorServerOwnerNeedsAdministrator
	}
	if _, err := app.DB().NewQuery(`UPDATE {{leafen_administrators}} SET [[server_owner]] = 0 WHERE [[server_owner]] = 1 AND [[user_id]] <> {:userId}`).
		Bind(dbx.Params{"userId": userID}).Execute(); err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`UPDATE {{leafen_administrators}} SET [[server_owner]] = 1 WHERE [[user_id]] = {:userId}`).
		Bind(dbx.Params{"userId": userID}).Execute()
	return err
}
