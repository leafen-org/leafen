package app

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a workspace's owner changes in its content (administrator_
// workspace_content.go): a page put in the trash or permanently deleted, by
// their authority, and kept in their organization's audit log.

const administratorContentDeleteAdvances = 32

type administratorContentActionInput struct {
	RequestID string `json:"requestId"`
}

// administratorContentPage is a workspace's page its owner acts on here: one
// of the workspace's own pages, not a database item, which goes with its
// database's page, nor another member's own private page.
func administratorContentPage(event *core.RequestEvent, workspace administratorContentWorkspace) (*core.Record, bool) {
	page, err := event.App.FindRecordById(pagesCollection, strings.TrimSpace(event.Request.PathValue("pageId")))
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (page.GetString("workspace") != workspace.ID ||
		page.GetString("owner") != workspace.OwnerID || page.GetBool("notion_import_staging"))) {
		_ = apiError(event, http.StatusNotFound, errorCodePageNotFound, "Page not found.")
		return nil, false
	}
	if err != nil {
		_ = administratorContentError(event, err, "page")
		return nil, false
	}
	if isDatabaseRowPageRecord(page) {
		_ = apiError(event, http.StatusBadRequest, errorCodeInvalidInput, "A database item goes with its database's page.")
		return nil, false
	}
	var memberPrivate bool
	if err := event.App.DB().NewQuery(`SELECT ` + workspaceContentMemberPrivateSQL + ` FROM {{leafen_pages}} [[page]] WHERE [[page]].[[id]] = {:pageId}`).
		Bind(dbx.Params{"pageId": page.Id, "workspaceId": workspace.ID, "personId": workspace.PersonID}).Row(&memberPrivate); err != nil {
		_ = administratorContentError(event, err, "page")
		return nil, false
	}
	if memberPrivate {
		_ = apiError(event, http.StatusNotFound, errorCodePageNotFound, "Page not found.")
		return nil, false
	}
	return page, true
}

// trashAdministratorWorkspacePage puts a page, and the pages under it, in
// the workspace's trash, where its owner can restore it. A page already
// there, itself or with a page above it, stays as it is: sent there on its
// own, a sub-page would stay behind when the page above it came back.
func trashAdministratorWorkspacePage(event *core.RequestEvent) error {
	actorID, workspace, ok := workspaceContentRequest(event)
	if !ok {
		return nil
	}
	page, ok := administratorContentPage(event, workspace)
	if !ok {
		return nil
	}
	trashed, err := pageInTrashPath(event.App, page.Id)
	if err != nil {
		return administratorContentError(event, err, "trash")
	}
	if !trashed {
		input := normalizePageMetadataInput(pageMetadataInput{
			Title: page.GetString("title"), ParentID: page.GetString("parent_id"), InTrash: true,
			MutationID: "workspace-content-trash:" + newDiagnosticReference(), BaseCursor: page.GetInt("cursor"),
		})
		_, status, err := applyPageMetadata(event.App, workspace.PersonID, page.Id, input, pageMetadataRequestHash(page.Id, input))
		if err != nil {
			return administratorContentError(event, err, "trash")
		}
		if status == pageMetadataCursorConflict {
			return apiError(event, http.StatusConflict, errorCodeGraphPageCursorConflict, "The page changed. Try again.")
		}
		if status != pageMetadataApplied {
			// As the page's own route says it to its workspace's owner: a page an
			// operation holds a while is busy (page_metadata_held.go).
			return answerPageMetadataRefused(event, workspace.PersonID, page.Id, status)
		}
	}
	if err := recordWorkspaceContentEvent(event.App, workspace, actorID, administratorContentTrashPage,
		"page", page.Id, workspace.titleAsRead(event.App, page.Id, page.GetString("title"))); err != nil {
		return administratorContentError(event, err, "record")
	}
	return event.JSON(http.StatusOK, administratorWorkspaceActionResult{Status: "trashed"})
}

// deleteAdministratorWorkspacePage permanently deletes a page in the trash
// and the pages under it, unless a legal hold keeps them. A deletion that
// takes longer goes on with the same request ID.
func deleteAdministratorWorkspacePage(roomInvalidator workspaceRoomInvalidator) func(*core.RequestEvent) error {
	return func(event *core.RequestEvent) error {
		actorID, workspace, ok := workspaceContentRequest(event)
		if !ok {
			return nil
		}
		input := administratorContentActionInput{}
		if err := event.BindBody(&input); err != nil || strings.TrimSpace(input.RequestID) == "" ||
			len([]rune(input.RequestID)) > maxPagePermanentDeleteRequestIDRunes {
			return pagePermanentDeleteError(event, refuse(errPagePermanentDeleteInvalid, "%s",
				firstNonempty(requestBodyProblem("permanent deletion", err), newIDProblem("requestId", strings.TrimSpace(input.RequestID), maxPagePermanentDeleteRequestIDRunes))), "administrator-validate")
		}
		page, ok := administratorContentPage(event, workspace)
		if !ok {
			return nil
		}
		requestID := "workspace-content:" + strings.TrimSpace(input.RequestID)
		subject := personAccessSubject(workspace.PersonID)
		// The legal holds of the page's tree are read once, before any write
		// (page_permanent_delete_legal_holds.go).
		judgement, err := judgePageTreeHoldsBefore(event.App, subject, page.Id, requestID)
		if err != nil {
			return pagePermanentDeleteError(event, err, "administrator-holds")
		}
		// A key's call asks its person only for a deletion that would start
		// (user_key_acting_ask.go).
		if err := rehearseBeforeAsking(event, func(txApp core.App) error {
			_, err := admitJudgedPagePermanentDelete(txApp, subject, page.Id, requestID, judgement)
			return err
		}); err != nil {
			return pagePermanentDeleteError(event, err, "administrator-admit")
		}
		if asked, err := askBeforeActing(event); asked {
			return err
		}
		admission, err := admitJudgedPagePermanentDelete(event.App, subject, page.Id, requestID, judgement)
		if err != nil {
			return pagePermanentDeleteError(event, err, "administrator-admit")
		}
		if admission.Admitted {
			if err := recordWorkspaceContentEvent(event.App, workspace, actorID, administratorContentDeletePage,
				"page", page.Id, workspace.titleAsRead(event.App, page.Id, page.GetString("title"))); err != nil {
				return administratorContentError(event, err, "record")
			}
		}
		job := admission.Job
		if job.Status != pagePermanentDeleteStatusCompleted {
			if err := invalidatePermanentPageRooms(roomInvalidator, job.WorkspaceID); err != nil {
				return pagePermanentDeleteError(event, errors.Join(errPagePermanentDeleteUnavailable, err), "administrator-invalidate")
			}
			for advance := 0; advance < administratorContentDeleteAdvances && job.Status != pagePermanentDeleteStatusCompleted; advance++ {
				if job, err = advancePagePermanentDelete(event.App, job.ID); err != nil {
					return pagePermanentDeleteError(event, err, "administrator-advance")
				}
			}
		}
		status := "deleting"
		if job.Status == pagePermanentDeleteStatusCompleted {
			status = "deleted"
		}
		return event.JSON(http.StatusOK, administratorWorkspaceActionResult{Status: status})
	}
}
