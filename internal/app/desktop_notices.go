package app

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The packaged apps' notifications. The desktop app's menu bar, which has no
// push service, asks while the app runs for the person's personal
// notifications that came since it last asked and are still unread ten
// seconds later, as a browser's push would bring them (comments and
// mentions), worded as those pushes are, with the unread count its icon
// shows; a phone's app asks when the system wakes it. A workspace's newest
// twenty come one by one, and one more notice tells how many more came
// there, to see in the inbox: the computer's browsers leave the
// workspace's notices to the app (desktop_notice_watches.go), so the ones
// past twenty had shown nowhere. Asked so, the other services' notices join
// them in the one list, and what waits unread there joins the count
// (desktop_notice_services.go).

const (
	desktopNoticeWorkspaces = 64
	desktopNoticeLimit      = 20
	// desktopNoticeMoreMost is how far past those the notices are counted.
	desktopNoticeMoreMost = 99
	// desktopNoticeWindow is how many notifications each read goes through.
	desktopNoticeWindow = 100
)

type desktopNotice struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	Body       string `json:"body"`
	URL        string `json:"url"`
	OccurredAt int64  `json:"occurredAt"`
	// The workspace it is in, through which a phone's notification marks it
	// read or archives it.
	WorkspaceID string `json:"workspaceId,omitempty"`
	// The page it is about, which a phone's notification names at its head.
	Place string `json:"place,omitempty"`
	// Where a reply written on a comment's notification goes; none for
	// other notices (desktop_notice_replies.go).
	Reply *desktopNoticeReply `json:"reply,omitempty"`
}

type desktopNoticesResponse struct {
	Notices     []desktopNotice `json:"notices"`
	UnreadCount int             `json:"unreadCount"`
	// What came up to here is answered; the app asks after it next.
	Through int64 `json:"through"`
	// The ask waited for something to say, or would have (desktop_notice_hold.go).
	Held bool `json:"held,omitzero"`
	// What the two say, for whoever reads the answer without the app
	// (2026-11-16: an agent read unreadCount 1 beside no notices as a fault).
	About string `json:"about"`
}

const desktopNoticesAbout = "notices are the unread personal notifications that came after the time asked after (after) and up to through, " +
	"each given once — none when after is left out, as the app starts; a workspace's newest 20 come one by one, and a notice whose id starts " +
	"with more- tells how many more came there (99+ past 99), to see in the inbox; unreadCount is how many unread lines the inbox " +
	"shows in those workspaces, where one page's comments are one line however many came — not how many notifications came. " +
	"A notice's workspaceId is where POST /workspaces/{workspaceId}/notifications/read (mode selected) and …/archive take its id; " +
	"a comment's notice has reply, the comments path a reply goes to with parentId. " +
	"With wait=N, in seconds, 25 at most, and unread=N, the unreadCount answered last, an ask after a time with no notices and that same count " +
	"is answered once something changes for the person, or once it has waited; held says it may wait. " +
	"With services=1 the other services' notices come too (the messenger's, the drive's, installed apps'), as their pushes read, " +
	"the newest 20 and a more- notice; they have no workspaceId, and url opens their place in the service. " +
	"So do those of the inbox of someone in no workspace, with workspaceId own. " +
	"unreadCount then holds what waits unread in those services too, as each badges it (the messenger's Activity, installed apps' cards)."

func registerDesktopNoticeRoutes(event *core.ServeEvent) {
	event.Router.GET(apiRoot+"/account/desktop-notices", listDesktopNoticesRoute)
	event.Router.GET(apiRoot+"/account/desktop-notices/workspaces", listDesktopNoticeWorkspacesRoute)
	event.Router.POST(apiRoot+"/account/desktop-notices/computer", tellDesktopComputerState)
}

