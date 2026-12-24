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
// fence, and tells who started it.
func failWorkspaceMove(app core.App, workspaceID, actorID, movedTo, step, errorCode string) {
	if err := setWorkspaceMove(app, workspaceID, actorID, movedTo, workspaceMoveFailed, step, errorCode, nil); err != nil {
		app.Logger().Warn("workspace move: couldn't keep that it stopped", "workspaceId", workspaceID, "error", err)
		return
	}
	noticeWorkspaceMove(app, workspaceID, actorID, "failed", func(language string) (string, string) {
		return workspaceMoveFailedWords(language, false)
	})
}

// noticeWorkspaceMove tells who started a move, in their inbox, how it
// stands: what it opens is the move's part of the workspace's settings.
func noticeWorkspaceMove(app core.App, workspaceID, actorID, kind string, words func(language string) (string, string)) {
	now := time.Now().UnixMilli()
	language, err := serverTextLanguage(app, actorID, nil)
	if err == nil {
		title, line := words(language)
		stamp := strconv.FormatInt(now, 10)
		_, err = upsertProductNotifications(context.Background(), app, []productNotificationProjection{{
			ID: appNoticeID("workspace-move-"+kind, workspaceID, stamp), EventID: appNoticeID("workspace-move-"+kind+"-event", workspaceID, stamp),
			WorkspaceID: workspaceID, UserID: actorID, ActivityKey: workspaceMoveNoticeActivityPrefix(kind) + workspaceID + ":" + stamp, Kind: "system",
			PageID: workspaceNoticePagePrefix + workspaceID, Title: title, Preview: line,
			Target: workspacePath(app, workspaceID, workspaceMoveSettingsPlace), OccurredAt: now, Personal: true,
		}}, now)
	}
	if err != nil {
		app.Logger().Warn("workspace move: a notice of it couldn't be kept", "workspaceId", workspaceID, "kind", kind, "error", err)
	}
}

// workspaceMoveUnheardWords is a move whose new server doesn't answer, as
// its notice says it.
func workspaceMoveUnheardWords(language string) (string, string) {
	if language == accountLanguageKo {
		return "워크스페이스를 옮기던 새 서버가 답하지 않습니다", "이미 그곳에 들어갔을 수 있습니다. 눌러서 확인하는 방법을 보고, 어디에서 쓸지 정하세요."
	}
	return "The server your workspace was moving to isn’t answering", "It may already be there. Open this to see how to check, and say where it goes on."
}

// workspaceMoveApartWords is a workspace found on both servers, as its
// notice says it.
func workspaceMoveApartWords(language string) (string, string) {
	if language == accountLanguageKo {
		return "워크스페이스가 두 서버에 모두 있습니다", "두 곳에서 따로 변경을 받고 있었습니다. 눌러서 무엇이 바뀌었는지 보고, 어디에서 쓸지 정하세요."
	}
	return "Your workspace is on both servers", "Each has been taking changes of its own. Open this to see what changed, and say where it goes on."
}

// workspaceMoveFailedWords is a stopped move as its notice says it, where it
// was sent from or, arriving, where it was coming in.
func workspaceMoveFailedWords(language string, arriving bool) (string, string) {
	if language == accountLanguageKo {
		if arriving {
			return "다른 서버에서 옮겨 오던 워크스페이스를 가져오지 못했습니다", "눌러서 까닭과 다시 하는 방법을 볼 수 있습니다."
		}
		return "워크스페이스를 다른 서버로 옮기지 못했습니다", "눌러서 까닭과 다시 하는 방법을 볼 수 있습니다."
	}
	if arriving {
		return "The workspace moving here from another server didn’t arrive", "Open it to see why and how to try again."
	}
	return "Your workspace didn’t move to the other server", "Open it to see why and how to try again."
}
