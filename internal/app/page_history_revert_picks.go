package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// pageHistoryRevertPicked is which versions a revert takes back: from is the
// first there may be, and here whether one of the page's is taken back. with
// says it of any page's version, those of the pages of its databases' rows
// among them, by who made it and when: a row the reverted versions added
// goes away only while nobody else wrote in it (page_history_revert_rows.go).
type pageHistoryRevertPicked struct {
	from       int
	here, with func(storedPageHistoryVersion) bool
}

// pageHistoryRevertPicks picks the versions a revert from target takes back:
// target's alone; with connection, every later change of its connection, to
// through when given — and when through is given for a version an app's run
// made (the run's "되돌리기" in what the app did), that run's versions alone,
// however other runs' changes on the same connection fall between. One that
// undoes a revert takes back what that revert made (page_history_revert_undo.go).
func pageHistoryRevertPicks(
	app core.App, target storedPageHistoryVersion, input pageHistoryRevertRequest, undone *pageHistoryRevertUndone,
) (pageHistoryRevertPicked, error) {
	if undone != nil {
		return undone.picks(), nil
	}
	picked := pageHistoryRevertPicked{from: target.VersionCursor}
	if !input.Connection {
		picked.here = func(version storedPageHistoryVersion) bool { return version.VersionCursor == target.VersionCursor }
		picked.with = func(version storedPageHistoryVersion) bool { return pageHistorySameWrite(target, version) }
		return picked, nil
	}
	if input.Through > 0 {
		runID, err := pageHistoryVersionAppRun(app, target.ID)
		if storageFailure(err) {
			return picked, err
		}
		if err == nil && runID != "" {
			made, err := appRunVersions(app, runID)
			if storageFailure(err) {
				return picked, err
			}
			if err == nil {
				picked.here = func(version storedPageHistoryVersion) bool { return made[version.ID] }
				picked.with = picked.here
				return picked, nil
			}
		}
	}
	picked.here = func(version storedPageHistoryVersion) bool {
		return version.ConnectionID == target.ConnectionID && (input.Through == 0 || version.CreatedAt <= input.Through)
	}
	picked.with = picked.here
	return picked, nil
}

// appRunVersions are the versions one run made, of every page, as a set.
func appRunVersions(app core.App, runID string) (map[string]bool, error) {
	ids := []string{}
	if err := app.DB().NewQuery(`SELECT [[version_id]] FROM {{leafen_app_run_versions}} WHERE [[run_id]] = {:run}`).
		Bind(dbx.Params{"run": runID}).Column(&ids); err != nil {
		return nil, err
	}
	versions := make(map[string]bool, len(ids))
	for _, id := range ids {
		versions[id] = true
	}
	return versions, nil
}
