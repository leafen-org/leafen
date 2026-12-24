package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/url"
	"strconv"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An export or an import goes on on the server when its window closes or its
// tab goes, and its window was the only place that said it ended (2026-12-09:
// a workspace export left running ended with no word anywhere; its file showed
// only once the export window was opened again), where a person expects to
// hear of the end of an export with its subpages, or an import's end or its
// trouble. Leafen tells
// the person in their inbox — by push too, and by mail where the server sends
// it, as an unread notice goes (notification_delivery.go) — once the job ends,
// made or stopped; one cancelled says nothing.
//
// Told are the exports a person asked for whose window says so (an export of
// the workspace, or of a page with its subpages — an archive carries them
// always) and the imports the settings' "완료됨" lists. A workspace move's
// bundle, the Notion admin API's export and a batch's single files are parts
// of something else; a Notion migration says its own (notion_migration_notices.go).

const jobEndedActivityPrefix = "job-ended:"

// jobEndNoticeExportParam is the address's mark that opens an export's window
// with its file (FinishedExportDialog).
const jobEndNoticeExportParam = "export"

// tellJobEnded tells a person of their export or import that has just ended,
// once for that end: settled again, it says nothing new, and its notice keeps
// whether it was read.
func tellJobEnded(app core.App, jobID string) error {
	var job storedJob
	err := app.DB().NewQuery(`
		SELECT [[id]], [[owner]], [[workspace_id]], [[kind]], [[page_id]], [[status]], [[error_code]],
			[[payload_json]], [[created]], [[updated]]
		FROM {{leafen_jobs}}
		WHERE [[id]] = {:id} AND [[kind]] IN ({:export}, {:import}) AND [[status]] IN ('completed', 'failed')
	`).Bind(dbx.Params{"id": jobID, "export": workspaceExportJobKind, "import": workspaceImportJobKind}).One(&job)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	language, err := serverTextLanguage(app, job.Owner, nil)
	if err != nil {
		return err
	}
	var notice productNotificationProjection
	var told bool
	if job.Kind == workspaceExportJobKind {
		notice, told, err = exportEndNotice(app, job, language)
	} else {
		notice, told, err = importEndNotice(app, job, language)
	}
	if err != nil || !told {
		return err
	}
	stamp := strconv.FormatInt(job.Updated, 10)
	notice.ID = appNoticeID("job-ended", job.ID, job.Status, stamp)
	notice.EventID = appNoticeID("job-ended-event", job.ID, job.Status, stamp)
	notice.WorkspaceID, notice.UserID, notice.Kind, notice.Personal = job.WorkspaceID, job.Owner, "system", true
	notice.ActivityKey = jobEndedActivityPrefix + job.ID + ":" + job.Status + ":" + stamp
	notice.OccurredAt = job.Updated
	_, err = upsertProductNotifications(context.Background(), app, []productNotificationProjection{notice}, job.Updated)
	return err
}

