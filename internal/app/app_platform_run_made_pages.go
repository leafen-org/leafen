//go:build !leafen_noapps

package app

import (
	"errors"
	"net/http"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A page a run made is undone as a row it added is: it goes to the trash,
// where it stays for its days and can be brought back. A page's history can't
// do it — its reverts change what a page holds, and the page itself stays —
// so what the app did offered an undo of such a page that was refused, or
// left the page there empty.
//
// It goes with everything in it, so what others put there is asked about
// first: one the run made and somebody changed or commented on since, or that
// holds a page of theirs, is refused as changed until the person says to send
// it there all the same (appRunPageUndoInput.Changed). Which run was undone is
// a line of leafen_app_run_undos, which stands while the page is in the trash
// (appRunRevertStandsSQL): brought back, the run is as it was, to undo again.

var (
	errAppRunPageChanged = errors.New("the page was changed since the run made it")
	errAppRunMadeNoPage  = errors.New("the run made no such page")
)

// appRunMadePageSQL holds for a version that made a page, not a row's page:
// a row goes with its database's.
const appRunMadePageSQL = `[[version]].[[source]] = '` + pageHistoryVersionBaseline + `' AND [[version]].[[version_cursor]] = 0 AND [[version]].[[connection_id]] != ''
	AND EXISTS (SELECT 1 FROM {{leafen_pages}} AS [[made]] WHERE [[made]].[[id]] = [[version]].[[page_id]] AND [[made]].[[data_source_id]] = '')`

// making is the version by which the run made the page, "" when it didn't.
func (scope appRunVersionScope) making(app core.App, pageID string) (string, error) {
	params, versionID := dbx.Params{"page": pageID}, ""
	if !scope.reaches() {
		return "", nil
	}
	_, err := queryRow(app.DB().NewQuery(`SELECT [[version]].[[id]] FROM {{leafen_page_history_versions}} AS [[version]]
		WHERE [[version]].[[page_id]] = {:page} AND `+appRunMadePageSQL+` AND `+scope.where(params)).Bind(params), &versionID)
	return versionID, err
}

// appRunHeldPagesSQL names, for a WITH clause, a page and every page and row
// in it as [[held]]: what goes to the trash with it.
var appRunHeldPagesSQL = `RECURSIVE [[held]] ([[id]], [[row]]) AS (
	SELECT {:page}, 0
	UNION
	SELECT [[page]].[[id]], 0 FROM [[held]] CROSS JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[parent_id]] = [[held]].[[id]]
		WHERE [[page]].[[data_source_id]] = '' AND [[page]].[[in_trash]] = 0
	UNION
	SELECT [[item]].[[id]], 1 FROM [[held]] CROSS JOIN {{leafen_pages}} AS [[holder]] ON [[holder]].[[id]] = [[held]].[[id]]
		CROSS JOIN {{leafen_database_rows}} AS [[item]] ON [[item]].[[owner]] = [[holder]].[[owner]] AND [[item]].[[page_id]] = [[holder]].[[id]]
		WHERE ` + databaseRowNotTrashedSQL("[[item]].[[id]]") + `)`

// changedSince is whether somebody changed the page the run made, or
// commented on it, other than the run itself, or put a page of theirs in it:
// it and every page and row in it, as they go to the trash together. What
// Leafen itself did there, such as a row's first version, isn't somebody's.
func (scope appRunVersionScope) changedSince(app core.App, pageID, effects string) (bool, error) {
	if effects == "" {
		effects = "[]"
	}
	params, changed := dbx.Params{"page": pageID, "effects": effects}, false
	_, err := queryRow(app.DB().NewQuery(`WITH `+appRunHeldPagesSQL+`
		SELECT EXISTS (SELECT 1 FROM [[held]] CROSS JOIN {{leafen_page_history_versions}} AS [[version]] ON [[version]].[[page_id]] = [[held]].[[id]]
				WHERE [[version]].[[actor_id]] != '' AND NOT (`+scope.where(params)+`)
					AND ([[version]].[[source]] != '`+pageHistoryVersionBaseline+`' OR [[held]].[[row]] = 0) AND `+pageHistoryEditVersion("version")+`)
			OR EXISTS (SELECT 1 FROM [[held]] CROSS JOIN {{leafen_comments}} AS [[comment]] ON [[comment]].[[page_id]] = [[held]].[[id]]
				WHERE [[comment]].[[id]] NOT IN (SELECT json_extract([[value]], '$.commentId') FROM json_each({:effects})
					WHERE json_extract([[value]], '$.kind') = 'comment'))`).Bind(params), &changed)
	return changed, err
}

// appRunPageClosed is why nothing a run did can be undone on a page: it is in
// the trash, the person may only view it, or it is locked for them — a
// revert there is refused, and the page's own menu keeps its way to the trash
// off until it is unlocked; "" where it can. A page locked inside it goes
// with it, as it does by that menu.
func appRunPageClosed(app core.App, userID, pageID string) (string, error) {
	trashed, err := pageInTrashPath(app, pageID)
	if err != nil || trashed {
		return "trash", err
	}
	if _, err := authorizePageBody(app, userID, pageID, permissionWorkspaceWrite); storageFailure(err) {
		return "", err
	} else if err != nil {
		return "readOnly", nil
	}
	page, err := app.FindRecordById(pagesCollection, pageID)
	if err != nil {
		return "", err
	}
	if locked, err := pageLockedFor(app, page, userID); err != nil || locked {
		return "locked", err
	}
	return "", nil
}

// undoAppRunPageRoute undoes one of the person's runs on a page it made.
func undoAppRunPageRoute(event *core.RequestEvent) error {
	user, install, _, tenancy, ok := appRunHistoryRequest(event)
	if !ok {
		return nil
	}
	input := appRunPageUndoInput{}
	if err := event.BindBody(&input); err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeAppPlatformInputInvalid, refusalMessage("Check what to undo.", bodyRefusalReason("undo", err)))
	}
	row, handled, failure := appRunOfPerson(event, install.ID, user.Id, tenancy)
	if handled {
		return failure
	}
	newer, err := appRunNewerOnConnection(event.App, install.ID, user.Id, tenancy, row)
	if err != nil {
		return appPlatformFailure(event, err)
	}
	pageID := event.Request.PathValue("pageId")
	// What was typed on the page a moment ago is there to be seen.
	storeRoomTypingBeforeRevert(event, pageID)
	undone := appRunPageUndone{PageID: pageID}
	status, sent, err := undoAppRunPage(event, user.Id, row, appRunScopeOf(row, appRunThrough(row, newer)), input, &undone)
	switch {
	case errors.Is(err, errAppRunMadeNoPage):
		return apiError(event, http.StatusNotFound, errorCodeAppPlatformInputInvalid,
			"This run didn't make this page. Undo what it changed on a page from the page's history (POST /pages/{pageId}/history/{versionId}/revert).")
	case errors.Is(err, errAppRunPageChanged):
		return apiError(event, http.StatusConflict, errorCodeAppRunPageChanged,
			"The page, or a page in it, was changed or commented on since the run made it. Send changed: true to move it to the trash all the same.")
	case errors.Is(err, errAppRunTakenBack), errors.Is(err, errAppRunBeingReverted):
		return refusedAppRunUndo(event, err)
	case err != nil:
		return appPlatformFailure(event, err)
	case status == pageMetadataParentConflict:
		return answerPageParentRefused(event, user.Id, pageID, sent)
	case status != pageMetadataApplied:
		return answerPageMetadataRefused(event, user.Id, pageID, status)
	}
	return event.JSON(http.StatusOK, undone)
}

