package app

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A workspace's files as its owner sees them in its usage (administrator_
// workspace_content.go): the largest first and by who put them there, each
// to download, and one no page uses to delete. A file a page uses goes with
// the page, and one whose pages are in the trash or deleted for good says
// when (product_files_of_gone_pages.go); one shown on another member's own
// private page stays theirs.

const (
	administratorContentFileLimit = 100
	// administratorContentStoragePeople is how many people a window of the
	// storage list holds; the list reads on from its next cursor.
	administratorContentStoragePeople = 500
)

type storedAdministratorContentFile struct {
	ID          string `db:"id"`
	Name        string `db:"original_name"`
	ContentType string `db:"content_type"`
	Size        int64  `db:"size"`
	CreatedByID string `db:"created_by"`
	CreatedBy   string `db:"created_by_name"`
	PageID      string `db:"page_id"`
	PageTitle   string `db:"page_title"`
	CreatedAt   string `db:"created"`
}

// workspaceContentStoredFilesSQL are a workspace's own files that are not on
// their way out: what each person's files take is counted from them all.
const workspaceContentStoredFilesSQL = `
	FROM {{leafen_files}} [[file]]
	WHERE [[file]].[[workspace]] = {:workspaceId} AND [[file]].[[authority_state]] = {:authority}
		AND [[file]].[[created_by]] != ''
		AND NOT EXISTS (SELECT 1 FROM {{leafen_file_delete_receipts}} [[deletion]]
			WHERE [[deletion]].[[file_id]] = [[file]].[[id]] AND [[deletion]].[[status]] = {:pending})`

// administratorContentFilesSQL are those of them the file list names, but
// for one shown on another member's own private page
// (workspaceContentFileOfMemberSQL).
var administratorContentFilesSQL = workspaceContentStoredFilesSQL + `
		AND NOT ` + workspaceContentFileOfMemberSQL

// workspaceContentFileOfMemberSQL is a file, aliased [[file]], that a page
// shows which is another member's own private page
// (workspaceContentMemberPrivateSQL); one a page's versions only name counts
// there while nothing shows the file.
var workspaceContentFileOfMemberSQL = `EXISTS (SELECT 1 FROM {{leafen_file_references}} [[member_reference]]
	JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]] = ` + productFileReferenceShownPageSQL("[[member_reference]]") + `
	WHERE [[member_reference]].[[file_id]] = [[file]].[[id]] AND ` + workspaceContentMemberPrivateSQL + `
		AND ([[member_reference]].[[owner_kind]] != '` + productFileReferenceOwnerPageHistoryNamed + `' OR NOT EXISTS (
			SELECT 1 FROM {{leafen_file_references}} [[shown_reference]] WHERE [[shown_reference]].[[file_id]] = [[file]].[[id]]
				AND [[shown_reference]].[[owner_kind]] != '` + productFileReferenceOwnerPageHistoryNamed + `')))`

// administratorFilePageSQL is the one page a file's line names, its ID and
// title from that same page: of the pages showing it
// (productFileReferenceShownPageSQL — a database item's value or comment on
// the item), one that shows it before one whose versions only name it, the
// first by ID (two unordered picks named one page's ID beside
// another's title).
var administratorFilePageSQL = `SELECT ` + productFileReferenceShownPageSQL("[[reference]]") + ` AS [[shown_page_id]]
	FROM {{leafen_file_references}} [[reference]]
	WHERE [[reference]].[[file_id]] = [[file]].[[id]]
	ORDER BY [[reference]].[[owner_kind]] = '` + productFileReferenceOwnerPageHistoryNamed + `', [[shown_page_id]] LIMIT 1`

