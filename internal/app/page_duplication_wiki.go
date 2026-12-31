package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A wiki duplicated with the page holding it is a wiki again, its pages where
// they sat in the original. The copy's
// database is copied as any database is, by its data source, properties and
// rows (page_duplication_databases.go), which carry no word of a wiki: the
// copy's data source was an ordinary one, its page no wiki, and its pages,
// which sit under one another by their rows, showed under nothing.

// nameDuplicatedVerificationPairs has the copies of data sources that name a
// Verification and its Owner name the copies of those, once a copy's properties
// are in: unnamed, a page verified in the copy was verified in its cell alone.
// One in Deleted properties isn't copied, and is named by nothing.
func nameDuplicatedVerificationPairs(app core.App, jobID, targetPageID string) error {
	_, err := app.DB().NewQuery(`
		UPDATE {{leafen_data_sources}}
		SET [[wiki_verification_property_id]] = [[pair]].[[verification]], [[wiki_owner_property_id]] = [[pair]].[[owner]]
		FROM (
			SELECT [[copied]].[[target_id]] AS [[id]], [[verification]].[[target_id]] AS [[verification]],
				COALESCE([[owner]].[[target_id]], '') AS [[owner]]
			FROM {{leafen_page_duplication_identity_map}} AS [[copied]]
			JOIN {{leafen_data_sources}} AS [[original]] ON [[original]].[[id]] = [[copied]].[[source_id]]
				AND [[original]].[[wiki_verification_property_id]] != ''
			JOIN {{leafen_page_duplication_identity_map}} AS [[verification]] ON [[verification]].[[job_id]] = [[copied]].[[job_id]]
				AND [[verification]].[[kind]] = 'property' AND [[verification]].[[source_id]] = [[original]].[[wiki_verification_property_id]]
			LEFT JOIN {{leafen_page_duplication_identity_map}} AS [[owner]] ON [[owner]].[[job_id]] = [[copied]].[[job_id]]
				AND [[owner]].[[kind]] = 'property' AND [[owner]].[[source_id]] = [[original]].[[wiki_owner_property_id]]
			WHERE [[copied]].[[job_id]] = {:jobId} AND [[copied]].[[kind]] = 'data_source'
		) AS [[pair]]
		WHERE {{leafen_data_sources}}.[[id]] = [[pair]].[[id]] AND {{leafen_data_sources}}.[[page_id]] = {:pageId}
	`).Bind(dbx.Params{"jobId": jobID, "pageId": targetPageID}).Execute()
	return err
}

// publishDuplicatedWikis marks, as the copy ends, each data source the copy
// made of a wiki's a wiki's, its Owner and Verification properties the copies
// of the original's, and the page holding it a wiki at a new revision, as a
// wiki made by an import is made one (publishWorkspaceArchiveWikis).
func publishDuplicatedWikis(app core.App, job storedPageDuplicationJob) error {
	copies := []struct {
		TargetID     string `db:"target_id"`
		TargetPageID string `db:"target_page_id"`
		Owner        string `db:"owner"`
		Verification string `db:"verification"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[copied]].[[target_id]], [[copied]].[[target_page_id]],
			COALESCE([[owner]].[[target_id]], '') AS [[owner]], COALESCE([[verification]].[[target_id]], '') AS [[verification]]
		FROM {{leafen_page_duplication_identity_map}} AS [[copied]]
		JOIN {{leafen_data_sources}} AS [[original]] ON [[original]].[[id]] = [[copied]].[[source_id]] AND [[original]].[[wiki]] = 1
		LEFT JOIN {{leafen_page_duplication_identity_map}} AS [[owner]] ON [[owner]].[[job_id]] = [[copied]].[[job_id]]
			AND [[owner]].[[kind]] = 'property' AND [[owner]].[[source_id]] = [[original]].[[wiki_owner_property_id]]
		LEFT JOIN {{leafen_page_duplication_identity_map}} AS [[verification]] ON [[verification]].[[job_id]] = [[copied]].[[job_id]]
			AND [[verification]].[[kind]] = 'property' AND [[verification]].[[source_id]] = [[original]].[[wiki_verification_property_id]]
		WHERE [[copied]].[[job_id]] = {:jobId} AND [[copied]].[[kind]] = 'data_source'
		ORDER BY [[copied]].[[target_id]]
	`).Bind(dbx.Params{"jobId": job.ID}).All(&copies); err != nil {
		return err
	}
	for _, copied := range copies {
		if _, err := app.DB().NewQuery(`
			UPDATE {{leafen_data_sources}}
			SET [[wiki]] = 1, [[wiki_owner_property_id]] = {:owner}, [[wiki_verification_property_id]] = {:verification}
			WHERE [[id]] = {:id} AND [[page_id]] = {:pageId}
		`).Bind(dbx.Params{
			"id": copied.TargetID, "pageId": copied.TargetPageID, "owner": copied.Owner, "verification": copied.Verification,
		}).Execute(); err != nil {
			return err
		}
		if _, err := app.DB().NewQuery(`
			UPDATE {{leafen_pages}}
			SET [[is_wiki]] = 1, [[wiki_revision]] = [[wiki_revision]] + 1, [[wiki_generation]] = [[wiki_revision]] + 1
			WHERE [[id]] = {:id} AND [[is_wiki]] = 0
		`).Bind(dbx.Params{"id": copied.TargetPageID}).Execute(); err != nil {
			return err
		}
	}
	return nil
}
