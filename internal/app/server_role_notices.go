package app

import (
	"context"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Someone the server's owner makes a server administrator, or hands the
// server's ownership to, hears of it in their own inbox, naming the owner:
// they answer for every account, page and backup from then on, and nothing
// else told them. It is said of the role they have now, once for each role,
// and goes unsaid once the role does: an administrator removed again, as when
// it was given by mistake, is left no notice of it, and no mail or push of it
// still on its way.

const (
	serverAdministratorActivityPrefix = "server-administrator:"
	serverOwnerActivityPrefix         = "server-owner:"
	// serverRoleNoticePage is what these notices are about in place of a page,
	// and serverRoleNoticeTarget where one opens: the server's people.
	serverRoleNoticePage   = agentNoticePagePrefix + "server-role"
	serverRoleNoticeTarget = "/server/users"
)

// tellServerRole puts in someone's inbox that the actor gave them a role on
// the server (prefix), in the change's own transaction. One of the same role
// given before goes, whichever inbox it lay in.
func tellServerRole(app core.App, prefix, actorID, userID string) error {
	if err := untellServerRole(app, prefix, userID); err != nil {
		return err
	}
	inbox, err := personNoticeInbox(app, userID, "")
	if err != nil {
		return err
	}
	// Its own each time, as its mail and push are kept by it.
	now := time.Now().UTC().UnixMilli()
	id := appNoticeID("server-role", prefix, userID, strconv.FormatInt(now, 10))
	_, err = upsertProductNotifications(context.Background(), app, []productNotificationProjection{{
		ID: id, EventID: id, WorkspaceID: inbox, UserID: userID, ActivityKey: prefix + userID, Kind: "system", ActorID: actorID,
		PageID: serverRoleNoticePage, Target: serverRoleNoticeTarget, OccurredAt: now, Personal: missedInOwnInbox(inbox),
	}}, now)
	return err
}

// untellServerRole takes such a notice away with the role, from an inbox open
// on a screen too.
func untellServerRole(app core.App, prefix, userID string) error {
	const where = ` WHERE [[page_id]] = {:page} AND [[user_id]] = {:userId} AND [[activity_key]] = {:activityKey}`
	params := dbx.Params{"page": serverRoleNoticePage, "userId": userID, "activityKey": prefix + userID}
	inboxes := []string{}
	if err := app.DB().NewQuery(`SELECT DISTINCT [[workspace_id]] FROM {{leafen_notifications}}` + where).
		Bind(params).Column(&inboxes); err != nil || len(inboxes) == 0 {
		return err
	}
	if _, err := app.DB().NewQuery(`DELETE FROM {{leafen_notifications}}` + where).Bind(params).Execute(); err != nil {
		return err
	}
	noticed := make(map[[2]string]struct{}, len(inboxes))
	for _, inbox := range inboxes {
		noticed[[2]string{inbox, userID}] = struct{}{}
	}
	noteWorkspaceNotices(app, noticed)
	return nil
}

// serverRoleNoticeHeadline is what such a notice says.
func serverRoleNoticeHeadline(ko bool, activityKey, actor string) string {
	owner := strings.HasPrefix(activityKey, serverOwnerActivityPrefix)
	switch {
	case owner && ko:
		return koreanNoticeSubject(actor) + " 이 서버의 소유자를 회원님에게 넘겼습니다"
	case owner:
		return actor + " handed the ownership of this server to you"
	case ko:
		return koreanNoticeSubject(actor) + " 회원님을 이 서버의 관리자로 지정했습니다"
	}
	return actor + " made you an administrator of this server"
}
