package app

import (
	"context"
	"strconv"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A workspace's move goes on for a long time once its window closes, so the
// person who started it, and on the new server the one who opened its code,
// hear in their inbox that it stopped: the notice opens the move's part of the
// workspace's settings, which says why and how to try again. One that moved
// needs none: the workspace itself says where it went, and there it is. One
// whose end isn't known, or found in both places, needs its owner's word
// (workspace_move_unheard.go).

const workspaceMoveSettingsPlace = "/settings?section=general&part=move"

func workspaceMoveNoticeActivityPrefix(kind string) string { return "workspace-move-" + kind + ":" }

// failWorkspaceMove ends a move this server sends as failed, lifting its
// fence, and tells who started it; its report, when there is one, says what
// didn't arrive (workspace_move_compared.go).
func failWorkspaceMove(app core.App, workspaceID, actorID, movedTo, step, errorCode string, report any) {
	if err := setWorkspaceMove(app, workspaceID, actorID, movedTo, workspaceMoveFailed, step, errorCode, report); err != nil {
		app.Logger().Warn("workspace move: couldn't keep that it stopped", "workspaceId", workspaceID, "error", err)
		return
	}
	noticeWorkspaceMove(app, workspaceID, actorID, "failed", saysMoveFailed, saysMoveFailedLine)
}

// noticeWorkspaceMove tells who started a move, in their inbox, how it
// stands: what it opens is the move's part of the workspace's settings.
func noticeWorkspaceMove(app core.App, workspaceID, actorID, kind string, title, line saidWords) {
	now := time.Now().UnixMilli()
	language, err := serverTextLanguage(app, actorID, nil)
	if err == nil {
		stamp := strconv.FormatInt(now, 10)
		_, err = upsertProductNotifications(context.Background(), app, []productNotificationProjection{productNotificationProjection{
			ID: appNoticeID("workspace-move-"+kind, workspaceID, stamp), EventID: appNoticeID("workspace-move-"+kind+"-event", workspaceID, stamp),
			WorkspaceID: workspaceID, UserID: actorID, ActivityKey: workspaceMoveNoticeActivityPrefix(kind) + workspaceID + ":" + stamp, Kind: "system",
			PageID: workspaceNoticePagePrefix + workspaceID,
			Target: workspacePath(app, workspaceID, workspaceMoveSettingsPlace), OccurredAt: now, Personal: true,
		}.saying(language, title, line, moveSource{})}, now)
	}
	if err != nil {
		app.Logger().Warn("workspace move: a notice of it couldn't be kept", "workspaceId", workspaceID, "kind", kind, "error", err)
	}
}
