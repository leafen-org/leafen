package app

import (
	"context"
	"errors"
	"strconv"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The administrators hear once, in their inbox and nowhere else, that there
// are accounts only they can say it of (account_belongings_choices.go): as
// the server first runs with something on it that treats people from outside
// another way, and none after, whoever comes to be among them later. A server
// with none keeps that it looked.

const accountsUnplacedActivityPrefix = "accounts-unplaced:"

// tellAccountsUnplaced looks and tells, behind the server's start or a
// service's turning on.
func tellAccountsUnplaced(app core.App) {
	serverBackgroundOf(app).run("accounts to choose for", func(ctx context.Context) {
		if err := tellAccountsUnplacedOnce(ctx, app); err != nil {
			app.Logger().Warn("leafen: the administrators couldn't be told of the accounts to choose for; the next start looks again", "error", err)
		}
	})
}

func tellAccountsUnplacedOnce(ctx context.Context, app core.App) error {
	told := int64(0)
	if err := app.DB().NewQuery(`SELECT [[belongings_told_at]] FROM {{leafen_server_settings}} WHERE [[id]] = 'default'`).Row(&told); err != nil {
		return err
	}
	if told != 0 || !outsidersMatter(ctx) {
		return nil
	}
	unplaced, known, err := accountsUnplaced(ctx, app)
	if err != nil {
		return err
	}
	if !known {
		return errors.New("a service can't say yet how the accounts stand in it")
	}
	return noteAccountsUnplaced(ctx, app, len(unplaced))
}

func noteAccountsUnplaced(ctx context.Context, app core.App, count int) error {
	now := time.Now().UTC().UnixMilli()
	return app.RunInTransaction(func(txApp core.App) error {
		if _, err := txApp.DB().NewQuery(`UPDATE {{leafen_server_settings}} SET [[belongings_told_at]] = {:now} WHERE [[id]] = 'default'`).
			Bind(dbx.Params{"now": now}).Execute(); err != nil || count == 0 {
			return err
		}
		administrators, err := serverAdministrators(txApp)
		if err != nil {
			return err
		}
		about := strconv.FormatInt(now, 10)
		projections := []productNotificationProjection{}
		for _, administrator := range administrators {
			inbox, err := personNoticeInbox(txApp, administrator, "")
			if err != nil {
				return err
			}
			// Not Personal: a line of the inbox that no mail or push goes on from (personInboxTells).
			projections = append(projections, productNotificationProjection{
				ID: appNoticeID("accounts-unplaced", about, administrator), EventID: appNoticeID("accounts-unplaced-event", about),
				WorkspaceID: inbox, UserID: administrator, ActivityKey: accountsUnplacedActivityPrefix + about, Kind: "system",
				PageID: agentNoticePagePrefix + "accounts-unplaced", Title: strconv.Itoa(count),
				Target: "/server/users?part=belongings", OccurredAt: now,
			})
		}
		if len(projections) == 0 {
			return nil
		}
		_, err = upsertProductNotifications(ctx, txApp, projections, now)
		return err
	})
}