// exportEndNotice is an ended export's notice: it opens the export's window
// over the page it exported, or over the workspace's start, with its file.
func exportEndNotice(app core.App, job storedJob, language string) (productNotificationProjection, bool, error) {
	payload := workspaceExportJobPayload{}
	if err := json.Unmarshal([]byte(job.PayloadJSON), &payload); err != nil || !workspaceExportToldWhenEnded(payload) {
		return productNotificationProjection{}, false, nil
	}
	pageID := ""
	switch payload.Scope.Kind {
	case workspaceExportScopePage:
		pageID = payload.Scope.TargetID
	case workspaceExportScopeDatabase:
		// dropped read: names the database's page only; unread, the notice names the workspace
		_, _ = queryRow(app.DB().NewQuery(`SELECT [[page_id]] FROM {{leafen_data_sources}} WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"id": payload.Scope.TargetID}), &pageID)
	}
	path, noticePage := "/", workspaceNoticePagePrefix+job.WorkspaceID
	if pageID != "" {
		opened, err := pageNotificationTarget(app, pageID)
		if err != nil {
			return productNotificationProjection{}, false, err
		}
		if opened != "" {
			path, noticePage = opened, pageID
		}
	}
	title, line := exportEndWords(language, job.Status == durableJobStatusCompleted,
		payload.Scope.Kind == workspaceExportScopeWorkspace, payload.Format)
	return productNotificationProjection{
		PageID: noticePage, Title: title, Preview: line,
		Target: workspacePath(app, job.WorkspaceID, withAddressValue(path, jobEndNoticeExportParam, job.ID)),
	}, true, nil
}

// workspaceExportToldWhenEnded says whether a person hears of an export's
// end: one they asked for that carries more than a page.
func workspaceExportToldWhenEnded(payload workspaceExportJobPayload) bool {
	return payload.TellWhenEnded && (payload.Scope.Kind == workspaceExportScopeWorkspace ||
		payload.Options.IncludeSubpages || payload.Format == workspaceExportFormatPageNativeArchive)
}

// importEndNotice is an ended import's notice: a made one opens what it
// brought; one that stopped, the import settings, which say why. A workspace
// moving here says it stopped, not that it is in (workspace_move_failed_notice.go).
func importEndNotice(app core.App, job storedJob, language string) (productNotificationProjection, bool, error) {
	payload := workspaceImportJobPayload{}
	if err := json.Unmarshal([]byte(job.PayloadJSON), &payload); err != nil || payload.BatchJobID != "" {
		return productNotificationProjection{}, false, nil
	}
	done := job.Status == durableJobStatusCompleted
	if payload.History != nil || payload.MoveAccess != nil {
		title, line := workspaceMoveFailedWords(language, true)
		return productNotificationProjection{
			PageID: workspaceNoticePagePrefix + job.WorkspaceID, Title: title, Preview: line,
			Target: workspacePath(app, job.WorkspaceID, workspaceMoveSettingsPlace),
		}, !done, nil
	}
	path, noticePage := "/settings?section=import", workspaceNoticePagePrefix+job.WorkspaceID
	if pageID := workspaceImportPrimaryRootPageID(payload); done && pageID != "" {
		opened, err := pageNotificationTarget(app, pageID)
		if err != nil {
			return productNotificationProjection{}, false, err
		}
		if opened != "" {
			path, noticePage = opened, pageID
		}
	}
	title, line := importEndWords(language, done)
	return productNotificationProjection{
		PageID: noticePage, Title: title, Preview: line, Target: workspacePath(app, job.WorkspaceID, path),
	}, true, nil
}

// withAddressValue is an address with one more value in its query.
func withAddressValue(path, name, value string) string {
	parsed, err := url.Parse(path)
	if err != nil {
		return path
	}
	query := parsed.Query()
	query.Set(name, value)
	parsed.RawQuery = query.Encode()
	return parsed.String()
}

// exportEndWords is an export's end as its notice says it.
func exportEndWords(language string, done, workspace bool, format string) (string, string) {
	name := exportFormatName(language, format)
	if language == accountLanguageKo {
		switch {
		case done && workspace:
			return "워크스페이스 내보내기를 마쳤습니다", "눌러서 " + name + " 파일을 다운로드하세요."
		case done:
			return "내보내기를 마쳤습니다", "눌러서 " + name + " 파일을 다운로드하세요."
		}
		return "내보내기를 끝내지 못했습니다", "눌러서 까닭을 볼 수 있습니다."
	}
	switch {
	case done && workspace:
		return "Your workspace export is ready", "Open it to download the " + name + " file."
	case done:
		return "Your export is ready", "Open it to download the " + name + " file."
	}
	return "Your export didn’t finish", "Open it to see why."
}

// exportFormatName is a format as the export window names it.
func exportFormatName(language, format string) string {
	switch format {
	case workspaceExportFormatHTML:
		return "HTML"
	case workspaceExportFormatMarkdownCSV:
		return "Markdown & CSV"
	case workspaceExportFormatPrintHTML:
		return "PDF"
	case workspaceExportFormatDatabaseCSV:
		return "CSV"
	case workspaceExportFormatPageMarkdown, workspaceExportFormatNotionMarkdown:
		return "Markdown"
	}
	if language == accountLanguageKo {
		return "리펜 아카이브"
	}
	return "Leafen archive"
}

// importEndWords is an import's end as its notice says it.
func importEndWords(language string, done bool) (string, string) {
	if language == accountLanguageKo {
		if done {
			return "가져오기를 마쳤습니다", ""
		}
		return "가져오기를 끝내지 못했습니다", "설정의 가져오기에서 까닭을 볼 수 있습니다."
	}
	if done {
		return "Your import is done", ""
	}
	return "Your import didn’t finish", "Settings → Import says why."
}
