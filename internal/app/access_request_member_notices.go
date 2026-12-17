package app

import (
	"context"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A member's request to add someone reaches the workspace's owners, who
// decide it, in their inbox and by mail, as a page's access request reaches
// its approvers: the owner's inbox shows "〈사람〉 다음 사용자의 추가를
// 요청함 〈주소〉 사용 권한: 워크스페이스 멤버" with 승인, 거부 and 모두 보기
// — before, only
// Settings › 요청 showed it. The notice names the workspace where a page would
// be ("workspace:<id>"), the address as its title and the request's reason as
// its line, and opens Settings › 요청; its inbox row decides it
// (web/src/components/updates/InboxAccessRequest.tsx).

// accessRequestActivityPrefix begins an access request's notice key: a
// page's and a member's request's own key after it, a guest's after
// guestRequestActivityPrefix (access_request_guest_notices.go).
const accessRequestActivityPrefix = "access-request:"

// memberAddRequestsTarget opens Settings › 요청 in the request's workspace.
func memberAddRequestsTarget(app core.App, workspaceID string) string {
	return workspacePath(app, workspaceID, "/settings?section=requests")
}

// notifyMemberAddRequest tells the workspace's owners, but the one asking, of
// a member's request to add someone.
func notifyMemberAddRequest(app core.App, request storedAccessRequest) error {
	return notifyRequestDeciders(app, request, accessRequestActivityPrefix+request.ID,
		func(string) (string, error) { return request.PrincipalID, nil }, request.Message)
}

// notifyRequestDeciders tells the workspace's owners, but the one asking, of
// a request only they decide: a notice naming the workspace, under the key,
// with its title as each owner is to read it (titleTo) and its line, that
// opens Settings › 요청.
func notifyRequestDeciders(app core.App, request storedAccessRequest, activityKey string, titleTo func(userID string) (string, error), line string) error {
	owners := []string{}
	if err := app.DB().NewQuery(`SELECT DISTINCT [[user_id]] FROM (` + workspaceOwnersSQL("{:workspaceId}") + `)
		WHERE [[user_id]]!={:requester} ORDER BY 1`).
		Bind(dbx.Params{"workspaceId": request.WorkspaceID, "requester": request.RequesterID}).Column(&owners); err != nil {
		return err
	}
	if len(owners) == 0 {
		return nil
	}
	now := time.Now().UTC().UnixMilli()
	target := memberAddRequestsTarget(app, request.WorkspaceID)
	projections := make([]productNotificationProjection, 0, len(owners))
	for _, userID := range owners {
		title, err := titleTo(userID)
		if err != nil {
			return err
		}
		projections = append(projections, productNotificationProjection{
			ID: appNoticeID("access-request", request.ID, userID), EventID: appNoticeID("access-request-event", request.ID),
			WorkspaceID: request.WorkspaceID, UserID: userID, ActivityKey: activityKey,
			Kind: "access_request", PageID: workspaceNoticePagePrefix + request.WorkspaceID, ActorID: request.RequesterID,
			Title: title, Preview: line, Target: target, OccurredAt: now, Personal: true,
		})
	}
	for start := 0; start < len(projections); start += databaseRowNotificationBatch {
		if _, err := upsertProductNotifications(context.Background(), app, projections[start:min(start+databaseRowNotificationBatch, len(projections))], now); err != nil {
			return err
		}
	}
	return nil
}

// memberAddRequestNotice says whether a notice is of a member's request to
// add someone: an access request naming the workspace, not a page, nor a
// guest's request (access_request_guest_notices.go).
func memberAddRequestNotice(item storedNotificationEmailItem) bool {
	return item.Kind == "access_request" && strings.HasPrefix(item.PageID, workspaceNoticePagePrefix) &&
		!guestRequestNotice(item.Kind, item.ActivityKey)
}

// memberAddRequestHeadline is a member's request to add someone in words:
// who asked, for whom.
func memberAddRequestHeadline(language, actor, address string) string {
	if language == accountLanguageKo {
		return koreanNoticeSubject(actor) + " " + address + "님을 워크스페이스 멤버로 추가해 달라고 요청했습니다"
	}
	return actor + " asked to add " + address + " as a workspace member"
}