func listAdministratorWorkspaceFiles(event *core.RequestEvent) error {
	actorID, workspace, ok := workspaceContentRequest(event)
	if !ok {
		return nil
	}
	offset, valid := decodeAdministratorContentOffset(event.Request.URL.Query().Get("cursor"))
	if !valid {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, refusalMessage("Check the file list query.", queryCursorProblem))
	}
	rows := []storedAdministratorContentFile{}
	if err := event.App.DB().NewQuery(`
		SELECT [[file]].[[id]], [[file]].[[original_name]], [[file]].[[content_type]], [[file]].[[size]], [[file]].[[created_by]],
			COALESCE((SELECT ` + accountNameOrEmailSQL("person") + ` FROM {{users}} [[person]]
				WHERE [[person]].[[id]] = [[file]].[[created_by]]), '') AS [[created_by_name]],
			COALESCE((` + administratorFilePageSQL + `), '') AS [[page_id]],
			COALESCE((SELECT [[page]].[[title]] FROM {{leafen_pages}} [[page]]
				WHERE [[page]].[[id]] = (` + administratorFilePageSQL + `)), '') AS [[page_title]],
			[[file]].[[created]]
		` + administratorContentFilesSQL + `
		ORDER BY [[file]].[[size]] DESC, [[file]].[[id]] LIMIT {:limit} OFFSET {:offset}
	`).Bind(dbx.Params{
		"workspaceId": workspace.ID, "authority": fileAuthorityWorkspace, "pending": fileDeleteStatusPending,
		"personId": workspace.PersonID, "limit": administratorContentFileLimit + 1, "offset": offset,
	}).All(&rows); err != nil {
		return administratorContentError(event, err, "files")
	}
	list := administratorWorkspaceFileList{Items: []administratorWorkspaceFile{}}
	if len(rows) > administratorContentFileLimit {
		rows = rows[:administratorContentFileLimit]
		next := "o:" + strconv.Itoa(offset+administratorContentFileLimit)
		list.NextCursor = &next
	}
	listed := make([]string, len(rows))
	for index, row := range rows {
		listed[index] = row.ID
	}
	gone, err := goneFilesAmong(event.App, workspace.ID, listed)
	if err != nil {
		return administratorContentError(event, err, "file-gone-pages")
	}
	for _, row := range rows {
		referenced, err := findLiveProductFileReference(event.App, row.ID)
		if err != nil {
			return administratorContentError(event, err, "file-reference")
		}
		// A file kept only by pages' version history can go: its space comes
		// back, and those versions show where it was.
		historyOnly := false
		if !referenced {
			if historyOnly, err = findActiveProductFileReference(event.App, row.ID); err != nil {
				return administratorContentError(event, err, "file-reference")
			}
		}
		held, err := administratorFileHeld(event.App, workspace, row.ID, row.CreatedByID)
		if err != nil {
			return administratorContentError(event, err, "file-hold")
		}
		pageGone, goesAt := "", int64(0)
		if file, ok := gone[row.ID]; ok && referenced {
			if pageGone, goesAt = "trash", 0; file.Deleted {
				pageGone, goesAt = "deleted", file.GoesAt
			}
		}
		list.Items = append(list.Items, administratorWorkspaceFile{
			ID: row.ID, Name: row.Name, ContentType: row.ContentType, Size: row.Size,
			CreatedByID: row.CreatedByID, CreatedByName: row.CreatedBy, PageID: row.PageID,
			PageTitle: workspace.titleAsRead(event.App, row.PageID, row.PageTitle),
			CreatedAt: row.CreatedAt, Referenced: referenced, Held: held, HistoryOnly: historyOnly,
			PageGone: pageGone, GoesAt: goesAt,
		})
	}
	// Each page's title with its spans, for a plain title to say its mentions (page_title_spans.go).
	titles := make(map[string]*string, len(list.Items))
	for index := range list.Items {
		titles[list.Items[index].PageID] = &list.Items[index].PageTitle
	}
	spans := pageTitlesSpansAsRead(event.App, workspace.OwnerID, titles)
	// And its kind, for an untitled page's name (page_name_kind.go): its
	// files said no page at all (2026-11-14).
	pageIDs := make([]string, 0, len(titles))
	for pageID := range titles {
		if pageID != "" {
			pageIDs = append(pageIDs, pageID)
		}
	}
	kinds, err := loadPageNameKinds(event.App, readerCloser(event.App, workspace.OwnerID), pageIDs)
	if err != nil {
		return administratorContentError(event, err, "files")
	}
	for index := range list.Items {
		item := &list.Items[index]
		item.PageTitleSpans = spans[item.PageID]
		item.PageKind, item.ViewBlock, item.SourceTitles = kinds[item.PageID].Kind, kinds[item.PageID].ViewBlock, kinds[item.PageID].SourceTitles
	}
	// Looking through its files is kept at their top, once for an hour of
	// looking (administrator_workspace_content_browse.go).
	if offset == 0 {
		if err := recordWorkspaceContentBrowse(event.App, workspace, actorID, administratorContentBrowseFiles); err != nil {
			return administratorContentError(event, err, "record")
		}
	}
	return event.JSON(http.StatusOK, list)
}

