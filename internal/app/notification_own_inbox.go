package app

import (
	"database/sql"
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Where a notice of Leafen's own to a person lands: about their account, their
// agents, the server they administer or an app they asked something of, and so
// about no workspace. It is in the inbox of one of their workspaces, as the
// inbox is a workspace's; someone in none — who uses the messenger, the drive
// or an app alone, or left their last — has an inbox of their own for these,
// at the same place in the pages, until they are in one: then what it holds is
// that workspace's inbox's, and never in both.
//
// Nothing of it is the workspace's: a notice is its person's alone, wherever it
// lies, and no one else reads or counts it.

// ownNoticeInbox stands where a workspace's ID does for a person's own inbox,
// in their notices' rows and in the inbox's addresses; no workspace has it.
const ownNoticeInbox = "own"

// personNoticeInbox is where a notice to a person lands: the first of the
// workspaces they own or belong to, then of those a page of which is shared
// with them, else their own. One about an app of an organization's is for its
// people alone: "" for someone in none of its workspaces.
func personNoticeInbox(app core.App, userID, organizationID string) (string, error) {
	inbox, err := personWorkspaceInbox(app, userID, organizationID)
	if err != nil || organizationID != "" {
		return inbox, err
	}
	if inbox == "" {
		return ownNoticeInbox, nil
	}
	// One told again takes the place of the one before, which may wait in their own yet.
	settledOwnNotices(app, userID)
	return inbox, nil
}

func personWorkspaceInbox(app core.App, userID, organizationID string) (string, error) {
	var workspaceID string
	err := app.DB().NewQuery(`SELECT [[workspace]].[[id]] FROM {{leafen_workspaces}} [[workspace]]
		WHERE [[workspace]].[[app_install_id]] = '' AND [[workspace]].[[deletion_job_id]] = ''
			AND ({:organization} = '' OR [[workspace]].[[organization]] = {:organization})
			AND ([[workspace]].[[workspace_owner]] = {:user} OR EXISTS (SELECT 1 FROM {{leafen_workspace_memberships}} [[membership]]
				WHERE [[membership]].[[workspace_id]] = [[workspace]].[[id]] AND [[membership]].[[user_id]] = {:user}))
		ORDER BY [[workspace]].[[created]], [[workspace]].[[id]] LIMIT 1`).
		Bind(dbx.Params{"user": userID, "organization": organizationID}).Row(&workspaceID)
	switch {
	case err == nil:
		return workspaceID, nil
	case !errors.Is(err, sql.ErrNoRows):
		return "", err
	case organizationID != "":
		return "", nil
	}
	guests, err := loadBootstrapGuestWorkspaces(app, userID)
	if err != nil {
		return "", err
	}
	for _, guest := range guests {
		// One whose shared pages are all in the trash opens no inbox now.
		if _, err := authorizeCommentNotificationScope(app, userID, guest.ID); err == nil {
			return guest.ID, nil
		} else if !isPermissionDenied(err) {
			return "", err
		}
	}
	return "", nil
}

// missedInOwnInbox says a notice that otherwise waits in the inbox alone goes
// by mail and push too, as its person's settings say: they are in no workspace,
// so nothing they use shows them an inbox, and this is one not to be missed.
func missedInOwnInbox(inbox string) bool { return inbox == ownNoticeInbox }

// agentsTargetIn is where a notice about a person's agents opens: their list
// in the settings, or for someone in none the page of one of them, with the
// address to connect it at — the settings of an app of 0.10.2 and earlier
// have no list for them.
func agentsTargetIn(inbox, connectionID string) string {
	if inbox == ownNoticeInbox {
		return developerMcpTokenPath(connectionID)
	}
	return "/settings?section=agents"
}

// deliveryPlaceOf is the place a notice's mail and push are queued under, the
// workspace it is in or none.
func deliveryPlaceOf(projection productNotificationProjection) string {
	if projection.WorkspaceID == ownNoticeInbox {
		return ""
	}
	return projection.WorkspaceID
}

// settleOwnNotices moves what a person's own inbox holds, read or not as it
// is, to the inbox of a workspace they are in by now. It is asked wherever
// their inboxes are read or a notice is put in one, however they came to be in
// it; for someone with nothing there it is one read of an index.
func settleOwnNotices(app core.App, userID string) error {
	holds := false
	if err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_notifications}} WHERE [[workspace_id]] = {:own} AND [[user_id]] = {:user})`).
		Bind(dbx.Params{"own": ownNoticeInbox, "user": userID}).Row(&holds); err != nil || !holds {
		return err
	}
	inbox, err := personWorkspaceInbox(app, userID, "")
	if err != nil || inbox == "" {
		return err
	}
	params := dbx.Params{"own": ownNoticeInbox, "user": userID, "inbox": inbox, "now": time.Now().UnixMilli()}
	if err := app.RunInTransaction(func(tx core.App) error {
		// One told again in the workspace since is there already.
		for _, statement := range []string{
			`UPDATE OR IGNORE {{leafen_notifications}} SET [[workspace_id]] = {:inbox}, [[updated_at]] = max([[updated_at]], {:now})
				WHERE [[workspace_id]] = {:own} AND [[user_id]] = {:user}`,
			`DELETE FROM {{leafen_notifications}} WHERE [[workspace_id]] = {:own} AND [[user_id]] = {:user}`,
		} {
			if _, err := tx.DB().NewQuery(statement).Bind(params).Execute(); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}
	noteWorkspaceNotices(app, map[[2]string]struct{}{{inbox, userID}: {}})
	return nil
}

// settledOwnNotices settles them before a person's inboxes are read. Left
// where they are by a write that failed, they are settled at the next read.
func settledOwnNotices(app core.App, userID string) {
	if err := settleOwnNotices(app, userID); err != nil {
		app.Logger().Warn("leafen: a person's own notices weren't moved to their workspace's inbox", "error", err)
	}
}
