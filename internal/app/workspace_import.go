package app

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/bringin"
)

type workspaceImportJobPayload struct {
	jobConnection
	SchemaVersion     int      `json:"schemaVersion"`
	Format            string   `json:"format"`
	Title             string   `json:"title"`
	Phase             string   `json:"phase"`
	RootPageID        string   `json:"rootPageId"`
	RootPageIDs       []string `json:"rootPageIds"`
	ParentPageID      string   `json:"parentPageId,omitempty"`
	TeamspaceID       string   `json:"teamspaceId,omitempty"`
	ChunkIndex        int      `json:"chunkIndex"`
	ItemOffset        int      `json:"itemOffset"`
	ReadyToPublish    bool     `json:"readyToPublish"`
	SourceVerified    bool     `json:"sourceVerified"`
	CancelRequested   bool     `json:"cancelRequested"`
	CleanupLane       int      `json:"cleanupLane"`
	TerminalErrorCode string   `json:"terminalErrorCode"`
	// TerminalErrorDetail says where and what a refused import found wrong.
	TerminalErrorDetail      string `json:"terminalErrorDetail,omitempty"`
	ArchiveFileIndex         int    `json:"archiveFileIndex"`
	ArchiveFileCursor        int64  `json:"archiveFileCursor"`
	ArchiveFileChain         string `json:"archiveFileChain"`
	ArchiveFilesReady        bool   `json:"archiveFilesReady"`
	ArchiveCleanupFileIndex  int    `json:"archiveCleanupFileIndex"`
	ArchiveCleanupFileCursor int64  `json:"archiveCleanupFileCursor"`
	ArchiveCleanupFileChain  string `json:"archiveCleanupFileChain"`
	ArchivePrepareUpload     bool   `json:"archivePrepareUpload"`
	ArchivePreparePart       int    `json:"archivePreparePart"`
	ArchivePrepareBytes      int64  `json:"archivePrepareBytes"`
	ArchivePrepareHashState  string `json:"archivePrepareHashState"`
	AppendToExistingPage     bool   `json:"appendToExistingPage"`
	AppendCleanupCursor      string `json:"appendCleanupCursor"`
	// AddsSince is when the first of what an import adds to a page came in,
	// while not all of it is (page_text_coming_in.go), and AddsInParts says it
	// is added a part of its text a write (workspace_import_append_whole.go).
	AddsSince           int64  `json:"addsSince,omitzero"`
	AddsInParts         bool   `json:"addsInParts,omitzero"`
	ReplaceExistingPage bool   `json:"replaceExistingPage"`
	ReplaceCleanupStage string `json:"replaceCleanupStage"`
	// ArchiveKindsUnknown marks an archive from before page kinds were kept.
	ArchiveKindsUnknown bool `json:"archiveKindsUnknown,omitzero"`
	// ArchivePages is the pages and database pages the bundle brings, said as
	// its size on the import's card (workspaceImportArchivePages).
	ArchivePages int `json:"archivePages,omitzero"`
	// LeftOut are the places of what is imported that couldn't come in as
	// they were (import_left_out.go).
	LeftOut workspaceImportLeftOuts `json:"archiveLeftOut,omitzero"`
	// MissingFiles is what the bundle named and doesn't hold, left empty and
	// said in the import's answer (workspace_import_archive_missing_files.go).
	MissingFiles *workspaceImportAbsentFiles `json:"missingFiles,omitempty"`
	// People are a moved workspace's people and the accounts here they were
	// paired with (workspace_import_archive_people.go).
	People []workspaceImportPerson `json:"people,omitempty"`
	// PeopleNamed says all that names them names them as they are here; an
	// import from before is gone over (workspace_moved_people_named.go).
	PeopleNamed bool `json:"peopleNamed,omitzero"`
	// KeepIDs is a workspace moved from another Leafen server: its import
	// keeps the IDs the bundle gives, which its pages' history names
	// (workspace_move_history.go).
	KeepIDs bool `json:"keepIds,omitzero"`
	// ArchivePlace is where an archive goes in a workspace that has pages, nil
	// for one that comes into an empty workspace (workspace_import_archive_place.go).
	ArchivePlace *workspaceImportArchivePlace `json:"archivePlace,omitempty"`
	// Gate says when what the archive brings comes in shut, "" for an import
	// begun before there was a door, and BringIn what it is known by there
	// (pages_bring_in_gate.go).
	Gate    string `json:"gate,omitempty"`
	BringIn string `json:"bringIn,omitempty"`
	// Part is which part of what someone shared this is, 0 for a file imported
	// by itself, and Take the files that could run on a computer the person
	// chose to have all the same (pages_bring_in_bring.go).
	Part int `json:"part,omitempty"`
	// Roles are who has each role it names here, by the role's ID
	// (pages_bring_in_roles.go).
	Roles map[string]string `json:"roles,omitempty"`
	Take  []string          `json:"take,omitempty"`
	// Shut is how much came in shut, by what it is, nil where the door was
	// open.
	Shut map[bringin.HeldWhat]int `json:"shut,omitempty"`
	// Risky are those left out for it.
	Risky []broughtFileLeft `json:"risky,omitempty"`
	// History is the moved workspace's pages' history, put in place of what
	// the import wrote once its pages are in.
	History *workspaceMoveHistorySource `json:"history,omitempty"`
	// Arrived is what the moved workspace brought, counted once its pages
	// were in (workspace_move_compared.go).
	Arrived *workspaceMoveArrived `json:"arrived,omitempty"`
	// MoveAccess is who could open what on the old server (workspace_move_access.go).
	MoveAccess *workspaceMoveAccess `json:"moveAccess,omitempty"`
	// MergeDataSourceID is the database a CSV's rows join: MergeRows of them and MergeNewPropertyIDs.
	MergeDataSourceID   string   `json:"mergeDataSourceId,omitempty"`
	MergeRows           int      `json:"mergeRows,omitzero"`
	MergeNewPropertyIDs []string `json:"mergeNewPropertyIds,omitempty"`
	// CSVUnread is what a CSV's cells held that their properties couldn't
	// read, left empty and said in the import's answer (workspace_import_csv_dates.go).
	CSVUnread []workspaceImportUnreadColumn `json:"csvUnread,omitempty"`
	// CSVDayOrders are a CSV's date columns whose cells left the order of
	// their days of two numbers unsettled, said in the import's answer
	// (workspace_import_csv_day_order.go).
	CSVDayOrders []workspaceImportCSVDayOrderNote `json:"csvDayOrders,omitempty"`
	// PageIDs marks a job admitted once the rows it names from its own ID
	// took page IDs (page_ids.go): a CSV merge's rows
	// (workspaceCSVMergeJobRowID) and a ZIP batch's attachments database's
	// (addWorkspaceImportZipLogParts). One admitted before names them as it
	// staged or began them. A migration connection's bundle has it when the
	// connection's source was made since (workspaceImportArchiveIDSalt).
	PageIDs bool `json:"pageIds,omitzero"`
	// BundleConnectionID is the migration connection whose bundle this
	// archive is: its IDs are made from the connection, not the job.
	BundleConnectionID string `json:"bundleConnectionId,omitempty"`
	// Locale is what a batch's CSV files are read in (workspace_import_batch.go).
	Locale string `json:"locale,omitempty"`
	// BatchBusyTurns is how many turns a batch has waited for a busy disk or
	// database in a row.
	BatchBusyTurns int `json:"batchBusyTurns,omitzero"`
	// FailedTurns is how many times its publishing, or since, its cleanup,
	// failed and was tried again (workspace_import_failure.go).
	FailedTurns int `json:"failedTurns,omitzero"`
	// HeldSince and HeldSeen are when a batch began waiting for a place an
	// operation holds and last found it held (workspace_import_held.go).
	HeldSince int64 `json:"heldSince,omitzero"`
	HeldSeen  int64 `json:"heldSeen,omitzero"`
	// BatchJobID is the batch a document's import belongs to, which reports it.
	BatchJobID string `json:"batchJobId,omitempty"`
	// ReservedRootPageID is the ID its batch gave this import's new page.
	ReservedRootPageID string `json:"reservedRootPageId,omitempty"`
	// FillsPlace is an import that fills the empty page it was asked to go
	// under, which had PlaceTitle then (workspace_import_empty_place.go).
	FillsPlace bool   `json:"fillsPlace,omitzero"`
	PlaceTitle string `json:"placeTitle,omitempty"`
	// FillEmptyPage is a batch asked to fill the empty page it goes under
	// with its one file (fillEmptyPage, workspace_import_empty_place.go).
	FillEmptyPage bool `json:"fillEmptyPage,omitzero"`
	// DataSourceID is the database whose row the import's page becomes, or,
	// for a batch, its top pages (workspace_import_database_place.go).
	DataSourceID string `json:"dataSourceId,omitempty"`
	// InlineDatabases are the databases the import's page holds inline, left
	// to turn once its text is in (workspace_import_inline_databases.go).
	InlineDatabases []string `json:"inlineDatabases,omitempty"`
}

