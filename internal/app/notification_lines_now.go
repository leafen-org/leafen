package app

import (
	"encoding/json"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// noticeNow is one notice to read as it stands now: what it is about, and
// its title, line and spans to put in their place, with the database item
// it names when it names one (notification_item_now.go).
type noticeNow struct {
	WorkspaceID, Kind, ActivityKey, PageID, BlockID, CommentID, Target string
	Title, Preview, Spans, ItemID                                      *string
}

// notificationInboxItemsNow puts each of the inbox's notices as it stands
// now (noticesNow), a row change's with its changes (notificationRowChangesNow),
// with a connection's comment's notice naming the
// connection (notification_connection_authors.go) and an automation's message
// the database item it ran for (automationNoticeItemsNow), then as the reader reads
// it (notification_reader_mentions.go). The rows are ones the reader may see
// (visibleNotificationInboxRows) in workspaceID. One of Leafen's own goes with
// what it says, for its screen to say in its language (noticesSaidNow).
func notificationInboxItemsNow(app core.App, readerID, workspaceID string, items []notificationInboxRecord) {
	noticesSaidNow(app, readerID, items)
	changes, kept := make([]rowChangeNotice, len(items)), make([]string, len(items))
	for index := range items {
		kept[index] = string(items[index].PreviewSpans)
		changes[index] = rowChangeNotice{ActivityKey: items[index].ActivityKey, Preview: &items[index].Preview, Spans: &kept[index]}
	}
	rowChangeNoticesShown(app, readerID, changes)
	for index := range items {
		if items[index].PreviewSpans = nil; kept[index] != "" {
			items[index].PreviewSpans = json.RawMessage(kept[index])
		}
	}
	notificationRowChangesNow(app, readerID, items)
	notificationInboxConnectionAuthors(app, items)
	notices := make([]noticeNow, len(items))
	spans := make([]string, len(items))
	for index := range items {
		spans[index] = string(items[index].PreviewSpans)
		item := &items[index]
		notices[index] = noticeNow{WorkspaceID: workspaceID, Kind: item.Kind, ActivityKey: item.ActivityKey, PageID: item.PageID, BlockID: item.BlockID,
			CommentID: item.CommentID, Target: item.Target, Title: &item.Title, Preview: &item.Preview, Spans: &spans[index], ItemID: &item.ItemID}
	}
	noticesNow(app, readerCloser(app, readerID), notices)
	automationNoticeItemsNow(app, items)
	for index := range items {
		if spans[index] != "" {
			items[index].PreviewSpans = json.RawMessage(spans[index])
		}
	}
	notificationInboxItemsAsRead(app, readerID, items)
	notificationInboxItemKinds(app, readerID, items)
	notificationInboxPageIcons(app, items)
}

// notificationInboxPageIcons gives each notice the icon of the page it names —
// its database item, else its page — as the page's head shows it now, for the
// inbox to draw where the reader's list holds no page for it: a database's
// items are in no list, so every notice of one drew a blank sheet. The notices
// are ones the reader may open; a page with no icon of its own is given none.
func notificationInboxPageIcons(app core.App, items []notificationInboxRecord) {
	wanted, ids := map[string][]int{}, []string{}
	for index, item := range items {
		id := firstNonempty(item.ItemID, item.PageID)
		if id == "" || item.PageKind != "" || item.ItemIconType != "" {
			continue
		}
		if _, seen := wanted[id]; !seen {
			ids = append(ids, id)
		}
		wanted[id] = append(wanted[id], index)
	}
	if len(ids) == 0 {
		return
	}
	pages := []struct {
		ID       string `db:"id"`
		Icon     string `db:"icon"`
		IconType string `db:"icon_type"`
	}{}
	// dropped read: marks of a notice only; unread, its page is drawn as one without an icon
	if err := app.DB().NewQuery(`
		SELECT [[id]], [[icon]], [[icon_type]] FROM {{leafen_pages}} WHERE [[icon]] != '' AND ` + notificationIDListSQL("ids")).
		Bind(dbx.Params{"ids": notificationIDList(ids)}).All(&pages); err != nil {
		return
	}
	for _, page := range pages {
		for _, index := range wanted[page.ID] {
			items[index].ItemIcon, items[index].ItemIconType = page.Icon, page.IconType
		}
	}
}

// notificationInboxItemKinds says the kind of the page each notice names —
// its database item, else its page — which names it while untitled where
// the reader's list doesn't hold it (page_name_kind.go): a full-page
// database "새 데이터베이스".
func notificationInboxItemKinds(app core.App, readerID string, items []notificationInboxRecord) {
	named := func(item notificationInboxRecord) string {
		if item.ItemID != "" {
			return item.ItemID
		}
		return item.PageID
	}
	ids := make([]string, 0, len(items))
	for _, item := range items {
		if id := named(item); id != "" {
			ids = append(ids, id)
		}
	}
	kinds, err := loadPageNameKinds(app, readerCloser(app, readerID), ids)
	// dropped read: words of a notice only; unread, the lines keep their kept words
	if err != nil {
		return
	}
	for index := range items {
		if kind := kinds[named(items[index])]; kind.Kind == pageKindDatabase {
			items[index].PageKind, items[index].ViewBlock, items[index].SourceTitles = kind.Kind, kind.ViewBlock, kind.SourceTitles
		}
	}
	notificationInboxDatabaseKinds(app, readerCloser(app, readerID), items)
}

// notificationInboxDatabaseKinds says of each notice naming a database in a
// page — one shared on its own tells of it at its own address
// (notifyDatabaseShareInvite) — that it names a database, with the icon a
// mention of it draws (readDatabaseMentionIcons: its own, else "none", for
// which the inbox draws a database's table) and, while it has no name, no
// title but its sources' names that name it, as the sidebar names it
// ("새 데이터베이스", "A 및 B"): the reader's list holds no page for it to be
// named or drawn by.
func notificationInboxDatabaseKinds(app core.App, closer func() searchMentionCloser, items []notificationInboxRecord) {
	ids := []string{}
	for _, item := range items {
		if item.ItemID != "" && item.PageKind == "" {
			ids = append(ids, item.ItemID)
		}
	}
	names, err := databaseContainerNamesFor(app, closer, ids)
	// dropped read: marks of a notice only; unread, the notice is named as a page
	if err != nil || len(names) == 0 {
		return
	}
	icons, err := readDatabaseMentionIcons(app, ids)
	// dropped read: marks of a notice only; unread, the notice is named as a page
	if err != nil {
		return
	}
	for index := range items {
		name, database := names[items[index].ItemID]
		if !database || items[index].PageKind != "" {
			continue
		}
		icon := icons[items[index].ItemID]
		if icon.IconType == "" {
			icon.IconType = graphDataSourceIconNone
		}
		items[index].PageKind, items[index].ItemIcon, items[index].ItemIconType = pageKindDatabase, icon.Icon, icon.IconType
		// One with no name now is named as the reader's list names it, not by
		// the words it was sent with (databaseNoticesNow keeps them).
		if strings.TrimSpace(name.Title) == "" {
			items[index].Title, items[index].TitleSpans = "", nil
		}
		for _, source := range name.Sources {
			items[index].SourceTitles = append(items[index].SourceTitles, databaseSourceTitle{Title: source.Title, Linked: source.Linked})
		}
	}
}

// mcpInboxNoticesNow puts an agent's notices as the app's inbox puts them
// now (noticesNow); the agent's reader rule follows (mcpInboxNoticesAsRead).
func mcpInboxNoticesNow(app core.App, authority mcpAuthority, items []mcpInboxNotice) {
	notices, changes := make([]noticeNow, len(items)), make([]rowChangeNotice, len(items))
	for index := range items {
		item := &items[index]
		changes[index] = rowChangeNotice{ActivityKey: item.ActivityKey, Preview: &item.Preview, Spans: &item.PreviewSpans}
		notices[index] = noticeNow{WorkspaceID: item.WorkspaceID, Kind: item.Kind, ActivityKey: item.ActivityKey, PageID: item.PageID, BlockID: item.BlockID,
			CommentID: item.CommentID, Target: item.Target, Title: &item.Title, Preview: &item.Preview, Spans: &item.PreviewSpans, ItemID: &item.ItemID}
	}
	rowChangeNoticesShown(app, authority.PrincipalID, changes)
	noticesNow(app, mcpReaderCloser(app, authority), notices)
}

// noticesNow names each notice's database item as it is called now
// (noticeItemsNow), as the closer's reader has its name, reads its line as it stands now (noticeLinesNow) and
// names the people mentioned in it as they are called now
// (noticePersonNamesNow); an invitation keeps its inviter's words while its
// share stands (inviteMessagesNow).
func noticesNow(app core.App, closer func() searchMentionCloser, notices []noticeNow) {
	noticeItemsNow(app, closer, notices)
	noticeLinesNow(app, notices)
	noticePersonNamesNow(app, notices)
	inviteMessagesNow(app, notices)
}

// noticeLinesNow puts the line a reminder or a mention in a page's text
// stands on now in place of the words it was sent with: the inbox shows
// that block as it is (a reminder taken out of its line reads "비어 있음").
// A block gone from its page, or a page that can't
// be read, keeps the words; each page is read once.
func noticeLinesNow(app core.App, lines []noticeNow) {
	wanted := map[string][]int{}
	ids := []any{}
	for index, line := range lines {
		if line.CommentID != "" || line.BlockID == "" || line.PageID == "" || (line.Kind != "reminder" && line.Kind != "mention") {
			continue
		}
		if _, seen := wanted[line.BlockID]; !seen {
			ids = append(ids, line.BlockID)
		}
		wanted[line.BlockID] = append(wanted[line.BlockID], index)
	}
	if len(ids) == 0 {
		return
	}
	blocks := []struct {
		ID           string `db:"id"`
		PageID       string `db:"page_id"`
		LastEditedBy string `db:"last_edited_by"`
		Content      string `db:"mention_content"`
	}{}
	// dropped read: words of a notice only; unread, the lines keep their kept words
	if err := app.DB().Select("id", "page_id", "last_edited_by").
		AndSelect(`CASE WHEN instr([[content]], '"mention"') > 0 OR instr([[content]], '"link"') > 0
			THEN [[content]] ELSE '' END AS [[mention_content]]`).
		From("leafen_blocks").Where(dbx.In("id", ids...)).All(&blocks); err != nil {
		return
	}
	docs := map[string]*crdt.Doc{}
	for _, block := range blocks {
		doc, read := docs[block.PageID]
		if !read {
			// A page's text more than the server reads on its own isn't read
			// either (ygo_document_reach.go).
			beyond, err := ygoDocumentBeyondReach(app, ygoCollaborationStream, block.PageID)
			loaded, found := (*crdt.Doc)(nil), false
			if err == nil && !beyond {
				loaded, found, err = loadYgoDoc(app, block.PageID)
			}
			// dropped read: words of a notice only; unread, the line is shown as it was kept
			if err != nil || !found {
				loaded = nil
			}
			docs[block.PageID], doc = loaded, loaded
		}
		if doc == nil {
			continue
		}
		spans := graphTextSpansFromDelta(textDeltaAsItStands(blockMentionText(doc, storedReminderBlock{ID: block.ID, LastEditedBy: block.LastEditedBy, Content: block.Content}).ToDelta(), false))
		encoded := encodeNotificationLineSpans(spans)
		words := strings.Builder{}
		for _, span := range spans {
			words.WriteString(span.Text)
		}
		for _, index := range wanted[block.ID] {
			if lines[index].PageID != block.PageID {
				continue
			}
			// An emptied line is one empty span — an empty list is left out of
			// the answer — which the inbox says as "비어 있음"; no
			// spans at all is a line not read.
			*lines[index].Preview = notificationLinePlain(words.String())
			*lines[index].Spans = `[{"text":""}]`
			if encoded != "" && *lines[index].Preview != "" {
				*lines[index].Spans = encoded
			}
		}
	}
}

// notificationLinePlain is a line's words to a preview's length.
func notificationLinePlain(words string) string {
	runes := []rune(strings.TrimSpace(words))
	if len(runes) > notificationEmailPreviewRunes {
		runes = runes[:notificationEmailPreviewRunes]
	}
	return string(runes)
}
