package app

import (
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What leafen_inbox says of each notice, whatever its kind, by one rule: its
// headline in words (says) — the sentence its email says, and Leafen's own
// notices the words their inbox row says (system_notice_words.go) — and its
// line (preview) as the person's inbox row shows it under that, empty when
// the row shows none. A share's notice said neither, and a comment's no
// headline, while Leafen's own said both (2026-11-29: a script reading the
// list by preview stopped at the first share).

// mcpInboxNoticesSaid gives each notice its headline and its line in words;
// a suggested edit's, what it suggests and how it was settled
// (suggestion_thread_words.go), and its address, which the suggested-edit
// tools take, as notion-get-comments gives its discussion: with only the
// page's address and the comment's anchor, an agent found it by listing the
// page's discussions (2026-12-03).
func mcpInboxNoticesSaid(app core.App, authority mcpAuthority, notices []mcpInboxNotice, language string) {
	items := make([]storedNotificationEmailItem, len(notices))
	for index, notice := range notices {
		items[index] = storedNotificationEmailItem{
			Kind: notice.Kind, ActivityKey: notice.ActivityKey, PageID: notice.PageID, ActorID: notice.ActorID,
			BlockID: notice.BlockID, CommentID: notice.CommentID, Title: notice.Title,
		}
	}
	notificationItemsSuggested(newSuggestionReader(app, mcpReaderCloser(app, authority), false), items)
	for index, notice := range notices {
		// One without a name goes by their address, to a reader shown it.
		if notice.Actor == "" && notice.ActorEmail != "" && readerEmails(app, true, authority.PrincipalID, notice.WorkspaceID, nil)(notice.ActorID) {
			notice.Actor, notices[index].Actor = notice.ActorEmail, notice.ActorEmail
		}
		actor := notificationEmailActor(language, map[string]string{notice.ActorID: notice.Actor}, notice.ActorID)
		// Whom it is from, one whose account is gone too, as the app names them.
		if notice.Actor == "" && notice.ActorID != "" {
			notices[index].Actor = personWithoutName(notice.ActorID, language)
		}
		if notice.Kind == "system" {
			if said, ok := noticeSaidOf(notice.PreviewSpans); ok {
				notice.Title = said.titleIn(language, notice.Title)
				notices[index].Title = notice.Title
			}
			plain := strings.TrimSpace(notice.Title)
			notices[index].Says = systemNoticeHeadline(language, notice.ActivityKey, systemNoticeSubject{
				Actor: actor, Quoted: quotedEmailTitle(language, plain), Plain: plain, Name: notice.Title,
			})
			notices[index].Preview = mcpInboxSystemLine(language, notice)
			continue
		}
		notices[index].Says = notificationEmailHeadline(language, items[index], actor)
		notices[index].Preview = mcpInboxLine(language, notice)
		// Where it is about says a request's page closed to the reader as its inbox row does.
		if said, closed := accessRequestNoticeTitle(language, notice.Kind, notice.ActivityKey, notice.Title); closed {
			notices[index].Title = said
		}
		if suggestion := items[index].Suggestion; suggestion != nil {
			notices[index].Preview = suggestionThreadLine(language, *suggestion)
			notices[index].SuggestedEditURL = mcpDiscussionID(app, notice.WorkspaceID, notice.PageID, notice.BlockID, notice.CommentID)
		}
	}
}

// mcpInboxLine is a notice's line as its inbox row shows it, an access
// request's in words (accessRequestNoticeLine).
func mcpInboxLine(language string, notice mcpInboxNotice) string {
	if notice.Kind != "access_request" {
		return notice.Preview
	}
	return accessRequestNoticeLine(language, notice.ActivityKey, notice.PageID, notice.Preview)
}

// mcpInboxSystemLine is the line under one of Leafen's own notices as its
// inbox row shows it: a wiki's lapsed verification has none, its headline
// saying it all. (A change to someone's access to a page is a line of their
// workspace's updates, never of an inbox: notificationInInboxSQL.)
func mcpInboxSystemLine(language string, notice mcpInboxNotice) string {
	if strings.HasPrefix(notice.ActivityKey, "wiki-verification-expired:") {
		return ""
	}
	return systemNoticeLine(language, notice.ActivityKey, notice.Preview)
}

// mcpInboxAutomationPages puts in where an automation's notice the page it
// is about, as it is called now: the page a message ran for, the page holding
// a stopped automation's database. Its title holds the automation's name,
// which says names (systemNoticeHeadline): an agent reading where got that
// name, or nothing for one left unnamed (2026-12-02), and not the row.
func mcpInboxAutomationPages(app core.App, notices []mcpInboxNotice, language string) {
	wanted := map[string][]int{}
	ids := []any{}
	for index, notice := range notices {
		if notice.PageID == "" || !strings.HasPrefix(notice.ActivityKey, automationNotificationActivityPrefix) &&
			!strings.HasPrefix(notice.ActivityKey, databaseAutomationPausedActivityPrefix) {
			continue
		}
		if _, seen := wanted[notice.PageID]; !seen {
			ids = append(ids, notice.PageID)
		}
		wanted[notice.PageID] = append(wanted[notice.PageID], index)
		notices[index].Title = untitledNotificationPageTitle(language)
	}
	if len(ids) == 0 {
		return
	}
	named := map[string]string{}
	// A database item by its title property, as the inbox names one (noticeItemsNow); any other page by its title.
	rows := []struct {
		ID    string `db:"id"`
		Title string `db:"title"`
	}{}
	if app.DB().Select("row_id AS id", "value AS title").From("leafen_database_row_values").
		Where(dbx.In("row_id", ids...)).AndWhere(dbx.HashExp{"type": "title"}).All(&rows) != nil {
		return
	}
	for _, row := range rows {
		named[row.ID] = databaseRowTitleText(row.Title)
	}
	pages := []struct {
		ID    string `db:"id"`
		Title string `db:"title"`
	}{}
	if app.DB().Select("id", "title").From(pagesCollection).Where(dbx.In("id", ids...)).All(&pages) != nil {
		return
	}
	for _, page := range pages {
		if _, row := named[page.ID]; !row {
			named[page.ID] = strings.TrimSpace(page.Title)
		}
	}
	for id, title := range named {
		if title == "" {
			continue
		}
		for _, index := range wanted[id] {
			notices[index].Title = title
		}
	}
}