// administratorFileHeld is whether a legal hold keeps a file its maker put
// in the workspace, or what is kept of a comment that had it.
func administratorFileHeld(app core.App, workspace administratorContentWorkspace, fileID, createdBy string) (bool, error) {
	err := assertNoActiveLegalHoldForPermanentDelete(app, workspace.OrganizationID, legalHoldDeletionTarget{
		WorkspaceID: workspace.ID, CustodianUserIDs: []string{createdBy},
	})
	if legalHoldFailureCode(err) != "" {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	return heldCommentFileKeptNow(app, fileID)
}

// listAdministratorWorkspaceStorage is what each person's files in a
// workspace take, the most first, a window at a time to the last person.
func listAdministratorWorkspaceStorage(event *core.RequestEvent) error {
	_, workspace, ok := workspaceContentRequest(event)
	if !ok {
		return nil
	}
	offset, valid := decodeAdministratorContentOffset(event.Request.URL.Query().Get("cursor"))
	if !valid {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, refusalMessage("Check the storage list query.", queryCursorProblem))
	}
	rows := []struct {
		UserID string `db:"user_id"`
		Name   string `db:"name"`
		Email  string `db:"email"`
		Files  int64  `db:"file_count"`
		Bytes  int64  `db:"storage_bytes"`
	}{}
	if err := event.App.DB().NewQuery(`
		SELECT [[file]].[[created_by]] AS [[user_id]],
			COALESCE((SELECT [[person]].[[name]] FROM {{users}} [[person]] WHERE [[person]].[[id]] = [[file]].[[created_by]]), '') AS [[name]],
			COALESCE((SELECT ` + accountEmailSQL("person") + ` FROM {{users}} [[person]] WHERE [[person]].[[id]] = [[file]].[[created_by]]), '') AS [[email]],
			COUNT(*) AS [[file_count]], COALESCE(SUM([[file]].[[size]]), 0) AS [[storage_bytes]]
		` + workspaceContentStoredFilesSQL + `
		GROUP BY [[file]].[[created_by]] ORDER BY [[storage_bytes]] DESC, [[file]].[[created_by]] LIMIT {:limit} OFFSET {:offset}
	`).Bind(dbx.Params{
		"workspaceId": workspace.ID, "authority": fileAuthorityWorkspace, "pending": fileDeleteStatusPending,
		"limit": administratorContentStoragePeople + 1, "offset": offset,
	}).All(&rows); err != nil {
		return administratorContentError(event, err, "storage")
	}
	list := administratorWorkspaceStorageList{Items: []administratorWorkspaceStoragePerson{}}
	if len(rows) > administratorContentStoragePeople {
		rows = rows[:administratorContentStoragePeople]
		next := "o:" + strconv.Itoa(offset+administratorContentStoragePeople)
		list.NextCursor = &next
	}
	for _, row := range rows {
		list.Items = append(list.Items, administratorWorkspaceStoragePerson{
			UserID: row.UserID, Name: row.Name, Email: row.Email, FileCount: row.Files, StorageBytes: row.Bytes,
		})
	}
	return event.JSON(http.StatusOK, list)
}

// administratorContentFile is a workspace's own file, not on its way out.
func administratorContentFile(event *core.RequestEvent, workspace administratorContentWorkspace) (*core.Record, bool) {
	record, err := event.App.FindRecordById(filesCollection, strings.TrimSpace(event.Request.PathValue("fileId")))
	pending := false
	if err == nil {
		pending, err = productFileDeletionPending(event.App, record.Id)
	}
	memberPrivate := false
	if err == nil {
		err = event.App.DB().NewQuery(`SELECT ` + workspaceContentFileOfMemberSQL + ` FROM {{leafen_files}} [[file]] WHERE [[file]].[[id]] = {:fileId}`).
			Bind(dbx.Params{"fileId": record.Id, "workspaceId": workspace.ID, "personId": workspace.PersonID}).Row(&memberPrivate)
	}
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (pending || memberPrivate || !workspaceFileRecordBelongsTo(record, workspace.ID))) {
		_ = apiError(event, http.StatusNotFound, errorCodeFileNotFound, "File not found.")
		return nil, false
	}
	if err != nil {
		_ = administratorContentError(event, err, "file")
		return nil, false
	}
	return record, true
}

