package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

type workspaceExportScopeAuthorization struct {
	Workspace  workspaceAuthorization
	PageID     string
	DatabaseID string
	BlockID    string
}

type storedWorkspaceExportScopePage struct {
	PageID             string `db:"page_id"`
	ChildCreatedCursor string `db:"child_created_cursor"`
	ChildIDCursor      string `db:"child_id_cursor"`
	Discovered         int    `db:"discovered"`
	Root               bool   `db:"is_root"`
}

type storedWorkspaceExportScopeBlock struct {
	BlockID             string `db:"block_id"`
	PageID              string `db:"page_id"`
	ChildPositionCursor string `db:"child_position_cursor"`
	ChildIDCursor       string `db:"child_id_cursor"`
	Discovered          int    `db:"discovered"`
}

type discoveredWorkspaceExportPage struct {
	// Above is the place, among those its step looked under, of the one it
	// was found under.
	Above   int    `db:"above"`
	ID      string `db:"id"`
	Created string `db:"created"`
	// RowPage marks a page of the page's databases, which the scope passes
	// through for its body's sub-pages and databases.
	RowPage bool `db:"row_page"`
}

type discoveredWorkspaceExportBlock struct {
	Above    int    `db:"above"`
	ID       string `db:"id"`
	Position string `db:"position"`
}

func normalizeStoredWorkspaceExportPayload(payload *workspaceExportJobPayload) {
	if payload.Scope.Kind == "" && payload.Scope.TargetID == "" &&
		(payload.Format == workspaceExportFormatNativeArchive || payload.Format == workspaceExportFormatMarkdownCSV) {
		payload.Scope.Kind = workspaceExportScopeWorkspace
	}
}

// workspaceExportRendersDocuments reports the formats that render readable
// pages (Markdown & CSV, HTML, printable HTML) from the captured inventory.
func workspaceExportRendersDocuments(format string) bool {
	return format == workspaceExportFormatMarkdownCSV || format == workspaceExportFormatHTML ||
		format == workspaceExportFormatPrintHTML
}

func normalizeWorkspaceExportScope(format string, input workspaceExportScope) (workspaceExportScope, bool) {
	scope := workspaceExportScope{Kind: strings.TrimSpace(input.Kind), TargetID: strings.TrimSpace(input.TargetID)}
	switch scope.Kind {
	case workspaceExportScopeWorkspace:
		return scope, scope.TargetID == "" &&
			(format == workspaceExportFormatNativeArchive || format == workspaceExportFormatMarkdownCSV ||
				format == workspaceExportFormatHTML)
	case workspaceExportScopePage:
		return scope, scope.TargetID != "" &&
			(format == workspaceExportFormatPageMarkdown || format == workspaceExportFormatPageNativeArchive ||
				format == workspaceExportFormatNotionMarkdown || workspaceExportRendersDocuments(format))
	case workspaceExportScopeDatabase:
		return scope, scope.TargetID != "" &&
			(format == workspaceExportFormatDatabaseCSV || format == workspaceExportFormatNotionMarkdown ||
				format == workspaceExportFormatPageNativeArchive || workspaceExportRendersDocuments(format))
	case workspaceExportScopeBlockSubtree:
		return scope, scope.TargetID != "" && format == workspaceExportFormatNotionMarkdown
	default:
		return workspaceExportScope{}, false
	}
}

func normalizeWorkspaceExportOptions(format string, values map[string]bool) (workspaceExportOptions, bool) {
	if len(values) == 0 || len(values) > maxWorkspaceExportOptions {
		return workspaceExportOptions{}, false
	}
	allowed := map[string]bool{"includeFiles": true}
	if workspaceExportRendersDocuments(format) {
		allowed["createFolders"] = true
		allowed["includeSubpages"] = true
		allowed["defaultDatabaseViews"] = true
	}
	if format == workspaceExportFormatHTML || format == workspaceExportFormatPrintHTML {
		allowed["includeComments"] = true
	}
	if format == workspaceExportFormatHTML || format == workspaceExportFormatMarkdownCSV {
		allowed["leavePrivatePagesOut"] = true
	}
	if format == workspaceExportFormatNotionMarkdown {
		allowed["includeTranscript"] = true
	}
	if format == workspaceExportFormatPageNativeArchive {
		allowed["includeLinkedDatabases"] = true
	}
	for key := range values {
		if key == "" || len(key) > maxWorkspaceExportOptionKeyCharacters || !allowed[key] {
			return workspaceExportOptions{}, false
		}
	}
	includeFiles, present := values["includeFiles"]
	if !present {
		return workspaceExportOptions{}, false
	}
	options := workspaceExportOptions{IncludeFiles: includeFiles}
	if format == workspaceExportFormatNativeArchive || format == workspaceExportFormatPageNativeArchive {
		return workspaceExportOptions{IncludeFiles: true, IncludeLinkedDatabases: values["includeLinkedDatabases"]}, includeFiles
	}
	if workspaceExportRendersDocuments(format) {
		options.CreateFolders = values["createFolders"]
		options.IncludeSubpages = values["includeSubpages"]
		options.IncludeComments = values["includeComments"]
		options.DefaultDatabaseViews = values["defaultDatabaseViews"]
		options.LeavePrivatePagesOut = values["leavePrivatePagesOut"]
	}
	if format == workspaceExportFormatNotionMarkdown {
		options.IncludeTranscript = values["includeTranscript"]
	}
	return options, true
}