func listDesktopNoticesRoute(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	query := event.Request.URL.Query()
	workspaceIDs := query["workspaceId"]
	// Without a time to ask after, the app is starting: it hears where to
	// begin and the unread count, and nothing that came before.
	after := int64(-1)
	if raw := query.Get("after"); raw != "" {
		parsed, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || parsed < 0 {
			return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, "The time to ask after is not a time.")
		}
		after = parsed
	}
	// The services' notices come in an ask that names services=1, with
	// workspaces or none (desktop_notice_services.go).
	services := query.Get("services") == "1"
	if len(workspaceIDs) == 0 && !services || len(workspaceIDs) > desktopNoticeWorkspaces {
		// None named is told by the operation's query (api_error_details.go), with any name it doesn't read.
		if len(workspaceIDs) > 0 {
			apiErrorAboutOnly(event, nil, apiErrorField{Name: "?workspaceId", Problem: "more than 64 named"})
		}
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput,
			"Check ?workspaceId: name one to 64 workspaces, the parameter once for each (?workspaceId=…&workspaceId=…), or none with ?services=1.")
	}
	language, err := serverTextLanguage(event.App, user.Id, event.Request)
	if err != nil {
		return err
	}
	inboxes := workspaceIDs
	settledOwnNotices(event.App, user.Id)
	if services {
		// The person's own inbox is no workspace's to name (notification_own_inbox.go).
		inboxes = append(slices.Clone(workspaceIDs), ownNoticeInbox)
	}
	mark, asked := desktopComputerMark(query.Get("computer")), false
	read := func(now time.Time) (desktopNoticesResponse, error) {
		response, err := readDesktopNoticesAsked(event.Request.Context(), event.App, user.Id, language, inboxes, services, after, now)
		if err != nil || asked {
			return response, err
		}
		asked = true
		// The desktop app names the computer it asks from, so that computer's
		// browsers leave these workspaces' notices to it (desktop_notice_watches.go),
		// and the services' when it asks for them.
		desktopNoticeWatchesOf(event.App).note(user.Id, mark, workspaceIDs, now)
		if services {
			desktopNoticeWatchesOf(event.App).noteServices(user.Id, mark, now)
		}
		return response, nil
	}
	// One with nothing to say may wait for it (desktop_notice_hold.go).
	hold := desktopNoticeHoldOf(query.Get("wait"), query.Get("unread"))
	response, err := holdDesktopNotices(event, user.Id, hold, read)
	if errors.Is(err, errDesktopNoticesBusy) {
		return serverBusy(event)
	}
	if err != nil {
		return notificationInboxAPIError(event, err)
	}
	return event.JSON(http.StatusOK, response)
}

// readDesktopNoticesAsked is what an ask is answered: the documents' notices
// and count, and the other services' where it asks for them.
func readDesktopNoticesAsked(
	ctx context.Context, app core.App, userID, language string, inboxes []string, services bool, after int64, now time.Time,
) (desktopNoticesResponse, error) {
	response, err := readDesktopNotices(ctx, app, userID, language, inboxes, after, now)
	if err != nil || !services {
		return response, err
	}
	unread, err := desktopServiceUnread(ctx, app, userID)
	if err != nil {
		return response, err
	}
	response.UnreadCount += unread
	if after < 0 {
		return response, nil
	}
	notices, err := desktopServiceNotices(ctx, app, userID, language, after, response.Through, now)
	response.Notices = append(response.Notices, notices...)
	return response, err
}

func readDesktopNotices(
	ctx context.Context,
	app core.App,
	userID string,
	language string,
	workspaceIDs []string,
	after int64,
	now time.Time,
) (desktopNoticesResponse, error) {
	due := now.Add(-webPushDelay).UnixMilli()
	response := desktopNoticesResponse{Notices: []desktopNotice{}, Through: due, About: desktopNoticesAbout}
	shown := []storedNotificationEmailItem{}
	workspaceOf := map[string]string{}
	more := []desktopNotice{}
	seen := map[string]bool{}
	for _, raw := range workspaceIDs {
		workspaceID := strings.TrimSpace(raw)
		if workspaceID == "" || seen[workspaceID] {
			continue
		}
		seen[workspaceID] = true
		// The unread count the inbox shows, personal notifications only.
		unread, err := notificationUnreadCount(app, userID, workspaceID, true)
		if isPermissionDenied(err) {
			// A workspace the person can no longer read tells them nothing,
			// and keeps the others' notices coming.
			continue
		}
		if err != nil {
			return response, err
		}
		response.UnreadCount += unread
		if after < 0 {
			continue
		}
		opened, past, err := desktopNoticesOpen(app, userID, workspaceID, after, due)
		if err != nil {
			return response, err
		}
		shown = append(shown, opened...)
		for _, item := range opened {
			workspaceOf[item.ID] = workspaceID
		}
		if past.count > 0 {
			more = append(more, desktopNoticesMore(language, past))
		}
	}
	if len(shown) == 0 {
		response.Notices = append(response.Notices, more...)
		return response, nil
	}
	notificationEmailItemsAsRead(app, userID, shown)
	actors, err := loadNotificationEmailActors(app, userID, language, shown)
	if err != nil {
		return response, err
	}
	replies, err := desktopNoticeReplies(app, userID, shown)
	if err != nil {
		return response, err
	}
	screens, location := personLanguageCodeIn(ctx, app, userID), accountLocation(app, userID)
	for _, item := range shown {
		notice := desktopNotice{
			ID:          item.ID,
			Title:       notificationEmailHeadline(language, item, notificationEmailItemActor(language, actors, item)),
			Body:        noticeBody(item, language, screens, location, now),
			URL:         pagesAddressForApps(item.Target),
			OccurredAt:  item.OccurredAt,
			WorkspaceID: workspaceOf[item.ID],
			Place:       notificationEmailTitle(language, item),
		}
		if reply, ok := replies[item.ID]; ok {
			notice.Reply = &reply
		}
		response.Notices = append(response.Notices, notice)
	}
	response.Notices = append(response.Notices, more...)
	noteWordsGiven(app, contentReaderOf(app, userID), shown, func(item storedNotificationEmailItem) (string, string) { return item.PageID, item.Preview })
	return response, nil
}

