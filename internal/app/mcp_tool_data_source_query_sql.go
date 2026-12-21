package app

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// queryMCPDataSourceSQL runs a SQL query over the data sources it names: its
// snapshot taken step by step, then its results a window at a time.
func queryMCPDataSourceSQL(
	ctx context.Context,
	app core.App,
	input notionMCPQueryDataSourcesData,
) (*mcp.CallToolResult, notionMCPQueryDataSourcesOutput, error) {
	authority, err := mcpAuthorityFromContext(ctx)
	if err != nil {
		return nil, notionMCPQueryDataSourcesOutput{}, err
	}
	// A data source the public API names reads as the tools name it, in
	// data_source_urls and the query alike.
	input.sourceNames = mcpSQLSourceNames(app, input.DataSourceURLs)
	plan, err := compileDatabaseSQLQueryPlan(input)
	if err != nil {
		return nil, notionMCPQueryDataSourcesOutput{}, mcpSQLQueryInvalid(err)
	}
	from := 0
	if cursor := strings.TrimSpace(input.StartCursor); cursor != "" {
		if from, err = strconv.Atoi(cursor); err != nil || from <= 0 {
			return nil, notionMCPQueryDataSourcesOutput{}, mcpInvalid("start_cursor is the next_cursor this query gave")
		}
	}
	output := notionMCPQueryDataSourcesOutput{Results: []any{}, HasMore: true, Warnings: databaseSQLUnreadWarnings(plan)}
	for _, address := range plan.DataSourceURLs {
		output.DataSourceIDs = append(output.DataSourceIDs, strings.TrimPrefix(address, mcpDataSourceURLPrefix))
	}
	state := databaseSQLQueryStateCapturing
	// A ready query's results, a window at a time from the cursor on.
	readResults := func(txApp core.App, job storedDatabaseSQLQueryJob) error {
		results, next, err := loadDatabaseSQLQueryResults(txApp, job.ID, from)
		if err != nil {
			return err
		}
		output.Results, state, output.HasMore = results, job.State, next > 0
		if next > 0 {
			output.NextCursor = strconv.Itoa(next)
		}
		return nil
	}
	authorized := databaseSQLAuthorizedPlan{}
	job := storedDatabaseSQLQueryJob{}
	semanticCode, refused := "", error(errDatabaseSQLQueryInvalid)
	// The pages the query names by address, read once its rows are all taken
	// and between its steps: a step holds the database's one writer.
	addresses, readAddresses := databaseSQLPageAddressReading{}, false
	namesPages := databaseSQLNamesPages(plan)
	// One step of the query's durable snapshot, its own transaction. The call
	// goes on stepping for a while, so a query of small sources answers at
	// once as Notion's does and only a long one says to call again.
	step := func(txApp core.App) error {
		var err error
		authorized, err = authorizeDatabaseSQLQueryPlanTransaction(txApp, authority, plan)
		if err != nil {
			return err
		}
		job, err = admitDatabaseSQLQueryJob(txApp, authorized, authority.PrincipalID, strings.TrimSpace(input.StartCursor) == "")
		if err != nil {
			return err
		}
		sources, err := loadDatabaseSQLQuerySources(txApp, job.ID)
		if err != nil {
			return err
		}
		if err := validateDatabaseSQLQueryJobSources(job, sources, authorized); err != nil {
			return err
		}
		if job.State == databaseSQLQueryStateFailed {
			semanticCode = job.FailureCode
			return nil
		}
		if job.State == databaseSQLQueryStateReady {
			return readResults(txApp, job)
		}
		if job.State != databaseSQLQueryStateCapturing || job.CancelRequested ||
			job.SourceOrdinal < 0 || job.SourceOrdinal > len(sources) {
			return databaseSQLQueryInvalid()
		}
		if job.SourceOrdinal < len(sources) {
			job, err = advanceDatabaseSQLSourceCapture(txApp, authority, job, sources[job.SourceOrdinal])
			if err != nil {
				if errors.Is(err, errDatabaseSQLQueryResourceLimit) {
					semanticCode = errorCodeDatabaseSQLQueryResourceLimit
					return failDatabaseSQLQueryJob(txApp, job.ID, semanticCode)
				}
				return err
			}
			output.markPending(mcpSQLQueryPendingAction(job, sources))
			return nil
		}
		run := authorized
		if namesPages {
			if readAddresses = addresses.jobID != job.ID; readAddresses {
				output.markPending(mcpSQLQueryPendingAction(job, sources))
				return nil
			}
			run.Plan = addresses.plan
		}
		job, err = executeDatabaseSQLQuery(ctx, txApp, job, run, sources)
		if err == nil {
			job, err = keepDatabaseSQLQueryWarnings(txApp, job, addresses.warnings)
		}
		if err != nil {
			if errors.Is(err, errDatabaseSQLQueryResourceLimit) {
				semanticCode = errorCodeDatabaseSQLQueryResourceLimit
			} else if errors.Is(err, errDatabaseSQLQueryInvalid) {
				semanticCode, refused = errorCodeDatabaseSQLQueryInvalid, err
			} else {
				return err
			}
			return failDatabaseSQLQueryJob(txApp, job.ID, semanticCode)
		}
		return readResults(txApp, job)
	}
	for started := time.Now(); ; {
		output.clearPending()
		readAddresses = false
		err = runDatabaseSQLQueryStep(app, step)
		if err == nil && readAddresses {
			addresses, err = readDatabaseSQLPageAddresses(ctx, app, authority, job.ID, authorized)
			if errors.Is(err, errDatabaseSQLQueryResourceLimit) {
				semanticCode = errorCodeDatabaseSQLQueryResourceLimit
				err = runDatabaseSQLQueryStep(app, func(txApp core.App) error { return failDatabaseSQLQueryJob(txApp, job.ID, semanticCode) })
			}
		}
		if err != nil || semanticCode != "" || state != databaseSQLQueryStateCapturing ||
			ctx.Err() != nil || time.Since(started) >= mcpDataSourceSQLCallBudget {
			break
		}
	}
	if ctx.Err() != nil {
		_ = cancelDatabaseSQLQueryJob(
			app, authority.PrincipalID, authorized.WorkspaceID, authorized.CanonicalHash,
		)
		return nil, notionMCPQueryDataSourcesOutput{}, ctx.Err()
	}
	if err != nil {
		return nil, notionMCPQueryDataSourcesOutput{}, notionImportFillingRefusal(ctx, app, databaseSQLAuthorizedPlanError(err), output.DataSourceIDs...)
	}
	if semanticCode == errorCodeDatabaseSQLQueryInvalid {
		// Why it didn't run; the same query asked again runs again to say so.
		return nil, notionMCPQueryDataSourcesOutput{}, mcpSQLQueryInvalid(refused)
	}
	if semanticCode == errorCodeDatabaseSQLQueryResourceLimit {
		return nil, notionMCPQueryDataSourcesOutput{}, mcpRefusalInJSON(http.StatusBadRequest, databaseSQLResourceLimitRefusal())
	}
	if state == databaseSQLQueryStateReady {
		recordDatabaseSQLReads(ctx, app, authority, job, from)
	}
	return nil, mcpQueryPublicDataSourceIDs(app, withMCPQueryNotices(app, withDatabaseSQLPageAddressWarnings(job, authorized, output, from), output.DataSourceIDs...)), nil
}