// authorizeWorkspaceToExport is authorizeWorkspace for an export. An app's
// workspace belongs to the app's account, so a server's administrator exports
// it as that account: the copy they are told to keep before removing the app
// (docs/app-platform.md 6).
func authorizeWorkspaceToExport(
	app core.App, actorID, workspaceID string, requirement permissionRequirement,
) (workspaceAuthorization, error) {
	authorization, err := authorizeWorkspace(app, actorID, workspaceID, requirement)
	if !isPermissionDenied(err) {
		return authorization, err
	}
	account := ""
	if err := app.DB().NewQuery(`SELECT [[account_id]] FROM {{leafen_app_workspaces}} WHERE [[workspace_id]] = {:workspace}`).
		Bind(dbx.Params{"workspace": workspaceID}).Row(&account); err != nil {
		return authorization, refusedUnlessStorage(permissionDenied(), err)
	}
	if administrator, adminErr := isAdministrator(app, actorID); adminErr != nil {
		return authorization, adminErr
	} else if !administrator {
		return authorization, permissionDenied()
	}
	return authorizeWorkspace(app, account, workspaceID, requirement)
}

func authorizeWorkspaceExportScope(
	app core.App,
	actorID string,
	workspaceID string,
	scope workspaceExportScope,
) (workspaceExportScopeAuthorization, error) {
	result := workspaceExportScopeAuthorization{}
	// Only the workspace owner exports the whole workspace.
	if scope.Kind == workspaceExportScopeWorkspace {
		authorization, err := authorizeWorkspaceToExport(app, actorID, workspaceID, permissionWorkspaceOwner)
		result.Workspace = authorization
		return result, err
	}
	pageID := scope.TargetID
	if scope.Kind == workspaceExportScopeDatabase {
		if err := app.DB().NewQuery(`
			SELECT [[page_id]] FROM {{leafen_data_sources}}
			WHERE [[id]] = {:targetId} AND [[workspace_id]] = {:workspaceId}
		`).Bind(dbx.Params{"targetId": scope.TargetID, "workspaceId": workspaceID}).Row(&pageID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return result, permissionDenied()
			}
			return result, err
		}
		result.DatabaseID = scope.TargetID
	} else if scope.Kind == workspaceExportScopeBlockSubtree {
		if err := app.DB().NewQuery(`
			SELECT [[page_id]] FROM {{leafen_blocks}}
			WHERE [[id]] = {:targetId} AND [[workspace_id]] = {:workspaceId}
		`).Bind(dbx.Params{"targetId": scope.TargetID, "workspaceId": workspaceID}).Row(&pageID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return result, permissionDenied()
			}
			return result, err
		}
		result.BlockID = scope.TargetID
	}
	// A database's source, its page closed to them, by its own shares (database_share_paths.go).
	page, err := authorizeExportedPageOrDatabase(app, actorID, workspaceID, pageID, scope)
	if err != nil {
		return result, err
	}
	result.Workspace = page.Workspace
	result.PageID = pageID
	return result, nil
}

