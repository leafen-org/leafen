package app

import (
	"context"
	"encoding/json"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A row taken off the connection by itself is left out of its data source's
// query with nothing in its place, the answer saying there is no more (seen
// 2026-12-30): a table of three came as one of two, and the move said nothing.
// What still names such a row is a relation, which keeps the IDs of all it
// relates. So once a move has staged all it takes, each row a relation names
// in a data source it brought that didn't come with it is asked for, and one
// Notion won't give is reported on the page its database is on. The report
// has no name for it, as Notion gives none.
//
// A row nothing relates to can't be told: the guide and the import's first
// screen say so before the move.

// notionImportRowAsks is how many such rows a turn asks Notion for.
const notionImportRowAsks = 20

// notionImportRowSweep is where the job's look at related rows is: the last
// it asked for, in the order of their IDs.
type notionImportRowSweep struct {
	RowCursor string `json:"rowCursor,omitempty"`
	RowsSwept bool   `json:"rowsSwept,omitzero"`
}

// sweepNotionImportRelatedRows asks for a window of the related rows the job
// has nothing of. One Notion gives is another matter: in its trash, left out
// by the plan, or made since its data source was read.
func (r *durableJobRunner) sweepNotionImportRelatedRows(
	ctx context.Context, job storedJob, payload notionImportJobPayload, client notionProviderClient,
) error {
	payload.RowsSwept = true
	// What another tool's bundle holds is all there is of it.
	if payload.MigrationID != "" && moveSourceTool(r.app, payload.MigrationID) != "" {
		return r.commitNotionDiscovery(job, payload, nil)
	}
	brought, err := notionImportRelationsWithin(r.app, job.ID)
	if err != nil {
		return err
	}
	if len(brought) == 0 {
		return r.commitNotionDiscovery(job, payload, nil)
	}
	related, err := notionImportRelatedRowsMissing(r.app, job.ID, payload.MigrationID, payload.RowCursor, brought)
	if err != nil {
		return err
	}
	runPlan, err := loadNotionMigrationRunPlan(r.app, job.Owner, payload)
	if err != nil {
		return err
	}
	sources := []stagedNotionSource{}
	for _, row := range related {
		payload.RowCursor = row.ID
		if runPlan.skips(row.ID) {
			continue
		}
		_, err := client.page(ctx, row.ID)
		if err == nil {
			continue
		}
		if !notionProviderRefused(err) {
			return err
		}
		sources = append(sources, stagedNotionSource{
			SourceID: row.ID + "#" + notionImportIssueRowNotGiven, Kind: "issue",
			ParentSourceID: brought[row.Property], ParentKind: notionImportPropertyIssueParentKind, Text: notionImportIssueRowNotGiven,
		})
	}
	payload.RowsSwept = len(related) < notionImportRowAsks
	return r.commitNotionDiscovery(job, payload, sources)
}

// notionImportRelationsWithin are the job's relation properties whose data
// source it brought too, each with that one's staged key.
func notionImportRelationsWithin(app core.App, jobID string) (map[string]string, error) {
	stored := []struct {
		SourceID string `db:"source_id"`
		Text     string `db:"text"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[source_id]], [[text]] FROM {{leafen_notion_import_sources}}
		WHERE [[job_id]]={:jobId} AND [[kind]]='property' AND instr([[text]], '"relationDatabaseId"')>0
	`).Bind(dbx.Params{"jobId": jobID}).All(&stored); err != nil || len(stored) == 0 {
		return nil, err
	}
	keys := []string{}
	if err := app.DB().NewQuery(`
		SELECT [[source_id]] FROM {{leafen_notion_import_sources}} WHERE [[job_id]]={:jobId} AND [[kind]]='database'
	`).Bind(dbx.Params{"jobId": jobID}).Column(&keys); err != nil {
		return nil, err
	}
	staged, several := map[string]bool{}, map[string]bool{}
	for _, key := range keys {
		staged[key] = true
		if databaseID, _, other := strings.Cut(key, notionImportDataSourceKeyMarker); other {
			several[databaseID] = true
		}
	}
	within := map[string]string{}
	for _, property := range stored {
		plan := notionDatabasePropertyPlan{}
		if json.Unmarshal([]byte(property.Text), &plan) != nil || plan.Type != graphValueTypeRelation || plan.Link == nil {
			continue
		}
		// The data source it relates to, as linking it finds it (relationTarget).
		link := *plan.Link
		if key := notionImportDataSourceKey(link.RelationDatabaseID, link.RelationDataSourceID); link.RelationDataSourceID != "" && staged[key] {
			within[property.SourceID] = key
		} else if staged[link.RelationDatabaseID] && (link.RelationDataSourceID == "" || !several[link.RelationDatabaseID]) {
			within[property.SourceID] = link.RelationDatabaseID
		}
	}
	return within, nil
}

// notionImportRelatedRow is a row a relation names, by one such property.
type notionImportRelatedRow struct {
	ID       string `db:"id"`
	Property string `db:"property"`
}

// notionImportRelatedRowsMissing are the next rows after one, by their IDs,
// that the job's relations name in what it brought and that neither it staged
// nor an earlier run moved: such a run's own is told as moved before
// (notion_migration_not_given_lines.go).
func notionImportRelatedRowsMissing(
	app core.App, jobID, migrationID, after string, relations map[string]string,
) ([]notionImportRelatedRow, error) {
	encoded, err := json.Marshal(relations)
	if err != nil {
		return nil, err
	}
	missing := []notionImportRelatedRow{}
	// "$" follows "#", which ends the ID of a reported one.
	err = app.DB().NewQuery(`
		WITH [[related]] AS (
			SELECT [[one]].[[value]] AS [[id]], MIN([[cell]].[[key]]) AS [[property]]
			FROM {{leafen_notion_import_sources}} AS [[row]]
			JOIN json_each([[row]].[[text]]) AS [[cell]]
			JOIN json_each({:relations}) AS [[relation]] ON [[relation]].[[key]]=[[cell]].[[key]]
			JOIN json_each(CASE WHEN json_type([[cell]].[[value]], '$.value')='array' THEN json_extract([[cell]].[[value]], '$.value') ELSE '[]' END) AS [[one]]
			WHERE [[row]].[[job_id]]={:jobId} AND [[row]].[[kind]]='row' AND instr([[row]].[[text]], {:relationType})>0
				AND [[one]].[[value]]>{:after}
			GROUP BY 1
		)
		SELECT [[id]], [[property]] FROM [[related]]
		WHERE NOT EXISTS(SELECT 1 FROM {{leafen_notion_import_sources}} AS [[had]] WHERE [[had]].[[job_id]]={:jobId} AND [[had]].[[source_id]]=[[related]].[[id]])
			AND NOT EXISTS(SELECT 1 FROM {{leafen_notion_import_sources}} AS [[had]] WHERE [[had]].[[job_id]]={:jobId}
				AND [[had]].[[source_id]]>=[[related]].[[id]] || '#' AND [[had]].[[source_id]]<[[related]].[[id]] || '$')
			AND NOT EXISTS(SELECT 1 FROM {{leafen_notion_migration_ledger}} AS [[had]]
				WHERE [[had]].[[migration_id]]={:migrationId} AND [[had]].[[source_id]]=[[related]].[[id]])
		ORDER BY [[id]] LIMIT {:limit}
	`).Bind(dbx.Params{
		"jobId": jobID, "migrationId": migrationID, "after": after, "relations": string(encoded), "limit": notionImportRowAsks,
		"relationType": `"type":"` + graphValueTypeRelation + `"`,
	}).All(&missing)
	return missing, err
}
