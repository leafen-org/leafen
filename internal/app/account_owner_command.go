package app

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/spf13/cobra"
)

// `leafen account set-owner` names the server's owner again
// (administrator_account_role.go) when the one it had is lost for good — a
// person who left, an account nobody can reach — or the server has none:
// whoever runs the server's program on its data folder holds the server, as
// the other account commands assume. The account named becomes a server
// administrator where it isn't one, the seat leaves whoever had it, who
// stays an administrator, and the server audit log keeps both. Neither the
// server's page nor its API has this way.

func accountSetOwnerCommand(pb *pocketbase.PocketBase) *cobra.Command {
	var email, name, id string
	command := &cobra.Command{
		Use:   "set-owner",
		Short: "Make an account the server's owner, when the owner it had is lost",
		Long: "Makes the active account with --email, --name or --id the server's owner: the one server administrator who adds and " +
			"removes administrators and hands ownership on. It becomes an administrator if it isn't one; the owner before stays an " +
			"administrator. For a server whose owner can't hand ownership on themselves. Works while the server runs.",
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			user, err := accountForCommand(pb, email, name, id)
			if err != nil {
				return err
			}
			changed, err := setServerOwnerFromCommand(pb, user)
			if err != nil {
				return err
			}
			if !changed {
				fmt.Fprintf(cmd.OutOrStdout(), "%s is this server's owner already.\n", accountLabel(user))
				return nil
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s is this server's owner now.\n", accountLabel(user))
			return nil
		},
	}
	command.Flags().StringVar(&email, "email", "", "the account's email")
	command.Flags().StringVar(&name, "name", "", "the account's name, where no other account has it")
	command.Flags().StringVar(&id, "id", "", "the account's ID")
	command.MarkFlagsOneRequired("email", "name", "id")
	command.MarkFlagsMutuallyExclusive("email", "name", "id")
	return command
}

// setServerOwnerFromCommand makes the account the owner, an administrator
// first where it isn't one, and keeps each in the audit log; it says whether
// anything changed.
func setServerOwnerFromCommand(app core.App, user *core.Record) (bool, error) {
	changed := false
	err := app.RunInTransaction(func(txApp core.App) error {
		state, err := loadAdministratorAccountState(txApp, user.Id)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		switch state.Status {
		case administratorAccountStatusDeleting, administratorAccountStatusDeleted:
			return errors.New("the account is being deleted")
		case administratorAccountStatusDisabled:
			return errors.New("the account is turned off; an administrator turns it on again first, or name another account")
		}
		owner, err := serverOwner(txApp)
		if err != nil || owner == user.Id {
			return err
		}
		administrator, err := isAdministrator(txApp, user.Id)
		if err != nil {
			return err
		}
		now := time.Now().UTC().UnixMilli()
		revision := state.Revision
		if state.UserID != "" {
			// Screens holding the account as it was read it again.
			revision++
			if _, err := txApp.DB().NewQuery(`UPDATE {{leafen_administrator_account_states}}
				SET [[revision]]=[[revision]]+1,[[updated_by]]='',[[updated_at]]={:now} WHERE [[user_id]]={:userId}`).
				Bind(dbx.Params{"now": now, "userId": user.Id}).Execute(); err != nil {
				return err
			}
		}
		// Each run is its own request: the log keeps one event per account and request.
		if !administrator {
			if err := grantServerAdministrator(txApp, user.Id); err != nil {
				return err
			}
			if err := recordAdministratorAccountAudit(txApp, "", user.Id, "administrator-grant", state.Status, state.Status,
				revision, "command-"+core.GenerateDefaultRandomId(), now); err != nil {
				return err
			}
		}
		if err := moveServerOwnership(txApp, user.Id); err != nil {
			return err
		}
		changed = true
		return recordAdministratorAccountAudit(txApp, "", user.Id, accountAuditOwnerCommand, state.Status, state.Status,
			revision, "command-"+core.GenerateDefaultRandomId(), now)
	})
	return changed, err
}