// desktopNoticesPast are a workspace's notices past those an answer gives:
// how many (desktopNoticeMoreMost+1 for more than that), and the newest.
type desktopNoticesPast struct {
	count  int
	newest storedNotificationEmailItem
}

// desktopNoticesMore is the notice that tells of them. It opens the
// person's Leafen, the inbox a press away, and keeps one ID for the same
// ones however many asks bring it, so it shows once.
func desktopNoticesMore(language string, past desktopNoticesPast) desktopNotice {
	count, korean := strconv.Itoa(past.count), "새 알림 "+strconv.Itoa(past.count)+"개가 더 있습니다"
	if past.count > desktopNoticeMoreMost {
		count, korean = strconv.Itoa(desktopNoticeMoreMost)+"+", "새 알림이 "+strconv.Itoa(desktopNoticeMoreMost)+"개 넘게 더 있습니다"
	}
	notice := desktopNotice{ID: "more-" + past.newest.ID, Title: count + " more new notifications",
		Body: "See them in your inbox.", URL: "/", OccurredAt: past.newest.OccurredAt}
	if language == accountLanguageKo {
		notice.Title, notice.Body = korean, "받은편지함에서 볼 수 있습니다."
	}
	return notice
}

// desktopNoticesOpen are a workspace's newest unread personal notices that
// came after and up to due, at most desktopNoticeLimit of those whose
// subject the person still opens, and the ones past them: read a window at a
// time past the ones they no longer open, which take no place of the rest
// and aren't counted.
func desktopNoticesOpen(app core.App, userID, workspaceID string, after, due int64) ([]storedNotificationEmailItem, desktopNoticesPast, error) {
	shown, past := []storedNotificationEmailItem{}, desktopNoticesPast{}
	cursorAt, cursorID := int64(0), ""
	for {
		rows := []storedNotificationEmailItem{}
		if err := app.DB().NewQuery(`
			SELECT [[id]], [[kind]], [[activity_key]], [[page_id]], [[block_id]], [[comment_id]], [[actor_id]], [[title]], [[preview]],
				[[preview_spans]], [[target]], [[occurred_at]], [[read_at]], [[archived_at]], [[actor_connection]]
			FROM {{leafen_notifications}}
			INDEXED BY [[idx_leafen_notifications_user_activity]]
			WHERE [[workspace_id]] = {:workspaceId} AND [[user_id]] = {:userId}
				AND [[occurred_at]] > {:after} AND [[occurred_at]] <= {:due}
				AND ({:cursorId} = '' OR [[occurred_at]] < {:cursorAt} OR ([[occurred_at]] = {:cursorAt} AND [[id]] < {:cursorId}))
				AND [[read_at]] = 0 AND [[archived_at]] = 0 AND ` + personInboxSQL("") + `
			ORDER BY [[occurred_at]] DESC, [[id]] DESC
			LIMIT {:limit}
		`).Bind(dbx.Params{
			"workspaceId": workspaceID, "userId": userID, "after": after, "due": due,
			"cursorAt": cursorAt, "cursorId": cursorID, "limit": desktopNoticeWindow,
		}).All(&rows); err != nil {
			return nil, past, err
		}
		if len(rows) == 0 {
			return shown, past, nil
		}
		notices := make([]notificationSubjectRef, 0, len(rows))
		for _, row := range rows {
			notices = append(notices, notificationSubjectRef{ID: row.ID, PageID: row.PageID, Target: row.Target})
		}
		open, err := shownNotificationSubjects(app, userID, workspaceID, notices)
		if err != nil {
			return nil, past, err
		}
		for index, row := range rows {
			switch {
			case !open[index]:
			case len(shown) < desktopNoticeLimit:
				shown = append(shown, row)
			case past.count == 0:
				past = desktopNoticesPast{count: 1, newest: row}
			case past.count > desktopNoticeMoreMost:
				return shown, past, nil
			default:
				past.count++
			}
		}
		if len(rows) < desktopNoticeWindow {
			return shown, past, nil
		}
		last := rows[len(rows)-1]
		cursorAt, cursorID = last.OccurredAt, last.ID
	}
}
