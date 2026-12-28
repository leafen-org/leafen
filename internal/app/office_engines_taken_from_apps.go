package app

import (
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The office's editors were once two page plugins — the Office Editor, with
// Word, Excel and PowerPoint's engines, and Hangul Documents, with Hangul's
// — which Leafen installed at first and an administrator could install,
// remove or keep from an organization. They are the office's own now,
// carried by it and never installed (leafen-drive/drive engine_packages.go), so
// on a server that had either the office takes the install's place, once:
// its line of the server's apps goes, with what the server kept of the app
// as an app — who it was given to, who agreed to it, its usage — and the
// office opens the same files for everyone it is open to. Nothing anyone
// made goes: the files people opened and saved stay where they were, a
// page's history still names the app a save came through, and its places on
// the server — each organization's workspace of it, which these apps kept
// nothing in, and its package — stay as they were, out of sight as they
// were. The app's history says the office took it ("taken"). An install
// already removed or in the trash goes the same way: whichever it was, the
// office has the editors from here on.

// officeEngineAppIDs are the two apps the office took the place of.
var officeEngineAppIDs = []any{"app.leafen.officeeditor", "app.leafen.hwpviewer"}

func letOfficeTakeItsEngineApps(app core.App) error {
	apps := dbx.HashExp{"app_id": officeEngineAppIDs}
	if _, err := app.DB().NewQuery(`INSERT INTO {{leafen_app_audit_events}}
		([[install_id]], [[app_id]], [[action]], [[actor_id]], [[detail_json]], [[created]])
		SELECT [[id]], [[app_id]], 'taken', '', '{"by":"office"}', {:now} FROM {{leafen_app_installs}}
		WHERE [[app_id]] IN ({:office}, {:hangul})`).Bind(dbx.Params{
		"now": time.Now().UnixMilli(), "office": officeEngineAppIDs[0], "hangul": officeEngineAppIDs[1],
	}).Execute(); err != nil {
		return err
	}
	// What refers to the install goes with it (each such table's ON DELETE CASCADE).
	if _, err := app.DB().Delete(appInstallsTable, apps).Execute(); err != nil {
		return err
	}
	return validateOfficeTookItsEngineApps(app)
}

// validateOfficeTookItsEngineApps is its check: no install of either app is
// left.
func validateOfficeTookItsEngineApps(app core.App) error {
	left := 0
	if err := app.DB().Select("COUNT(*)").From(appInstallsTable).Where(dbx.HashExp{"app_id": officeEngineAppIDs}).Row(&left); err != nil {
		return err
	}
	if left > 0 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid + ": an install of the office's editors is left among the apps")
	}
	return nil
}
