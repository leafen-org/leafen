package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func restorePageHistoryVersionRoute(event *core.RequestEvent, ygo *pocketBaseYgoPersistence) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	pageID := strings.TrimSpace(event.Request.PathValue("pageId"))
	versionID := strings.TrimSpace(event.Request.PathValue("versionId"))
	input := pageHistoryRestoreRequest{}
	if err := event.BindBody(&input); err != nil {
		return apiError(event, http.StatusBadRequest, errorCodePageHistoryInvalid, refusalMessage("Check the restore request.", bodyRefusalReason("restore", err)))
	}
	input.RequestID = strings.TrimSpace(input.RequestID)
	input.DatabaseID = strings.TrimSpace(input.DatabaseID)
	if pageID == "" || versionID == "" || input.RequestID == "" ||
		len([]rune(input.RequestID)) > 255 || len(input.DatabaseID) > 255 || input.BaseRevision < 1 {
		return apiError(event, http.StatusBadRequest, errorCodePageHistoryInvalid, refusalMessage("Check the restore request.", pageHistoryChangeProblem(input.RequestID, input.DatabaseID, input.BaseRevision)))
	}
	if input.DatabaseID != "" {
		// One database alone (page_history_database_alone_restore.go).
		response, err := admitPageHistoryDatabaseRestore(event.App, user.Id, pageID, versionID, input)
		if err == nil {
			var left pageHistoryRestoreLeft
			left, err = ygo.restorePageHistoryDatabaseContents(event.Request.Context(), user.Id, pageID, versionID, input, nil)
			response.KeptDatabases, response.Kept = left.Sources, left.Kept
			ygo.notifyJobsAfterCommit()
		}
		pageResponseAsRead(event.App, user.Id, &response.Page)
		return writePageHistoryResult(event, response, err, "restore")
	}
	// The typing the page's room took and hasn't stored yet (it gathers typing
	// 2–10 s) is stored first, so the restore covers all that reached the
	// server before its press, typing from another tab a second before it too;
	// merged in after it, that
	// typing stayed on the restored page. Stored typing is a newer version,
	// which the history's restore goes ahead over (PageHistoryDialog).
	storeRoomTypingAhead(event.Request.Context(), event.App, pageID)
	ctx := event.Request.Context()
	names := generatedNamesFor(withRequestLanguage(ctx, event.Request), event.App, user.Id).Wiki
	response, err := ygo.restorePageHistoryVersionAs(ctx, user.Id, pageID, versionID, input, &names)
	// The page's title as its restorer reads it (page_name_mentions.go).
	pageResponseAsRead(event.App, user.Id, &response.Page)
	return writePageHistoryResult(event, response, err, "restore")
}

// How long a restore waits for another wiki change of its workspace to end
// before it asks for its own, which is refused beside one, and for whatever
// holds a sub-page it would put in the trash or take out of it.
const pageHistoryWikiTurnAhead = 10 * time.Second

// restorePageHistoryVersionAs restores a version of a page as what it was, a
// page or a wiki (page_history_restore_wiki.go), and answers once the page is
// that. A change of many pages goes on after the answer's wait, which says it
// is turning, with what the restore has left to do after it.
func (p *pocketBaseYgoPersistence) restorePageHistoryVersionAs(
	ctx context.Context, actorID, pageID, versionID string, input pageHistoryRestoreRequest, names *wikiDatabaseNames,
) (pageHistoryRestoreResponse, error) {
	response, undoes := pageHistoryRestoreResponse{}, false
	// Asked again, it goes on with the change it made before.
	job, ended, err := p.awaitPageHistoryWiki(ctx, actorID, input.RequestID, pageHistoryWikiTurnWait)
	if err != nil {
		return response, err
	}
	if job.ID == "" {
		if err := p.withoutOtherWikiChange(ctx, func() (err error) {
			undoes, err = undoWikiForPageHistory(p.app, actorID, pageID, versionID, input)
			return err
		}); err != nil {
			return response, err
		}
	}
	if undoes {
		if job, ended, err = p.awaitPageHistoryWiki(ctx, actorID, input.RequestID, pageHistoryWikiTurnWait); err != nil {
			return response, err
		}
	}
	if ended && job.Operation == wikiOperationUndo && job.Status == durableJobStatusFailed {
		return response, refuse(errPageHistoryRestoreConflict, "making the wiki a page again stopped with %s, so nothing was restored and the page is the wiki it was", job.ErrorCode)
	}
	if ended {
		// The restore, or what it answered: a wiki undone for it made it. One
		// that has waited long enough for a held sub-page leaves it where it is.
		until := time.Now().Add(pageHistoryWikiTurnAhead)
		if err := p.withoutOtherWikiChange(ctx, func() (err error) {
			by := pageHistoryRestoreBy{Names: names, LeavesHeld: !time.Now().Before(until)}
			response, err = restorePageHistoryVersion(p.app, actorID, pageID, versionID, input, by)
			return err
		}); err != nil {
			return response, err
		}
		response.Receipt.Duplicate = response.Receipt.Duplicate && !undoes
		if job.ID == "" {
			if job, ended, err = p.awaitPageHistoryWiki(ctx, actorID, input.RequestID, pageHistoryWikiTurnWait); err != nil {
				return response, err
			}
		}
	}
	if job.ID != "" {
		page, err := p.app.FindRecordById(pagesCollection, pageID)
		if err != nil {
			return response, err
		}
		if response.Page, err = pageRecordResponseWithWiki(p.app, page); err != nil {
			return response, err
		}
	}
	if !ended {
		response.Turning = true
		if response.Receipt.RequestID == "" {
			frontier, err := pageHistorySnapshotFrontier(p.app, pageID)
			if err != nil {
				return response, err
			}
			response.Receipt = pageHistoryReceiptAt(input.RequestID, versionID, frontier, false)
		}
		p.finishPageHistoryRestoreLater(actorID, pageID, versionID, input)
		return response, nil
	}
	// The page is the version's by now: what stops here is said so, not as a
	// restore that changed nothing.
	left, err := p.finishPageHistoryRestore(ctx, actorID, pageID, versionID, input, job)
	if err != nil {
		return response, fmt.Errorf("%w: %w", errPageHistoryRestoredInPart, err)
	}
	stayed, err := pageHistorySubPagesStayed(p.app, actorID, pageID, versionID, input.RequestID, input.RestoreDatabases)
	if err != nil {
		return response, err
	}
	response.KeptDatabases, response.Kept = left.Sources, append(stayed, left.Kept...)
	if response.TrashedSubPages, err = pageHistoryTrashedSubPages(p.app, actorID, input.RequestID); err != nil {
		return response, err
	}
	response.MovedSubPages, err = pageHistorySubPagesLeft(p.app, pageID, versionID, input.RestoreDatabases)
	return response, err
}