type workspaceImportAdmission struct {
	Input          workspaceImportInput
	TargetPageID   string
	Append         bool
	Replace        bool
	TargetRevision int
	TargetCursor   int
	// MergeDataSourceID is the database a CSV's rows join, its columns filling
	// the properties MergeColumns names, MergeNewProperties among them.
	MergeDataSourceID  string
	MergeColumns       []string
	MergeNewProperties []workspaceCSVMergeNewProperty
	// MergeStartsDatabase is a merge that gives a database just made its
	// first rows, from the window it opens with: its options come as a new
	// database's do (workspaceCSVMergeColumn.option).
	MergeStartsDatabase bool
	// BatchJobID is the batch this document belongs to, and
	// ReservedRootPageID the ID the batch gave its new page.
	BatchJobID         string
	ReservedRootPageID string
	// PageAt is the page of the batch a link of its Markdown names, or ""
	// (workspace_import_batch_links.go); nil outside one.
	PageAt func(href string) string
	// ReservedRows are the pages an export brought as this CSV's rows
	// (workspace_import_csv.go).
	ReservedRows []workspaceImportReservedRow
	// FillsPlace adds to the empty page the import was asked to go under,
	// its target, and names it after the file (workspace_import_empty_place.go).
	FillsPlace bool
}

// workspaceImportReservedRow is an exported database's row page, by its
// title, with the ID its batch gave it.
type workspaceImportReservedRow struct {
	Title  string `db:"title"`
	PageID string `db:"page_id"`
}

