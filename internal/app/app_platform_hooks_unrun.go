//go:build !leafen_noapps

package app

import (
	"context"
	"errors"
	"strconv"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// How long the calls an app took are kept, and what becomes of the outside
// ones it never ran. A stopped app's wait for it to run again, as the app
// platform's do (internal/platform hook_runs.go); once it has been stopped a
// week since the last one came they go, and the administrators are told how
// many — first, so that the calls stay while the notice can't be put. A
// removed app's go without a word: its removal said so.

// pruneAppHookEvents keeps a week of deliveries. An outside call still
// waiting isn't cleared by its age alone, for its caller was told it was
// taken: it runs once its app does (letGoUnrunAppHooks).
func pruneAppHookEvents(app core.App, now time.Time) error {
	week := now.Add(-appHookKeepDays * 24 * time.Hour).UnixMilli()
	return errors.Join(retireLogRows(context.Background(), app, retiredLog{Table: appHookEventsTable, Time: "received_at", Before: week,
		Picked: func(alias string) string {
			return "(" + alias + ".[[status]] <> 'waiting' OR " + alias + ".[[kind]] <> 'hook')"
		}}), letGoUnrunAppHooks(app, week))
}

// letGoUnrunAppHooks lets go of the calls waiting for each app that doesn't
// run and took its last one before the time given.
func letGoUnrunAppHooks(app core.App, before int64) error {
	unrun := []struct {
		InstallID string `db:"install_id"`
		Calls     int    `db:"calls"`
		Last      int64  `db:"last"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[event]].[[install_id]], COUNT(*) AS [[calls]], MAX([[event]].[[received_at]]) AS [[last]]
		FROM {{leafen_app_hook_events}} [[event]] JOIN {{leafen_app_installs}} [[install]] ON [[install]].[[id]] = [[event]].[[install_id]]
		WHERE [[event]].[[status]] = 'waiting' AND [[event]].[[kind]] = 'hook'
			AND ([[install]].[[status]] <> 'active' OR [[install]].[[removed_at]] <> 0)
		GROUP BY [[event]].[[install_id]] HAVING MAX([[event]].[[received_at]]) < {:before}`).Bind(dbx.Params{"before": before}).All(&unrun); err != nil {
		return err
	}
	var failures error
	for _, each := range unrun {
		install, err := loadAppInstall(app, each.InstallID)
		if err == nil && install.RemovedAt == 0 {
			err = notifyAppAdministrators(app, install, appCallsLostActivityPrefix+each.InstallID+":"+strconv.FormatInt(each.Last, 10),
				map[string]string{"en": strconv.Itoa(each.Calls)})
		}
		if err == nil {
			_, err = app.DB().NewQuery(`DELETE FROM {{leafen_app_hook_events}} WHERE [[install_id]] = {:install} AND [[status]] = 'waiting'
				AND [[kind]] = 'hook' AND [[received_at]] <= {:last}`).Bind(dbx.Params{"install": each.InstallID, "last": each.Last}).Execute()
		}
		failures = errors.Join(failures, err)
	}
	return failures
}
