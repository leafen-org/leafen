package app

import (
	"errors"
	"net/url"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Opening a page reads the notices of its own discussions — an inbox line of
// a page comment, or of a mention in one, is read once its page is opened
// by its address, the inbox not used: a
// page's own discussions show at its top as it opens, so their notices have
// been seen however the page was reached — a mail's link, the sidebar, its
// address, a phone app's notice. A discussion on words of the page or on a
// database page's property is opened on its own, and an inbox line holding
// one of its notices stays unread whole (a line of a comment on words and a
// page comment, "토론 2건", stays unread after the page is opened, as do the
// same page's suggestion and a row's discussion). A line is the inbox's
// (notificationGroupBefore);
// the notices read are those the person may see now (shownNotificationSubjects).
//
// Their discussions stay unread as they were: how far someone has read a
// discussion is kept apart from its notices (opening or reloading the page,
// or seeing a discussion on it, leaves its "New" and its dot), so a notice read by its page's opening is
// marked so (read_on_open) and still counts as unread where a discussion
// falls back on its notices (commentNoticesFor). Reading it in the inbox, or
// marking it unread, takes the mark off.
//
// The notices are chosen before the visit is written, on a reading
// connection, from the person's unread notices of that page alone
// (pageNoticesUnreadIndex) however many there are, and every line is judged
// whole; the visit's write only marks those chosen that are still unread.

// pageCommentNoticesWindow is how many unread notices one read takes.
const pageCommentNoticesWindow = 500

// pageNoticesUnreadIndex holds a person's unread notices in the inbox by the
// page each opens (notificationLogicalPageSQL), newest last.
const pageNoticesUnreadIndex = "idx_leafen_notifications_unread_page"

// pageVisitNotice is an unread notice of a comment on the opened page.
type pageVisitNotice struct {
	ID         string `db:"id"`
	Kind       string `db:"kind"`
	PageID     string `db:"page_id"`
	CommentID  string `db:"comment_id"`
	Target     string `db:"target"`
	OccurredAt int64  `db:"occurred_at"`
	Personal   bool   `db:"personal"`
	Discussion string `db:"discussion"`
	// OwnDiscussion: its comment is in one of the page's own discussions,
	// on no words and no property.
	OwnDiscussion bool `db:"own_discussion"`
}

// pageCommentNoticesOnVisit chooses, as the person opens a page, the notices
// of the inbox lines there that hold only unread notices of its own
// discussions.
func pageCommentNoticesOnVisit(app core.App, userID, workspaceID, pageID string) ([]string, error) {
	notices, err := unreadPageCommentNotices(app, userID, workspaceID, pageID)
	if err != nil || len(notices) == 0 {
		return nil, err
	}
	unread := make(map[string]pageVisitNotice, len(notices))
	for _, notice := range notices {
		unread[notice.ID] = notice
	}
	// Each line from its newest unread notice back (notificationGroupBefore):
	// read whole when all its unread notices are of the page's own discussions.
	closed, err := closedInboxNotices(app, userID, workspaceID)
	if err != nil {
		return nil, err
	}
	lined := map[string]bool{}
	reading := []pageVisitNotice{}
	for _, head := range notices {
		if lined[head.ID] {
			continue
		}
		members, err := notificationGroupBefore(app, userID, workspaceID, notificationGroupRow{
			ID: head.ID, Kind: head.Kind, PageID: head.PageID, CommentID: head.CommentID, Target: head.Target,
			OccurredAt: head.OccurredAt, Personal: head.Personal, Discussion: head.Discussion,
		}, head.Personal, closed)
		if err != nil {
			return nil, err
		}
		line := []pageVisitNotice{head}
		for _, member := range members {
			if notice, found := unread[member.ID]; found {
				line = append(line, notice)
			}
		}
		own := true
		for _, notice := range line {
			lined[notice.ID] = true
			own = own && notice.OwnDiscussion
		}
		if own {
			reading = append(reading, line...)
		}
	}
	if len(reading) == 0 {
		return nil, nil
	}
	subjects := make([]notificationSubjectRef, 0, len(reading))
	for _, notice := range reading {
		subjects = append(subjects, notificationSubjectRef{ID: notice.ID, PageID: notice.PageID, Target: notice.Target})
	}
	shown, err := shownNotificationSubjects(app, userID, workspaceID, subjects)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(reading))
	for index, notice := range reading {
		if shown[index] {
			ids = append(ids, notice.ID)
		}
	}
	return ids, nil
}

