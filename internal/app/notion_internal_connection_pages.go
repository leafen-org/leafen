package app

import (
	"net/http"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// listInternalConnectionPages lists the pages the connection reaches as its
// "콘텐츠 사용 권한" names them: those its page menus added, with what is
// under them.
func listInternalConnectionPages(event *core.RequestEvent) error {
	stored, err := managedInternalConnection(event)
	if err != nil {
		return internalConnectionError(event, err, "pages")
	}
	pages := []struct {
		ID       string `db:"id" json:"id"`
		Title    string `db:"title" json:"title"`
		Icon     string `db:"icon" json:"icon"`
		IconType string `db:"icon_type" json:"iconType"`
		// Its kind names it while untitled (page_name_kind.go).
		PageKind     string                `db:"page_kind" json:"pageKind"`
		ViewBlock    bool                  `db:"view_block" json:"viewBlock,omitzero"`
		SourceTitles []databaseSourceTitle `db:"-" json:"sourceTitles,omitempty"`
	}{}
	if err := event.App.DB().NewQuery(`SELECT [[page]].[[id]], [[page]].[[title]], [[page]].[[icon]], [[page]].[[icon_type]],
			COALESCE([[page]].[[kind]], '') AS [[page_kind]], ` + viewBlockDatabasePageSQL + ` AS [[view_block]]
		FROM {{leafen_notion_oauth_grant_resources}} [[resource]]
		JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]] = [[resource]].[[resource_id]] AND NOT [[page]].[[in_trash]]
		WHERE [[resource]].[[grant_id]] = {:grantId} ORDER BY [[page]].[[title]], [[page]].[[id]]`).
		Bind(dbx.Params{"grantId": stored.GrantID}).All(&pages); err != nil {
		return internalConnectionError(event, err, "pages")
	}
	reader := ""
	if user, ok := authenticatedUser(event); ok {
		reader = user.Id
	}
	names := newListedNames()
	for index := range pages {
		names.page(pages[index].ID, &pages[index].Title)
	}
	names.asRead(event.App, reader)
	if err := namePagesBySources(event.App, readerCloser(event.App, reader), len(pages), func(index int) string { return pages[index].ID },
		func(index int, titles []databaseSourceTitle) { pages[index].SourceTitles = titles }); err != nil {
		return internalConnectionError(event, err, "pages")
	}
	return event.JSON(http.StatusOK, map[string]any{"items": pages})
}