// seedWorkspaceExportScope records a scoped export's root. A database page
// exported on its own in a readable format is a row page, which the export
// shows as its database shows it: its title, properties and body.
func seedWorkspaceExportScope(
	app core.App, jobID, format string, scope workspaceExportScope, authorization workspaceExportScopeAuthorization,
) error {
	if scope.Kind == workspaceExportScopeWorkspace {
		return nil
	}
	if scope.Kind == workspaceExportScopeBlockSubtree {
		_, err := app.DB().NewQuery(`
			INSERT INTO {{leafen_workspace_export_scope_blocks}}
				([[job_id]], [[block_id]], [[page_id]], [[parent_id]], [[is_root]], [[expanded]], [[discovered]])
			VALUES ({:jobId}, {:blockId}, {:pageId}, '', TRUE, FALSE, 0)
			ON CONFLICT ([[job_id]], [[block_id]]) DO NOTHING
		`).Bind(dbx.Params{"jobId": jobID, "blockId": authorization.BlockID, "pageId": authorization.PageID}).Execute()
		return err
	}
	rowPage := false
	if scope.Kind == workspaceExportScopePage && workspaceExportRendersDocuments(format) {
		var dataSourceID string
		if err := app.DB().NewQuery(`SELECT [[data_source_id]] FROM {{leafen_pages}} WHERE [[id]] = {:pageId}`).
			Bind(dbx.Params{"pageId": authorization.PageID}).Row(&dataSourceID); err != nil {
			return err
		}
		rowPage = dataSourceID != ""
	}
	_, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_workspace_export_scope_pages}}
			([[job_id]], [[page_id]], [[parent_id]], [[is_root]], [[expanded]], [[discovered]], [[row_page]])
		VALUES ({:jobId}, {:pageId}, '', TRUE, FALSE, 0, {:rowPage})
		ON CONFLICT ([[job_id]], [[page_id]]) DO NOTHING
	`).Bind(dbx.Params{"jobId": jobID, "pageId": authorization.PageID, "rowPage": rowPage}).Execute()
	return err
}

// workspaceExportRootRowSQL reports whether the row the expression names is a
// page export's root — a database page exported on its own — or a page of its
// wiki under it, which goes with it (workspaceExportRootWikiPageSQL).
func workspaceExportRootRowSQL(rowID string) string {
	return `EXISTS (SELECT 1 FROM {{leafen_workspace_export_scope_pages}} AS [[root_row]]
		WHERE [[root_row]].[[job_id]] = {:jobId} AND [[root_row]].[[page_id]] = ` + rowID + `
			AND [[root_row]].[[row_page]] AND ([[root_row]].[[is_root]] OR ` + workspaceExportRootWikiPageSQL(rowID) + `))`
}

// workspaceExportRootRowSourceSQL reports whether the data source the
// expression names holds a page export's root database page, whose
// properties the page shows.
func workspaceExportRootRowSourceSQL(sourceID string) string {
	return `EXISTS (SELECT 1 FROM {{leafen_workspace_export_scope_pages}} AS [[root_row]]
		JOIN {{leafen_pages}} AS [[root_page]] ON [[root_page]].[[id]] = [[root_row]].[[page_id]]
		WHERE [[root_row]].[[job_id]] = {:jobId} AND [[root_row]].[[is_root]] AND [[root_row]].[[row_page]]
			AND [[root_page]].[[data_source_id]] = ` + sourceID + `)`
}

func (r *durableJobRunner) captureWorkspaceExportScopeTurn(job storedJob, payload workspaceExportJobPayload) error {
	began, stepped := time.Time{}, 0
	var walked *storedJob
	var walkedFor workspaceAuthorization
	err := r.app.RunInTransaction(func(txApp core.App) error {
		began, stepped, walked = time.Now(), 0, nil
		most := workspaceExportScopeSteps.next(workspaceExportScopeStepMost)
		current, err := loadStoredJob(txApp, job.ID, "")
		if errors.Is(err, sql.ErrNoRows) || (err == nil && current.Status != durableJobStatusQueued) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := json.Unmarshal([]byte(current.PayloadJSON), &payload); err != nil {
			return err
		}
		normalizeStoredWorkspaceExportPayload(&payload)
		authorization, err := authorizeWorkspaceExportScope(txApp, current.Owner, current.WorkspaceID, payload.Scope)
		if isPermissionDenied(err) && pageAccessHeld(err) == "" {
			return failWorkspaceExportJob(txApp, current, errorCodePermissionDenied)
		}
		if err != nil {
			return err
		}
		if authorization.Workspace.OwnerID != payload.AuthorityOwnerID {
			return failWorkspaceExportJob(txApp, current, errorCodeWorkspaceExportSourceChanged)
		}
		pending := 0
		switch {
		case payload.Scope.Kind == workspaceExportScopeWorkspace:
			// Leaving private pages out leaves those shared out of someone's too.
			remaining := false
			payload.ScopeCursor, remaining, err = discoverWorkspaceExportSharedPages(txApp, current, authorization.Workspace,
				payload.ScopeCursor, payload.CarriedPrivateOf, workspaceExportLeavesPrivatePagesOut(payload))
			if remaining {
				pending = 1
			}
		case payload.Scope.Kind == workspaceExportScopeBlockSubtree:
			stepped, err = expandWorkspaceExportBlockScope(txApp, current, authorization, most)
		case payload.Format == workspaceExportFormatPageNativeArchive ||
			workspaceExportRendersDocuments(payload.Format) && payload.Options.IncludeSubpages &&
				payload.Scope.Kind == workspaceExportScopePage:
			stepped, err = expandWorkspaceExportPageScope(txApp, current, payload, authorization, most)
		default:
			_, err = txApp.DB().NewQuery(`
				UPDATE {{leafen_workspace_export_scope_pages}} SET [[expanded]] = TRUE
				WHERE [[job_id]] = {:jobId}
			`).Bind(dbx.Params{"jobId": current.ID}).Execute()
		}
		if err != nil {
			return err
		}
		if payload.Scope.Kind != workspaceExportScopeWorkspace {
			pending, err = workspaceExportScopePending(txApp, current.ID, payload.Scope.Kind)
			if err != nil {
				return err
			}
		}
		now := time.Now().UTC()
		if pending == 0 && payload.Scope.Kind == workspaceExportScopeWorkspace &&
			payload.Format == workspaceExportFormatNativeArchive {
			if payload.OmittedPages, err = countWorkspaceExportSharedRows(txApp, current.ID); err != nil {
				return err
			}
		}
		if pending == 0 {
			more, ended, err := settleWorkspaceExportOutside(txApp, current, &payload, authorization)
			if err != nil || ended {
				return err
			}
			if more {
				pending = 1
			}
		}
		if pending == 0 {
			if payload.Scope.Kind == workspaceExportScopeWorkspace && payload.Format == workspaceExportFormatNativeArchive {
				if err := validateWorkspaceExportOpenLinks(txApp, authorization.Workspace, current); err != nil {
					return err
				}
			}
			// This step did more than take a step down: it says nothing of how
			// large the next can be.
			stepped = 0
			payload.Phase = workspaceExportPhaseInventory
			walked, walkedFor = &current, authorization.Workspace
		}
		encoded, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		_, err = txApp.DB().NewQuery(`
			UPDATE {{leafen_jobs}} SET [[payload_json]] = {:payload}, [[total_items]] = {:total},
				[[not_before]] = {:notBefore}, [[updated]] = {:updated}
			WHERE [[id]] = {:id} AND [[status]] = 'queued'
		`).Bind(dbx.Params{
			"id": current.ID, "payload": string(encoded), "total": current.Total,
			"notBefore": now.Add(durableJobReadyDelay).UnixMilli(), "updated": now.UnixMilli(),
		}).Execute()
		return err
	})
	if err != nil {
		return err
	}
	workspaceExportScopeSteps.took(stepped, time.Since(began))
	if walked == nil {
		return nil
	}
	return r.countWorkspaceExportWalked(*walked, payload, walkedFor)
}

// countWorkspaceExportWalked tells an export how many items it has to read,
// for what it says of how far it is; the reading itself settles the number.
// It is counted once the walk is written, not in the step that ends it: the
// count reads every item, and people's writes would wait for all of it.
func (r *durableJobRunner) countWorkspaceExportWalked(job storedJob, payload workspaceExportJobPayload, authorization workspaceAuthorization) error {
	total, err := countWorkspaceExportScopedInventory(r.app, authorization, job, payload)
	if err != nil {
		return err
	}
	_, err = r.app.DB().NewQuery(`UPDATE {{leafen_jobs}} SET [[total_items]] = {:total} WHERE [[id]] = {:id} AND [[status]] = 'queued'`).
		Bind(dbx.Params{"id": job.ID, "total": total}).Execute()
	return err
}

// workspaceExportScopePending is 1 while an export has more to look under, else 0.
func workspaceExportScopePending(app core.App, jobID, scopeKind string) (int, error) {
	table := workspaceExportScopePagesTable
	if scopeKind == workspaceExportScopeBlockSubtree {
		table = workspaceExportScopeBlocksTable
	}
	var pending int
	err := app.DB().NewQuery("SELECT EXISTS (SELECT 1 FROM {{" + table + "}} WHERE [[job_id]] = {:jobId} AND [[expanded]] = FALSE)").
		Bind(dbx.Params{"jobId": jobID}).Row(&pending)
	return pending, err
}