func downloadAdministratorWorkspaceFile(event *core.RequestEvent) error {
	actorID, workspace, ok := workspaceContentRequest(event)
	if !ok {
		return nil
	}
	record, ok := administratorContentFile(event, workspace)
	if !ok {
		return nil
	}
	fsys, err := event.App.NewFilesystem()
	if err != nil {
		return administratorContentError(event, err, "filesystem")
	}
	defer fsys.Close()
	if err := verifyProductFileStorageIdentity(event.App, fsys, record); err != nil {
		return apiError(event, http.StatusNotFound, errorCodeFileNotFound, "File not found.")
	}
	if err := recordWorkspaceContentEvent(event.App, workspace, actorID, administratorContentDownloadFile,
		"file", record.Id, record.GetString("original_name")); err != nil {
		return administratorContentError(event, err, "record")
	}
	serving := setStoredFileServing(event.Response.Header(), event.Request, record.GetString("original_name"), record.GetString("content_type"))
	event.Response.Header().Set("Cache-Control", "no-store")
	event.Response.Header().Set("Referrer-Policy", "no-referrer")
	return serveStoredFile(fsys, event.Response, event.Request, record.BaseFilesPath()+"/"+record.GetString("blob"),
		productFileResponseName(event.Request, record.GetString("original_name")), serving)
}

// deleteAdministratorWorkspaceFile deletes a file no page uses, unless a
// legal hold keeps it.
func deleteAdministratorWorkspaceFile(event *core.RequestEvent) error {
	actorID, workspace, ok := workspaceContentRequest(event)
	if !ok {
		return nil
	}
	input := administratorContentActionInput{}
	if err := event.BindBody(&input); err != nil || strings.TrimSpace(input.RequestID) == "" ||
		len([]rune(input.RequestID)) > maxFileDeleteRequestIDRunes {
		return fileDeleteError(event, refuse(errFileDeleteInvalid, "%s", firstNonempty(requestBodyProblem("file deletion", err),
			newIDProblem("requestId", strings.TrimSpace(input.RequestID), maxFileDeleteRequestIDRunes))), "administrator-validate")
	}
	record, ok := administratorContentFile(event, workspace)
	if !ok {
		return nil
	}
	// A file only pages' version history still keeps leaves that history
	// first, unless a legal hold keeps it, which the deletion then says.
	held, err := administratorFileHeld(event.App, workspace, record.Id, record.GetString("created_by"))
	if err != nil {
		return administratorContentError(event, err, "file-hold")
	}
	// A key's call asks its person once the file is found (user_key_acting_ask.go).
	if asked, err := askBeforeActing(event); asked {
		return err
	}
	if !held {
		if err := holdEveryFileVersionsName(event.Request.Context(), event.App); err != nil {
			return administratorContentError(event, err, "file-history")
		}
		if err := event.App.RunInTransaction(func(txApp core.App) error {
			live, err := findLiveProductFileReference(txApp, record.Id)
			if err != nil || live {
				return err
			}
			_, err = txApp.DB().Delete("leafen_file_references", dbx.HashExp{
				"file_id":    record.Id,
				"owner_kind": []any{productFileReferenceOwnerPageHistory, productFileReferenceOwnerPageHistoryNamed},
			}).Execute()
			return err
		}); err != nil {
			return administratorContentError(event, err, "file-history")
		}
	}
	if _, stage, err := deleteProductFileAs(event.Request.Context(), event.App, workspace.PersonID, record.Id,
		"workspace-content:"+strings.TrimSpace(input.RequestID)); err != nil {
		return fileDeleteError(event, err, "administrator-"+stage)
	}
	if err := recordWorkspaceContentEvent(event.App, workspace, actorID, administratorContentDeleteFile,
		"file", record.Id, record.GetString("original_name")); err != nil {
		return administratorContentError(event, err, "record")
	}
	return event.JSON(http.StatusOK, administratorWorkspaceActionResult{Status: "deleted"})
}
