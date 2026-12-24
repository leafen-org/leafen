package app

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/spf13/cobra"

	"leafen.org/leafen/internal/tryapps"
)

// `leafen serve --try-apps` starts a server to try apps on (internal/tryapps):
// `leafen app dev` starts one for whoever makes an app. The word it is started
// with is the only way to one. There is no setting of it and no environment
// variable, as those go from one machine to another with what they were copied
// with; and the folder's mark only ever takes away.

// tryAppsAsked says this process was started to try apps (readTryApps).
var tryAppsAsked bool

// takesTryApps gives `serve` its flag, in a build with apps.
func takesTryApps(serve *cobra.Command) *cobra.Command {
	if appPlatformAvailable {
		serve.Flags().Bool(tryapps.Flag, false, "try apps here: their clock can be put ahead, and no mail or push leaves; for a folder of its own")
	}
	return serve
}

// readTryApps reads the flag before the server's start, which the data folder
// is opened by.
func readTryApps(command *cobra.Command, args []string) error {
	flags, err := commandLineFlags(command, args)
	if err != nil {
		return err
	}
	given := commandLineValue(flags, tryapps.Flag)
	if given == "" {
		return nil
	}
	if tryAppsAsked, err = strconv.ParseBool(given); err != nil {
		return fmt.Errorf("--%s is given as it is, or not at all", tryapps.Flag)
	}
	return nil
}

// settleTryApps makes the server one to try apps on, or has an ordinary one
// take over a folder apps were tried in. A command that works beside the server
// of such a folder sends no mail of its own out either.
func settleTryApps(app core.App) error {
	folder := app.DataDir()
	switch {
	case tryAppsAsked:
		return tryapps.Begin(folder, holdsServerData(folder))
	case processServes(app):
		tried, err := tryapps.Leave(folder)
		if tried {
			fmt.Fprintln(os.Stdout, "leafen: apps were tried in this data folder; it is an ordinary server's from now on, and the mail and pushes that waited in it don't go out")
		}
		return err
	}
	return tryapps.Beside(folder)
}

// letGoOfTriedInvitations lets go of the invitations' and the members' mail
// that waits in a folder apps were tried in, once (tryapps.LetGo).
func letGoOfTriedInvitations(ctx context.Context, app core.App) error {
	return tryapps.LetGo("invitations", func() error {
		return app.RunInTransaction(func(in core.App) error {
			for _, statement := range []string{
				`UPDATE {{leafen_page_invite_emails}} SET [[status]] = 'skipped', [[error_code]] = 'tried', [[updated_at]] = MAX([[updated_at]], {:now}) WHERE [[status]] = 'pending'`,
				`UPDATE {{leafen_workspace_invitations}} SET [[mail_status]] = 'skipped', [[mail_error]] = 'tried', [[updated_at]] = MAX([[updated_at]], {:now}) WHERE [[mail_status]] = 'pending'`,
				`UPDATE {{leafen_managed_user_notices}} SET [[status]] = 'skipped', [[error_code]] = 'tried', [[updated_at]] = MAX([[updated_at]], {:now}) WHERE [[status]] = 'pending'`,
				`UPDATE {{leafen_workspace_membership_notifications}} SET [[mail_status]] = 'skipped', [[mail_error]] = 'tried' WHERE [[mail_status]] = 'pending'`,
			} {
				if _, err := in.DB().NewQuery(statement).WithContext(ctx).Bind(dbx.Params{"now": time.Now().UnixMilli()}).Execute(); err != nil {
					return err
				}
			}
			return nil
		})
	})
}
