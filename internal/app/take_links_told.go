package app

import (
	"context"
	"strconv"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/bringin"
)

// takeLinkStoppedNotice leads the activity key of what a link's maker is told
// as it stops for what came to be in its things.
const takeLinkStoppedNotice = "take-link-stopped"

// tellTakeLinkStopped tells a link's maker, once in their inbox, that it gives
// nothing since what it shares changed, and why: someone asked for it, and no
// one was at its window to see. It opens the page, or where its share is.
func tellTakeLinkStopped(app core.App, link storedTakeLink, why takeLinkSaid) {
	inbox, err := personNoticeInbox(app, link.Owner, "")
	// dropped read: a notice only; unread, the window alone says it
	if err != nil || inbox == "" {
		return
	}
	language, err := serverTextLanguage(app, link.Owner, nil)
	// dropped read: words' language only; unread, they are in English
	if err != nil {
		language = accountLanguageEn
	}
	target := "/settings?section=preferences"
	if things, err := link.things(); err == nil && len(things) > 0 && things[0].Kind == bringin.KindPage {
		target = "/pages/" + things[0].ID
	}
	now := time.Now().UnixMilli()
	id := appNoticeID(takeLinkStoppedNotice, link.ID, strconv.FormatInt(now, 10))
	if _, err := upsertProductNotifications(context.Background(), app, []productNotificationProjection{{
		ID: id, EventID: id, WorkspaceID: inbox, UserID: link.Owner, ActivityKey: takeLinkStoppedNotice + ":" + link.ID, Kind: "system",
		Personal: missedInOwnInbox(inbox), PageID: agentNoticePagePrefix + "take-link", Title: link.Title, Preview: why.said(language).Text, Target: target, OccurredAt: now,
	}}, now); err != nil {
		app.Logger().Warn("a take link's maker wasn't told it stopped", "linkId", link.ID, "error", err)
	}
}
