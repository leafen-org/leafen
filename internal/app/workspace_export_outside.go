package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A page's or a database's own archive has to stand alone: a relation or a
// linked database in it that shows a database outside it couldn't be brought
// back. So its scope goes on to the pages holding those databases, whole, and
// to what those in turn lead to. Asked for with them (includeLinkedDatabases)
// the archive is made of all of it; otherwise the export ends there, saying
// which databases would come along. A task database with sprints on is always
// such a pair.

// workspaceExportOutsideDatabase is a database an archive leads to outside
// it, and the page holding it.
type workspaceExportOutsideDatabase struct {
	SourceID string `db:"source_id" json:"sourceId"`
	PageID   string `db:"page_id" json:"pageId"`
}

const (
	// workspaceExportOutsideMost bounds the databases one look finds; the
	// next finds the rest.
	workspaceExportOutsideMost = 50
	// workspaceExportOutsideSteps bounds the database pages gone up from a
	// database that stands in one, which may stand in another.
	workspaceExportOutsideSteps = 100
)

// settleWorkspaceExportOutside looks, once an archive's pages are found, for
// the databases outside it. It gives whether more pages came to be read for
// them, and ends the export where one stays outside, on a page its exporter
// doesn't open, or where it wasn't asked for with them.
func settleWorkspaceExportOutside(
	app core.App, job storedJob, payload *workspaceExportJobPayload, authorization workspaceExportScopeAuthorization,
) (more, ended bool, err error) {
	if payload.Format != workspaceExportFormatPageNativeArchive || payload.Scope.Kind == workspaceExportScopeBlockSubtree {
		return false, false, nil
	}
	linkedScope, sourceScope := workspaceExportLinkScopes(*payload)
	outside, err := workspaceExportLinksOutside(app, authorization.Workspace, job, payload.Scope.TargetID, linkedScope, sourceScope)
	if err != nil {
		return false, false, err
	}
	for _, database := range outside {
		taken, err := takeWorkspaceExportOutside(app, job, payload, authorization, database)
		if err != nil {
			return false, false, err
		}
		more = more || taken
		if !slices.Contains(payload.Outside, database) {
			payload.Outside = append(payload.Outside, database)
		}
	}
	if more || len(payload.Outside) == 0 || payload.Options.IncludeLinkedDatabases && len(outside) == 0 {
		return more, false, nil
	}
	payload.OutsideStays = len(outside) > 0
	encoded, err := json.Marshal(payload)
	if err != nil {
		return false, false, err
	}
	if _, err := app.DB().NewQuery(`UPDATE {{leafen_jobs}} SET [[payload_json]] = {:payload} WHERE [[id]] = {:id} AND [[status]] = 'queued'`).
		Bind(dbx.Params{"id": job.ID, "payload": string(encoded)}).Execute(); err != nil {
		return false, false, err
	}
	return false, true, failWorkspaceExportJob(app, job, errorCodeWorkspaceExportLinkOutside)
}

// takeWorkspaceExportOutside has an archive take the page holding a database
// it leads to, one its exporter opens, and says whether it is new to it. A
// database exported alone whose other one stands on the same page is exported
// with that page.
func takeWorkspaceExportOutside(
	app core.App, job storedJob, payload *workspaceExportJobPayload, authorization workspaceExportScopeAuthorization,
	database workspaceExportOutsideDatabase,
) (bool, error) {
	pageID, opens, err := workspaceExportOutsidePage(app, job.Owner, database)
	if err != nil || !opens {
		return false, err
	}
	params := dbx.Params{"jobId": job.ID, "pageId": pageID}
	if workspaceExportDatabaseArchive(*payload) && pageID == authorization.PageID {
		payload.Scope = workspaceExportScope{Kind: workspaceExportScopePage, TargetID: pageID}
		_, err := app.DB().NewQuery(`UPDATE {{leafen_workspace_export_scope_pages}}
			SET [[expanded]] = FALSE, [[child_created_cursor]] = '', [[child_id_cursor]] = ''
			WHERE [[job_id]] = {:jobId} AND [[page_id]] = {:pageId}`).Bind(params).Execute()
		return err == nil, err
	}
	result, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_workspace_export_scope_pages}}
			([[job_id]], [[page_id]], [[parent_id]], [[is_root]], [[expanded]], [[discovered]], [[row_page]])
		VALUES ({:jobId}, {:pageId}, '', FALSE, FALSE, 0, FALSE)
		ON CONFLICT ([[job_id]], [[page_id]]) DO NOTHING`).Bind(params).Execute()
	if err != nil {
		return false, err
	}
	taken, err := result.RowsAffected()
	return taken > 0, err
}

// workspaceExportOutsidePage is the page an archive takes for a database it
// leads to — the page holding it or, where that is a database's page, the one
// holding that database — and whether its exporter opens it.
func workspaceExportOutsidePage(app core.App, actorID string, database workspaceExportOutsideDatabase) (string, bool, error) {
	pageID := database.PageID
	for steps := 0; ; steps++ {
		holder := ""
		err := app.DB().NewQuery(`SELECT [[source]].[[page_id]] FROM {{leafen_pages}} AS [[page]]
			JOIN {{leafen_data_sources}} AS [[source]] ON [[source]].[[id]] = [[page]].[[data_source_id]]
			WHERE [[page]].[[id]] = {:pageId} AND [[page]].[[data_source_id]] != ''`).Bind(dbx.Params{"pageId": pageID}).Row(&holder)
		if errors.Is(err, sql.ErrNoRows) || err == nil && (holder == pageID || steps == workspaceExportOutsideSteps) {
			break
		}
		if err != nil {
			return "", false, err
		}
		pageID = holder
	}
	opens, err := workspaceExportOpensPage(app, actorID, pageID)
	return pageID, opens, err
}

// workspaceExportOutsideNames are the databases an export ended for says it
// leads to, by name, of those its exporter opens, and whether it can be asked
// for with all of them.
func workspaceExportOutsideNames(app core.App, job storedJob, payload workspaceExportJobPayload) ([]workspaceFilePage, bool, error) {
	if job.ErrorCode != errorCodeWorkspaceExportLinkOutside {
		return nil, false, nil
	}
	named := []workspaceFilePage{}
	for _, database := range payload.Outside {
		if _, opens, err := workspaceExportOutsidePage(app, job.Owner, database); err != nil {
			return nil, false, err
		} else if !opens {
			payload.OutsideStays = true
			continue
		}
		title, pageTitle := "", ""
		if err := app.DB().NewQuery(`SELECT [[source]].[[title]], [[page]].[[title]] FROM {{leafen_data_sources}} AS [[source]]
			JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[id]] = [[source]].[[page_id]] WHERE [[source]].[[id]] = {:id}`).
			Bind(dbx.Params{"id": database.SourceID}).Row(&title, &pageTitle); errors.Is(err, sql.ErrNoRows) {
			continue
		} else if err != nil {
			return nil, false, err
		}
		if strings.TrimSpace(title) == "" {
			title = pageTitle
		}
		named = append(named, workspaceFilePage{ID: database.PageID, Title: title})
	}
	return named, len(named) > 0 && !payload.OutsideStays, nil
}