// finishPageHistoryRestore makes what a restore leaves for after the page is
// what the version was, and answers what it left as it is. A repeated request
// makes it again.
func (p *pocketBaseYgoPersistence) finishPageHistoryRestore(
	ctx context.Context, actorID, pageID, versionID string, input pageHistoryRestoreRequest, job storedWikiMutation,
) (pageHistoryRestoreLeft, error) {
	// A version from before 2026-11-21 may hold blocks under a synced
	// copy, which go where they are seen (applyStoredContentGraphMutation).
	p.settleStoredBlocks(pageID)
	// A database page's property values follow its body, as its values
	// route writes them; a repeated request writes them again.
	values, err := p.restoreDatabaseRowPageHistoryValues(ctx, actorID, pageID, versionID, input.RequestID)
	left := pageHistoryRestoreLeft{Kept: values}
	if err != nil || !input.RestoreDatabases {
		return left, err
	}
	// The database of a wiki the restore took back is as the version had it.
	backed := map[string]struct{}{}
	if job.Operation == wikiOperationConvert {
		wiki, err := loadWikiDatabaseOnPage(p.app, job.WorkspaceOwnerID, pageID)
		if err != nil {
			return left, err
		}
		backed = wiki.Sources
	}
	// The databases the page holds take the version's views, properties
	// and rows; a repeated request finishes what one before left.
	databases, err := p.restorePageHistoryDatabaseContents(ctx, actorID, pageID, versionID, input, backed)
	p.notifyJobsAfterCommit()
	return pageHistoryRestoreLeft{Sources: databases.Sources, Kept: append(values, databases.Kept...)}, err
}

// finishPageHistoryRestoreLater makes it once the page's change is done, after
// the restore's answer.
func (p *pocketBaseYgoPersistence) finishPageHistoryRestoreLater(actorID, pageID, versionID string, input pageHistoryRestoreRequest) {
	go runGuarded(p.app, "a restore after its wiki change", func() {
		for ctx := p.shutdownContext; ctx.Err() == nil; {
			job, ended, err := p.awaitPageHistoryWiki(ctx, actorID, input.RequestID, time.Hour)
			if err == nil && !ended {
				continue
			}
			if err == nil && job.Status == durableJobStatusCompleted {
				_, err = p.finishPageHistoryRestore(ctx, actorID, pageID, versionID, input, job)
			}
			if err != nil && ctx.Err() == nil {
				p.app.Logger().Warn("a restore's databases weren't restored after its wiki change", "pageId", pageID, "error", err)
			}
			return
		}
	})
}

// withoutOtherWikiChange asks a restore's step again while a wiki change
// elsewhere in the page's workspace keeps the page from turning, or another
// operation holds one of its sub-pages, for a while.
func (p *pocketBaseYgoPersistence) withoutOtherWikiChange(ctx context.Context, step func() error) error {
	until := time.Now().Add(pageHistoryWikiTurnAhead)
	for {
		// Whether this is the last, by when it begins: a step told to leave
		// what is held by then has begun after it.
		last := !time.Now().Before(until)
		err := step()
		if last || refusalReason(err) != wikiWorkspaceBusyReason && !errors.Is(err, errPageHistorySubPageHeld) {
			return err
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// pageHistoryTrashedSubPages are the sub-pages a restore put in the trash
// (trashPageHistoryLaterSubPages), by the receipts of its changes to them.
func pageHistoryTrashedSubPages(app core.App, actorID, requestID string) ([]string, error) {
	prefix, pageIDs := pageHistoryTrashedSubPageChange(requestID, ""), []string{}
	err := app.DB().NewQuery(`
		SELECT [[page]] FROM {{` + receiptsCollection + `}}
		WHERE [[owner]] = {:owner} AND [[mutation_id]] >= {:from} AND [[mutation_id]] < {:to} ORDER BY [[page]]
	`).Bind(dbx.Params{"owner": actorID, "from": prefix, "to": prefix + "\U0010FFFF"}).Column(&pageIDs)
	return pageIDs, err
}

// pageHistoryTrashedSubPageChange names a restore's change putting a sub-page
// in the trash.
func pageHistoryTrashedSubPageChange(requestID, pageID string) string {
	return "page-history-restore-trash:" + requestID + ":" + pageID
}
