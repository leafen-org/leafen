package app

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/countwords"
)

// mcpRowsQueryPendingAction says how far a rows or view query's job got
// when a call's budget ran out before its rows were worked out: the rows
// looked at of the source's, and the formula or rollup being worked out on
// one, so an agent reading no results can tell it is going on.
func mcpRowsQueryPendingAction(app core.App, turn databaseQueryTurn) (string, error) {
	job := turn.Job
	params := dbx.Params{"owner": job.ContentOwnerID, "pageId": job.PageID, "dataSourceId": job.DataSourceID}
	pages, err := databasePartPagesSQL(app, params, "pageId")
	if err != nil {
		return "", err
	}
	var total int
	if err := app.DB().NewQuery(`
		SELECT COUNT(*) FROM {{leafen_database_rows}}
		WHERE [[owner]] = {:owner} AND [[page_id]] IN (` + pages + `) AND [[data_source_id]] = {:dataSourceId}
			AND ` + databaseRowNotTrashedSQL("[[id]]") + `
	`).Bind(params).Row(&total); err != nil {
		return "", err
	}
	working := ""
	if job.DependencySourceID != "" && job.DependencyPhase == databaseQueryDependencyPhaseEvaluation {
		queryContext, err := loadDatabaseQueryContext(app, job)
		if err != nil {
			return "", err
		}
		if index := job.DependencyEvaluationProperty; index >= 0 && index < len(queryContext.Properties) {
			working = fmt.Sprintf(", now working out %q on a row", queryContext.Properties[index].Name)
		}
	}
	return countwords.Sprintf(
		"Leafen is still working out this query's formulas and rollups: %d of the source's %d rows looked at so far%s. "+
			"Call notion-query-data-sources again with the same arguments to go on from there.",
		turn.Response.Scanned, total, working,
	), nil
}