func workspaceImportPrimaryRootPageID(payload workspaceImportJobPayload) string {
	if len(payload.RootPageIDs) > 0 {
		return payload.RootPageIDs[0]
	}
	return payload.RootPageID
}

func registerWorkspaceImportRoutes(event *core.ServeEvent, jobs *durableJobRunner) {
	event.Router.POST(
		apiRoot+workspaceImportCreatePath,
		jobs.createWorkspaceImport,
	).Bind(requestBodyLimit(workspaceImportRequestBytes))
	event.Router.PUT(
		apiRoot+workspaceMarkdownReplaceCreatePath,
		jobs.createWorkspaceMarkdownReplace,
	).Bind(requestBodyLimit(workspaceImportRequestBytes))
	event.Router.POST(
		apiRoot+workspaceMarkdownAppendCreatePath,
		jobs.createWorkspaceMarkdownAppend,
	).Bind(requestBodyLimit(workspaceImportRequestBytes))
	registerWorkspaceCSVMergeRoutes(event, jobs)
	event.Router.POST(apiRoot+workspaceImportArchiveCreatePath, jobs.createWorkspaceArchiveImport)
	registerWorkspaceMoveRoutes(event, jobs)
	event.Router.POST(
		apiRoot+workspaceArchiveUploadPreparePath,
		jobs.prepareWorkspaceArchiveImportUpload,
	).Bind(requestBodyLimit(fileUploadJSONBodyBytes))
	event.Router.PUT(
		apiRoot+workspaceArchiveUploadPartPath,
		jobs.putWorkspaceArchiveImportUploadPart,
	).Bind(requestBodyLimit(fileTransferPartBytes + fileUploadJSONBodyBytes))
	event.Router.POST(
		apiRoot+workspaceArchiveUploadCompletePath,
		jobs.completeWorkspaceArchiveImportUpload,
	).Bind(requestBodyLimit(fileUploadJSONBodyBytes))
	event.Router.POST(
		apiRoot+workspaceArchiveUploadCancelPath,
		jobs.cancelWorkspaceArchiveImportUpload,
	).Bind(requestBodyLimit(fileUploadJSONBodyBytes))
	registerWorkspaceImportBatchRoutes(event, jobs)
	event.Router.GET(apiRoot+workspaceImportListPath, jobs.listWorkspaceImports)
	event.Router.GET(apiRoot+workspaceImportReadPath, jobs.getWorkspaceImport)
	event.Router.POST(apiRoot+workspaceImportCancelPath, jobs.cancelWorkspaceImport)
}