// unreadPageCommentNotices lists the person's unread comment notices the
// page opens, newest first, a window at a time to the last.
func unreadPageCommentNotices(app core.App, userID, workspaceID, pageID string) ([]pageVisitNotice, error) {
	query := `
		SELECT [[n]].[[id]], [[n]].[[kind]], [[n]].[[page_id]], [[n]].[[comment_id]], [[n]].[[target]],
			[[n]].[[occurred_at]], [[n]].[[personal]],
			COALESCE(` + notificationDiscussionSQL("[[n]].") + `, '') AS [[discussion]],
			EXISTS (
				SELECT 1 FROM {{leafen_comments}} [[said]]
				LEFT JOIN {{leafen_comments}} [[first]] ON [[first]].[[id]] = [[said]].[[parent_id]]
				WHERE [[said]].[[id]] = [[n]].[[comment_id]]
					AND COALESCE([[first]].[[block_id]], [[said]].[[block_id]]) = ''
					AND COALESCE(json_extract(COALESCE([[first]].[[body_json]], [[said]].[[body_json]]), '$.propertyId'), '') = ''
			) AS [[own_discussion]]
		FROM {{leafen_notifications}} [[n]]
		INDEXED BY [[` + pageNoticesUnreadIndex + `]]
		WHERE [[n]].[[workspace_id]] = {:workspaceId} AND [[n]].[[user_id]] = {:userId}
			AND ` + notificationLogicalPageSQL("[[n]].") + ` = {:logical}
			AND [[n]].[[read_at]] = 0 AND [[n]].[[archived_at]] = 0
			AND ` + notificationCommentKindSQL("[[n]].") + `
			AND ` + notificationShownSQL("[[n]].") + `
	`
	params := dbx.Params{
		"workspaceId": workspaceID, "userId": userID, "logical": pagePathPrefix + url.PathEscape(pageID),
		"limit": pageCommentNoticesWindow,
	}
	order := ` ORDER BY [[n]].[[occurred_at]] DESC, [[n]].[[id]] DESC LIMIT {:limit}`
	notices := []pageVisitNotice{}
	for {
		window := []pageVisitNotice{}
		after := ""
		if last := len(notices) - 1; last >= 0 {
			after = ` AND ([[n]].[[occurred_at]] < {:at} OR ([[n]].[[occurred_at]] = {:at} AND [[n]].[[id]] < {:id}))`
			params["at"], params["id"] = notices[last].OccurredAt, notices[last].ID
		}
		if err := app.DB().NewQuery(query + after + order).Bind(params).All(&window); err != nil {
			return nil, err
		}
		notices = append(notices, window...)
		if len(window) < pageCommentNoticesWindow {
			return notices, nil
		}
	}
}

// readPageCommentNoticesOnVisit marks read, with the page's visit, the
// notices its opening chose that are still unread, and says whether it read any.
func readPageCommentNoticesOnVisit(app core.App, userID, workspaceID string, ids []string, now time.Time) (bool, error) {
	if len(ids) == 0 {
		return false, nil
	}
	result, err := app.DB().NewQuery(`
		UPDATE {{leafen_notifications}}
		SET [[read_at]]={:readAt},[[updated_at]]={:readAt},[[read_on_open]]=1
		WHERE [[workspace_id]]={:workspaceId} AND [[user_id]]={:userId}
			AND [[read_at]]=0 AND [[archived_at]]=0 AND ` + notificationIDListSQL("ids") + `
	`).Bind(dbx.Params{
		"workspaceId": workspaceID, "userId": userID, "readAt": now.UnixMilli(), "ids": notificationIDList(ids),
	}).Execute()
	if err != nil {
		return false, err
	}
	read, err := result.RowsAffected()
	return read > 0, err
}

// Migration 936 keeps on a notice whether it was read by its page's opening
// (read_on_open); notices read before it say no.

func ensureNativeNotificationReadOnOpenSchema(app core.App) error {
	if _, err := app.DB().NewQuery(`ALTER TABLE {{leafen_notifications}}
		ADD COLUMN [[read_on_open]] INTEGER NOT NULL DEFAULT 0 CHECK ([[read_on_open]] IN (0, 1))`).Execute(); err != nil {
		return err
	}
	return validateNativeNotificationReadOnOpenSchema(app)
}

func validateNativeNotificationReadOnOpenSchema(app core.App) error {
	var columns int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_notifications')
		WHERE [[name]] = 'read_on_open' AND [[notnull]] = 1`).Row(&columns); err != nil {
		return err
	}
	if columns != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}

// Migration 940 indexes a person's unread notices in the inbox by the page
// each opens (pageNoticesUnreadIndex), which a page's opening reads.

func ensureNativeNotificationUnreadPageSchema(app core.App) error {
	if _, err := app.DB().NewQuery("CREATE INDEX `" + pageNoticesUnreadIndex + "` ON `leafen_notifications` " +
		"(`workspace_id`, `user_id`, substr(`target`, 1, instr(`target` || '#', '#') - 1), `occurred_at`, `id`) " +
		"WHERE `read_at` = 0 AND `archived_at` = 0").Execute(); err != nil {
		return err
	}
	return validateNativeNotificationUnreadPageSchema(app)
}

func validateNativeNotificationUnreadPageSchema(app core.App) error {
	var indexes int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM sqlite_master
		WHERE [[type]] = 'index' AND [[tbl_name]] = 'leafen_notifications' AND [[name]] = {:name}`).
		Bind(dbx.Params{"name": pageNoticesUnreadIndex}).Row(&indexes); err != nil {
		return err
	}
	if indexes != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
