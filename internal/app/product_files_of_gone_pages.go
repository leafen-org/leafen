package app

import (
	"context"
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A page's files stay on the disk while the page can still be brought back: in
// the trash, and in the thirty days after it is deleted for good
// (page_deletion_hold.go). They read as any page's: the file list said of one
// that it is on a page and goes as that page is deleted, to someone who had
// deleted it, and what files take said nothing of how much of it is such
// files. The list says when they go, and the usage how much they are.

// filesOfGonePages are the files, of one workspace or of an organization's,
// that only pages in the trash or deleted for good show: how many, and what
// they take.
type filesOfGonePages struct {
	Files int   `db:"files"`
	Bytes int64 `db:"bytes"`
}

// fileOfGonePages is one of them: whether each of its pages was deleted for
// good, and then when the last of them is erased, 0 as it is under way.
type fileOfGonePages struct {
	ID      string `db:"id"`
	Deleted bool   `db:"deleted"`
	GoesAt  int64  `db:"goes_at"`
}

// goneFilesSQL reads them, a line each, of the workspace {:workspace}; narrow is a
// condition on [[file]]. A page is gone itself, with the page above it, or as
// an item of a database that is, or that is on such a page; a file that
// anything else shows or holds isn't one of them.
func goneFilesSQL(narrow string) string {
	shown := productFileReferenceShownPageSQL("[[elsewhere]]")
	return `WITH RECURSIVE [[gone]] ([[id]], [[deleted]], [[goes_at]]) AS (
			SELECT [[page]].[[id]], 1, COALESCE(
				(SELECT [[kept]].[[purge_at]] FROM {{leafen_page_deletion_holds}} AS [[kept]] WHERE [[kept]].[[page_id]] = [[page]].[[id]]),
				(SELECT [[kept]].[[purge_at]] FROM {{leafen_database_row_trash}} AS [[with_row]]
					JOIN {{leafen_page_deletion_holds}} AS [[kept]] ON [[kept]].[[page_id]] = [[with_row]].[[root_row_id]]
					WHERE [[with_row]].[[row_id]] = [[page]].[[id]]), 0)
			FROM {{leafen_pages}} AS [[page]] WHERE [[page]].[[workspace]] = {:workspace} AND [[page]].[[deletion_job_id]] != ''
			UNION SELECT [[page]].[[id]], 0, 0 FROM {{leafen_pages}} AS [[page]]
				WHERE [[page]].[[workspace]] = {:workspace} AND [[page]].[[in_trash]] = 1 AND [[page]].[[deletion_job_id]] = ''
			UNION SELECT [[trashed_row]].[[row_id]], 0, 0 FROM {{leafen_database_row_trash}} AS [[trashed_row]]
				JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[id]] = [[trashed_row]].[[row_id]] AND [[page]].[[deletion_job_id]] = ''
				WHERE [[trashed_row]].[[workspace_id]] = {:workspace}
			UNION SELECT [[item]].[[id]], [[held_database]].[[page_id]] IS NOT NULL, COALESCE([[held_database]].[[purge_at]], 0)
				FROM {{leafen_data_sources}} AS [[source]]
				LEFT JOIN {{leafen_deleted_databases}} AS [[database]] ON [[database]].[[workspace_id]] = {:workspace}
					AND instr([[database]].[[data_source_ids]], '"' || [[source]].[[id]] || '"') > 0
				LEFT JOIN {{leafen_page_deletion_holds}} AS [[held_database]] ON [[held_database]].[[page_id]] = [[database]].[[block_id]]
				CROSS JOIN {{leafen_database_rows}} AS [[item]] ON [[item]].[[page_id]] = [[source]].[[page_id]]
					AND [[item]].[[data_source_id]] = [[source]].[[id]]
				WHERE [[source]].[[workspace_id]] = {:workspace} AND ` + dataSourceInTrashSQL("[[source]].[[id]]") + `
			UNION SELECT [[child]].[[id]], [[gone]].[[deleted]], [[gone]].[[goes_at]] FROM [[gone]]
				CROSS JOIN {{leafen_pages}} AS [[child]] ON [[child]].[[workspace]] = {:workspace} AND [[child]].[[parent_id]] = [[gone]].[[id]]
			UNION SELECT [[item]].[[id]], [[gone]].[[deleted]], [[gone]].[[goes_at]] FROM [[gone]]
				CROSS JOIN {{leafen_database_rows}} AS [[item]] ON [[item]].[[page_id]] = [[gone]].[[id]]
		), [[gone_page]] AS MATERIALIZED (
			SELECT [[id]], MAX([[deleted]]) AS [[deleted]], MAX([[goes_at]]) AS [[goes_at]] FROM [[gone]] GROUP BY [[id]]
		), [[shown]] AS MATERIALIZED (
			SELECT [[reference]].[[file_id]], [[gone_page]].[[deleted]], [[gone_page]].[[goes_at]] FROM [[gone_page]]
				CROSS JOIN {{leafen_file_references}} AS [[reference]] ON [[reference]].[[page_id]] = [[gone_page]].[[id]]
			UNION ALL SELECT [[reference]].[[file_id]], [[gone_page]].[[deleted]], [[gone_page]].[[goes_at]] FROM [[gone_page]]
				CROSS JOIN {{leafen_database_rows}} AS [[item]] ON [[item]].[[id]] = [[gone_page]].[[id]]
				CROSS JOIN {{leafen_file_references}} AS [[reference]] ON [[reference]].[[workspace_id]] = {:workspace}
					AND [[reference]].[[page_id]] = [[item]].[[page_id]] AND [[reference]].[[owner_kind]] IN ('` + productFileReferenceOwnerRow + `', '` +
		productFileReferenceOwnerDatabaseRowPageIcon + `') AND [[reference]].[[owner_id]] = [[item]].[[id]]
		)
		SELECT [[file]].[[id]], [[file]].[[size]], MIN([[shown]].[[deleted]]) AS [[deleted]], MAX([[shown]].[[goes_at]]) AS [[goes_at]]
		FROM [[shown]] CROSS JOIN {{leafen_files}} AS [[file]] ON [[file]].[[id]] = [[shown]].[[file_id]]
		WHERE [[file]].[[workspace]] = {:workspace} AND [[file]].[[authority_state]] = '` + fileAuthorityWorkspace + `' AND [[file]].[[created_by]] != ''` + narrow + `
			AND NOT EXISTS (SELECT 1 FROM {{leafen_file_references}} AS [[elsewhere]]
				WHERE [[elsewhere]].[[file_id]] = [[file]].[[id]] AND ` + shown + ` NOT IN (SELECT [[id]] FROM [[gone_page]]))
			AND NOT EXISTS (SELECT 1 FROM {{leafen_custom_emojis}} AS [[emoji]] WHERE [[emoji]].[[file_id]] = [[file]].[[id]])
			AND NOT ` + fileHeldWithoutReferenceSQL("{:workspace}", "[[file]].[[id]]") + `
		GROUP BY [[file]].[[id]]`
}

// loadReportedFilesOfGonePages counts them in the workspace the report is of,
// or in each of its organization's.
func loadReportedFilesOfGonePages(ctx context.Context, app core.App, report fileUsageReportJob) (filesOfGonePages, error) {
	all, workspaceIDs := filesOfGonePages{}, []string{report.WorkspaceID}
	if report.ReportType == fileUsageReportTypeOrganization {
		workspaceIDs = nil
		if err := app.DB().NewQuery(`SELECT [[id]] FROM {{leafen_workspaces}} WHERE [[organization]] = {:organization}`).
			WithContext(ctx).Bind(dbx.Params{"organization": report.OrganizationID}).Column(&workspaceIDs); err != nil {
			return filesOfGonePages{}, err
		}
	}
	for _, workspaceID := range workspaceIDs {
		one := filesOfGonePages{}
		if err := app.DB().NewQuery(`SELECT COUNT(*) AS [[files]], COALESCE(SUM([[size]]), 0) AS [[bytes]] FROM (` + goneFilesSQL("") + `)`).
			WithContext(ctx).Bind(dbx.Params{"workspace": workspaceID}).One(&one); err != nil {
			return filesOfGonePages{}, err
		}
		all.Files, all.Bytes = all.Files+one.Files, all.Bytes+one.Bytes
	}
	return all, nil
}

// goneFilesAmong are those of a workspace's files that only gone pages show.
func goneFilesAmong(app core.App, workspaceID string, fileIDs []string) (map[string]fileOfGonePages, error) {
	encoded, err := json.Marshal(fileIDs)
	if err != nil {
		return nil, err
	}
	files := []fileOfGonePages{}
	if err := app.DB().NewQuery(goneFilesSQL(` AND [[file]].[[id]] IN (SELECT [[value]] FROM json_each({:files}))`)).
		Bind(dbx.Params{"workspace": workspaceID, "files": string(encoded)}).All(&files); err != nil {
		return nil, err
	}
	gone := make(map[string]fileOfGonePages, len(files))
	for _, file := range files {
		gone[file.ID] = file
	}
	return gone, nil
}