func (r *durableJobRunner) createWorkspaceImport(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	workspaceID := strings.TrimSpace(event.Request.PathValue("workspaceId"))
	_, err := authorizeWorkspace(event.App, user.Id, workspaceID, permissionWorkspaceWrite)
	if err != nil && !isPermissionDenied(err) {
		return workspaceImportAPIError(event, err, "authorize")
	}
	input := workspaceImportInput{}
	bindErr := event.BindBody(&input)
	// One who may not write in the workspace may still bring a file or a
	// CSV's rows into a database they may add rows to — a guest its page is
	// shared with to edit — judged as its place (authorizeWorkspaceImportWriter,
	// mergeWorkspaceImportCSV); anything else they hear first.
	if err != nil && (bindErr != nil || strings.TrimSpace(input.DataSourceID) == "") {
		return apiError(event, http.StatusForbidden, errorCodePermissionDenied, "You don't have permission to import.")
	}
	if bindErr != nil {
		return workspaceImportBodyRefused(event, "import request", bindErr)
	}
	input.RequestID = strings.TrimSpace(input.RequestID)
	input.Format = strings.TrimSpace(input.Format)
	input.Locale = strings.TrimSpace(input.Locale)
	input.Title = strings.TrimSpace(input.Title)
	input.CSVViewName = strings.TrimSpace(input.CSVViewName)
	input.ParentPageID = strings.TrimSpace(input.ParentPageID)
	input.TeamspaceID = strings.TrimSpace(input.TeamspaceID)
	input.DataSourceID = strings.TrimSpace(input.DataSourceID)
	trimWorkspaceImportCSVColumnTypes(input.CSVColumnTypes)
	if problem := firstNonempty(durableRequestIDProblem(input.RequestID), workspaceImportInputProblem(input)); problem != "" {
		return workspaceImportRefused(event, problem)
	}
	if err := requireImportRoom(event.App, 0); err != nil {
		return writeServerDiskLow(event, "workspace-import", err)
	}
	if input.Format == workspaceImportFormatCSV && input.DataSourceID != "" {
		return r.mergeWorkspaceImportCSV(event, user.Id, workspaceID, input)
	}
	admission := workspaceImportAdmission{Input: input}
	if input.Format == workspaceImportFormatMarkdown && input.FillEmptyPage {
		empty, err := workspaceImportPlaceIsEmpty(event.App, input.ParentPageID)
		if err != nil {
			return workspaceImportAPIError(event, err, "place")
		}
		if empty {
			admission.TargetPageID, admission.Append, admission.FillsPlace = input.ParentPageID, true, true
		}
	}
	return r.admitWorkspaceImport(event, user.Id, workspaceID, admission)
}

// authorizeWorkspaceImportAdmission authorizes an import into the workspace
// (into a database, dataSourceID, for one who may add rows to it:
// authorizeWorkspaceImportWriter), or into its target page: Markdown added
// to the page's body or put in its place writes the body, as a database
// page's body takes it, and a CSV merged into a database of it
// (mergeSourceID) adds to that database, which its own shares may let
// someone edit alone (authorizeImportedDatabaseAlone).
func authorizeWorkspaceImportAdmission(
	app core.App,
	ownerID string,
	workspaceID string,
	targetPageID string,
	dataSourceID, mergeSourceID string,
) (workspaceAuthorization, error) {
	if targetPageID == "" {
		return authorizeWorkspaceImportWriter(app, ownerID, workspaceID, dataSourceID)
	}
	authorization, err := authorizePageBody(app, ownerID, targetPageID, permissionWorkspaceWrite)
	authorization, err = authorizeImportedDatabaseAlone(app, ownerID, targetPageID, mergeSourceID, authorization, err)
	if isPermissionDenied(err) {
		// Held for a while, it is refused as held, not as a page the importer may not change.
		if busy := pageHeldForMember(app, ownerID, targetPageID); busy != "" {
			return workspaceAuthorization{}, workspaceImportParentHeld(busy)
		}
	}
	if err != nil || authorization.Workspace.WorkspaceID != workspaceID {
		if err == nil {
			err = permissionDenied()
		}
		return workspaceAuthorization{}, err
	}
	// A full-page database's body is its database alone
	// (full_page_database.go): Markdown added to it or put in its place is
	// refused before it starts, as its first turn would be; a CSV's rows go
	// into its database.
	if mergeSourceID == "" && isFullPageDatabase(authorization.Page) {
		return workspaceAuthorization{}, workspaceImportInvalid(
			"the page is a full-page database, which holds only its database",
		)
	}
	return authorization.Workspace, nil
}

