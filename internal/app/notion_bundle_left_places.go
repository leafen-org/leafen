package app

import (
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
)

// A Leafen file put into an empty workspace brings its databases' automations,
// and its HTML files in their frames. Brought under the pages of a workspace, it
// is moved by the engine that moves from Notion (notion_bundle_settings.go),
// which carries no automations; and an HTML file in a frame would run as its
// page opens, whoever made it, so it comes as a file its reader opens
// (notionCopiedFileContent). The report says how many of each and where, by the
// pages here, named only to those who may open them (notionMigrationLossesTold);
// it said neither before (2026-12-30).

// What stays behind, each a line of the report.
const (
	notionBundleLeftTop          = "top"
	notionBundleLeftSprints      = "sprints"
	notionBundleLeftLayoutJoined = "layout-joined"
	notionBundleLeftLayoutUnread = "layout-unread"
	notionBundleLeftLayoutTab    = "layout-tab"
	notionBundleLeftTrash        = "trash"
	notionBundleLeftAutomations  = "automations"
	notionBundleLeftHTML         = "html"
)

// notionBundleLeftOrder is the order the report says them in.
var notionBundleLeftOrder = []string{
	notionBundleLeftTop, notionBundleLeftSprints, notionBundleLeftLayoutJoined, notionBundleLeftLayoutUnread,
	notionBundleLeftLayoutTab, notionBundleLeftTrash, notionBundleLeftAutomations, notionBundleLeftHTML,
}

// leaveAt counts what stayed behind on a page here, told by what it is called
// there; one with no page here is counted alone.
func (mover *notionBundleMover) leaveAt(what, pageID string, count int, name string) {
	loss := mover.leftAt[what]
	if loss == nil {
		loss = &workspaceBundleLoss{}
		mover.leftAt[what] = loss
	}
	loss.Count += count
	if pageID != "" && len(loss.Places) < workspaceBundleLossPlacesMax {
		loss.Places = append(loss.Places, workspaceBundleLossPlace{HereID: pageID, Name: name})
	}
}

// leaveTable is leaveAt for a database here: named beside its page where that
// has another name, before what is said of it.
func (mover *notionBundleMover) leaveTable(what, native, title string, count int, said string) error {
	var pageID, page string
	if _, err := queryRow(mover.names.app.DB().NewQuery(`
		SELECT [[page]].[[id]], [[page]].[[title]] FROM {{leafen_data_sources}} AS [[source]]
		JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[id]] = [[source]].[[page_id]] WHERE [[source]].[[id]] = {:id}
	`).Bind(dbx.Params{"id": native}), &pageID, &page); err != nil {
		return err
	}
	if title = strings.TrimSpace(title); title != "" && title != strings.TrimSpace(page) {
		said = strings.TrimSuffix(title+": "+said, ": ")
	}
	mover.leaveAt(what, pageID, count, said)
	return nil
}

// automationsNotTaken counts the automations of the databases that moved.
func (mover *notionBundleMover) automationsNotTaken() error {
	tables := []struct {
		ID    string `db:"id"`
		Title string `db:"title"`
		Held  int    `db:"held"`
	}{}
	if err := mover.names.app.DB().NewQuery(`
		SELECT [[source]].[[id]], [[source]].[[title]], COUNT(*) AS [[held]]
		FROM {{leafen_database_automation_definitions}} AS [[definition]]
		JOIN {{leafen_data_sources}} AS [[source]] ON [[source]].[[id]] = [[definition]].[[database_id]]
		WHERE [[definition]].[[workspace_id]] = {:workspace} AND ` + databaseSourceNotTrashedSQL("[[definition]].[[database_id]]") + `
		GROUP BY [[source]].[[id]] ORDER BY [[held]] DESC, [[source]].[[title]], [[source]].[[id]]
	`).Bind(dbx.Params{"workspace": mover.names.ids.stagingID}).All(&tables); err != nil {
		return err
	}
	for _, table := range tables {
		moved, err := mover.names.source(table.ID)
		if err != nil {
			return err
		}
		if moved.Native == "" {
			continue
		}
		if err := mover.leaveTable(notionBundleLeftAutomations, moved.Native, table.Title, table.Held, strconv.Itoa(table.Held)); err != nil {
			return err
		}
	}
	return nil
}

// htmlAsFiles counts the HTML files in frames on the pages that moved.
func (mover *notionBundleMover) htmlAsFiles() error {
	files := []struct {
		PageID string `db:"page_id"`
		Row    bool   `db:"row"`
		Name   string `db:"name"`
	}{}
	if err := mover.names.app.DB().NewQuery(`
		SELECT [[block]].[[page_id]], [[page]].[[data_source_id]] != '' AS [[row]], COALESCE(json_extract([[block]].[[content]], '$.name'), '') AS [[name]]
		FROM {{leafen_pages}} AS [[page]] JOIN {{leafen_blocks}} AS [[block]] ON [[block]].[[page_id]] = [[page]].[[id]]
		WHERE [[page]].[[workspace]] = {:workspace} AND [[page]].[[in_trash]] = FALSE AND [[block]].[[type]] = {:embed}
			AND COALESCE(json_extract([[block]].[[content]], '$.fileId'), '') != ''
			AND lower(COALESCE(json_extract([[block]].[[content]], '$.contentType'), '')) LIKE {:html}
		ORDER BY [[page]].[[title]], [[page]].[[id]], [[block]].[[position]], [[block]].[[id]]
	`).Bind(dbx.Params{"workspace": mover.names.ids.stagingID, "embed": graphBlockTypeEmbed, "html": sandboxedHTMLContentType + "%"}).
		All(&files); err != nil {
		return err
	}
	for _, file := range files {
		here, err := mover.herePage(file.PageID, file.Row)
		if err != nil {
			return err
		}
		if here != "" {
			mover.leaveAt(notionBundleLeftHTML, here, 1, strings.TrimSpace(file.Name))
		}
	}
	return nil
}

// herePage is what a staged page, a row's or a template's became, "" for one
// that didn't move.
func (mover *notionBundleMover) herePage(id string, row bool) (string, error) {
	if !row {
		return mover.names.page(id)
	}
	if native, _, err := mover.names.became("row", id, ""); err != nil || native != "" {
		return native, err
	}
	return mover.names.template(id)
}

// notionBundleHTMLType says whether a stored file of a type is an HTML file.
func notionBundleHTMLType(contentType string) bool {
	base, _, _ := strings.Cut(contentType, ";")
	return strings.EqualFold(strings.TrimSpace(base), sandboxedHTMLContentType)
}
