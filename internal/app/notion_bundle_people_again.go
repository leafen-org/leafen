package app

import (
	"maps"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// notionBundlePeopleWindow is how many staged sources one read takes.
const notionBundlePeopleWindow = 500

// keepNotionBundlePeopleAgain adds to a migration's people those a bundle
// brought again names and its scan never read: the scan is the first run's, so
// someone a newer file names for the first time, or an earlier Leafen wasn't
// told of (notion_bundle_block_settings.go), came by an ID with no name, and the
// report said nothing of them. The place the bundle stands in knows their name.
func keepNotionBundlePeopleAgain(app core.App, job storedJob, payload notionImportJobPayload) error {
	if payload.MigrationRerunSince <= 0 || payload.MigrationID == "" {
		return nil
	}
	stored, err := loadNotionMigration(app, job.Owner, job.WorkspaceID, payload.MigrationID)
	if err != nil {
		return err
	}
	store := notionMigrationScanOf(app, stored)
	if !store.bundle {
		return nil
	}
	named, after := map[string]bool{}, int64(-1)
	for {
		rows := []struct {
			Sequence int64  `db:"sequence"`
			Text     string `db:"text"`
		}{}
		if err := app.DB().NewQuery(`
			SELECT [[sequence]], [[text]] FROM {{leafen_notion_import_sources}}
			WHERE [[job_id]]={:jobId} AND [[sequence]]>{:after} AND ` + importedPeopleMarkedSQL("[[text]]") + `
			ORDER BY [[sequence]] LIMIT {:limit}
		`).Bind(dbx.Params{"jobId": job.ID, "after": after, "limit": notionBundlePeopleWindow}).All(&rows); err != nil {
			return err
		}
		for _, row := range rows {
			after = row.Sequence
			for _, id := range importedPersonID.FindAllString(row.Text, -1) {
				named[id] = true
			}
		}
		if len(rows) < notionBundlePeopleWindow {
			break
		}
	}
	unknown := []string{}
	for _, id := range slices.Sorted(maps.Keys(named)) {
		person, keeps := notionMigrationKeptPersonID(id)
		if !keeps {
			continue
		}
		if _, known, err := store.find(notionMigrationItemPerson, person); err != nil {
			return err
		} else if !known {
			unknown = append(unknown, id)
		}
	}
	if len(unknown) == 0 {
		return nil
	}
	place := ""
	if _, err := queryRow(app.DB().NewQuery(`SELECT [[staging_workspace_id]] FROM {{leafen_bundle_import_sources}} WHERE [[connection_id]]={:connection}`).
		Bind(dbx.Params{"connection": stored.ConnectionID}), &place); err != nil {
		return err
	}
	people, err := keptImportedPeople(app, place, unknown)
	if err != nil {
		return err
	}
	for _, person := range people {
		if id, keeps := notionMigrationKeptPersonID(person.ID); keeps {
			if err := store.addKeptPerson(notionMigrationPerson{
				ID: id, Name: person.Name, Email: person.Email, Type: person.Kind, NoEmail: notionMigrationNoEmailNotion,
			}); err != nil {
				return err
			}
		}
	}
	return nil
}