// undoAppRunPage sends the page a run made to the trash, unless somebody
// changed it since and input doesn't say to. What it finds and the page's
// going are one transaction, and the run is held from its app's own undo
// meanwhile (revertingAppRuns). A dry run only says what would go.
func undoAppRunPage(
	event *core.RequestEvent, userID string, row storedAppRunHistory, scope appRunVersionScope, input appRunPageUndoInput, undone *appRunPageUndone,
) (pageMetadataMutationStatus, pageMetadataInput, error) {
	if !input.DryRun {
		defer appRunsReverting.hold([]string{row.ID})()
	}
	pageID, status, sent := undone.PageID, pageMetadataApplied, pageMetadataInput{}
	err := event.App.RunInTransaction(func(txApp core.App) error {
		defer holdTransactionCall(txApp, event.Request.Context())()
		versionID, err := scope.making(txApp, pageID)
		if err != nil {
			return err
		}
		if versionID == "" {
			return errAppRunMadeNoPage
		}
		byApp, err := appRunUndoneByApp(txApp, row.ID)
		if err != nil {
			return err
		}
		reverted, err := appRunRevertedPages(txApp, row.ID)
		if err != nil {
			return err
		}
		trashed, err := pageInTrashPath(txApp, pageID)
		if err != nil {
			return err
		}
		if reverted[pageID] || trashed || byApp == appRunUndone || byApp == appRunUndoneGoing {
			return errAppRunTakenBack
		}
		page, err := txApp.FindRecordById(pagesCollection, pageID)
		if err != nil {
			return refusedUnlessStorage(errAppRunMadeNoPage, err)
		}
		// What is there is told to one who may send it to the trash: another is told they may only view it.
		closed, err := appRunPageClosed(txApp, userID, pageID)
		if err != nil {
			return err
		}
		if closed == "locked" {
			status = pageMetadataPageLocked
			return nil
		}
		if closed != "" {
			status = pageMetadataPageMissing
			return nil
		}
		if undone.Changed, err = scope.changedSince(txApp, pageID, row.Effects); err != nil {
			return err
		}
		if undone.Changed && !input.Changed && !input.DryRun {
			return errAppRunPageChanged
		}
		if err := txApp.DB().NewQuery(`WITH ` + appRunHeldPagesSQL + ` SELECT COUNT(*) - 1 FROM [[held]]`).
			Bind(dbx.Params{"page": pageID}).Row(&undone.Pages); err != nil || input.DryRun {
			return err
		}
		sent = normalizePageMetadataInput(pageMetadataInput{
			Title: page.GetString("title"), ParentID: page.GetString("parent_id"), InTrash: true,
			MutationID: "app-run-page-undo:" + newDiagnosticReference(), BaseCursor: page.GetInt("cursor"),
		})
		_, status, err = applyPageMetadataWithLock(userKeyApp{App: txApp, ctx: event.Request.Context()}, userID, pageID, sent,
			pageMetadataRequestHash(pageID, sent), pageLockEnforced)
		if err != nil || status != pageMetadataApplied {
			return err
		}
		undone.InTrash = true
		_, err = txApp.DB().NewQuery(`INSERT INTO {{` + appRunUndosTable + `}} ([[run_id]], [[page_id]], [[version_id]], [[created_at]])
			VALUES ({:run}, {:page}, {:version}, {:at}) ON CONFLICT ([[run_id]], [[page_id]], [[version_id]]) DO UPDATE SET [[created_at]] = excluded.[[created_at]]`).
			Bind(dbx.Params{"run": row.ID, "page": pageID, "version": versionID, "at": time.Now().UnixMilli()}).Execute()
		return err
	})
	return status, sent, err
}