// workspaceImportRequestsKeptFor is how long a finished import past the
// history's last ones still answers its request: picked again after an
// interruption, a batch goes on where it stopped (2026-11-03: a batch of 150
// files, resumed while an import of 600 ran beside it, put in again the 149
// whose records the history had let go). The browser keeps a batch's
// requests as long (DirectFileBatchImport).
const workspaceImportRequestsKeptFor = 30 * 24 * time.Hour

func cleanupWorkspaceImportTerminalHistory(app core.App, workspaceID string) error {
	_, err := app.DB().NewQuery(`
		DELETE FROM {{leafen_jobs}} WHERE [[id]] IN (
			SELECT [[id]] FROM (
				SELECT [[id]], [[updated]] FROM {{leafen_jobs}}
				WHERE [[kind]] = {:kind} AND [[workspace_id]] = {:workspaceId}
					AND [[status]] IN ('completed', 'failed', 'canceled')
				ORDER BY [[updated]] DESC, [[id]] DESC
				LIMIT -1 OFFSET {:retain}
			) WHERE [[updated]] < {:before}
			LIMIT {:limit}
		)
	`).Bind(dbx.Params{
		"kind": workspaceImportJobKind, "workspaceId": workspaceID,
		"limit": workspaceImportCleanupTurnItems, "retain": workspaceImportTerminalRetentionPerWorkspace,
		"before": time.Now().Add(-workspaceImportRequestsKeptFor).UnixMilli(),
	}).Execute()
	return err
}

func workspaceImportRequestHash(workspaceID string, input workspaceImportInput) string {
	parts := []string{workspaceID, input.Format, input.Title, input.Markdown}
	if input.Format != workspaceImportFormatMarkdown || input.Locale != "" || input.CSV != "" {
		parts = append(parts, input.Locale, input.CSV)
	}
	if input.ParentPageID != "" {
		parts = append(parts, "parent", input.ParentPageID)
	}
	if input.CSVViewName != "" {
		parts = append(parts, "view", input.CSVViewName)
	}
	if input.FillEmptyPage {
		parts = append(parts, "fill")
	}
	if input.TeamspaceID != "" {
		parts = append(parts, "teamspace", input.TeamspaceID)
	}
	if input.DataSourceID != "" {
		parts = append(parts, "data-source", input.DataSourceID)
	}
	parts = append(parts, workspaceImportCSVHashParts(input)...)
	digest := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(digest[:])
}

// parseWorkspaceImportInput reads an import's text; a CSV's data source
// takes dataSourceID when it is given, else one of its own.
func parseWorkspaceImportInput(
	input workspaceImportInput, reserved []workspaceImportReservedRow, dataSourceID string, reading *workspaceImportCSVReading,
) (workspaceImportItemSource, error) {
	if input.Format == workspaceImportFormatMarkdown {
		return workspaceImportTitledMarkdownSource(input.Markdown, input.Title, input.Locale, reading), nil
	}
	return workspaceImportHeadedCSV(input.CSV, func(value string) (workspaceImportItemSource, error) {
		return parseWorkspaceImportCSV(value, input.Title, input.Locale, input.CSVViewName, input.CSVColumnTypes, input.CSVKeepFirstRow, reserved, dataSourceID, reading)
	})
}

func workspaceImportDLPContent(input workspaceImportInput) map[string]any {
	return map[string]any{
		"title": input.Title, "format": input.Format,
		"markdown": input.Markdown, "csv": input.CSV,
	}
}

func workspaceImportAPIError(event *core.RequestEvent, err error, stage string) error {
	code := stableWorkspaceImportFailureCode(err)
	status := http.StatusInternalServerError
	message := "Couldn't process the import."
	if refusesWorkspaceImportFile(code) {
		status, message = http.StatusBadRequest, refusalMessage("Check the import details.", workspaceImportFailureDetail(err))
	} else if code == errorCodeWorkspaceImportTargetNotFresh {
		status, message = http.StatusConflict, "The page changed, so the import can't continue."
	} else if words, held := workspaceImportParentHeldWords(err); held {
		// The page to import into is held for a while (workspace_import_parent.go).
		status, message = http.StatusConflict, words
	} else if code == errorCodeWorkspaceImportDatabaseBusy || code == errorCodeWorkspaceImportStorageUnavailable {
		status, message = http.StatusServiceUnavailable, "The import store is unavailable."
	} else if refusal, gone := workspaceImportTargetGoneRefusal(err); gone {
		// The page to import into is in the trash or deleted for good
		// (workspace_import_target_gone.go).
		status, message = refusal.status, refusal.message
	}
	return apiErrorWithCause(event, status, code, message, "workspace-import", stage, code, err)
}
