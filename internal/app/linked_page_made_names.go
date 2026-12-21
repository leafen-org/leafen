package app

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A linked database's own page with no name of its own goes by its
// source's name as that source is named now, "〈원본〉 보기": the source
// renamed through the API and on its page, the linked page's path, window,
// sidebar row and link follow at once; its name erased from the top bar's
// rename box or its large title, it goes by that name again. Its page keeps
// the name it
// was made with (generatedPageTitle, its title the same) or none, a name
// erased; every read names it by its source now — the made name's words
// ("%s 보기", "%s view") around the source's name, an erased one's in the
// language its page was made in — and its source renamed lists its page
// again (page_list_changes_schema.go). A name given to it stays. To a reader
// the source is closed to it has no name (public_content_made_names.go).

// linkedPageName is what names a linked database's own page: its database
// block, its title, the name it was made with while it keeps it, the
// database its source is from, that source (none for one gone) and its name
// now, and who made the page.
type linkedPageName struct {
	BlockID      string         `db:"block_id"`
	Title        string         `db:"title"`
	Made         string         `db:"made"`
	SourceID     string         `db:"source_container_id"`
	Source       sql.NullString `db:"source_title"`
	SourceSpans  string         `db:"source_spans"`
	SourceRecord string         `db:"source_data_source_id"`
	Creator      string         `db:"created_by"`
}

// goesByMadeName reports a page with no name of its own: the one it was
// made with, or none.
func (name linkedPageName) goesByMadeName() bool {
	return name.Title == "" || name.Title == name.Made
}

// opensTo reports a reader the database its source is from opens to.
func (name linkedPageName) opensTo(closer func() searchMentionCloser) bool {
	return name.SourceID != "" && closer()("database", name.SourceID) == mentionOpens
}

// madeNameNow is the name the page goes by now: the one it was made with
// spelled with its source's name now, or, none kept, its source's name in
// the language the page was made in (language) — as made, its source gone.
func (name linkedPageName) madeNameNow(language func(personID string) string) string {
	if !name.Source.Valid {
		return name.Made
	}
	if name.Made != "" {
		return respelledMadeName(name.Made, name.Source.String)
	}
	return madeNameIn(language(name.Creator), name.Source.String)
}

// madeNameIn is a linked database's page's name in a language, after its
// source's name, "새 데이터베이스 보기" for a source without one, as the app
// makes it (linkedDatabaseName, databaseTitles.ts).
func madeNameIn(language, source string) string {
	words, found := notionSourceListWords[language]
	if !found {
		words = notionSourceListWords[accountLanguageEn]
	}
	return fmt.Sprintf(words.view, cmpOr(strings.TrimSpace(source), words.database))
}

// respelledMadeName is a made name with its source's name now in place of
// the one it was made with, in the words it was made in; one made in words
// the server doesn't speak stays as made.
func respelledMadeName(made, source string) string {
	for _, language := range []string{accountLanguageKo, accountLanguageEn} {
		before, after, _ := strings.Cut(notionSourceListWords[language].view, "%s")
		if len(made) >= len(before)+len(after) && strings.HasPrefix(made, before) && strings.HasSuffix(made, after) {
			return madeNameIn(language, source)
		}
	}
	return made
}

// madeNameLanguages is the language each page's maker reads Leafen in, read
// once per maker.
func madeNameLanguages(app core.App) func(personID string) string {
	read := map[string]string{}
	return func(personID string) string {
		if language, found := read[personID]; found {
			return language
		}
		language, err := serverTextLanguage(app, personID, nil)
		// dropped read: words' language only; unread, they are in English
		if err != nil {
			language = accountLanguageEn
		}
		read[personID] = language
		return language
	}
}

// linkedPageNames reads, of the pages, each that is a linked database's own
// page — its body's first database linked — what names it.
func linkedPageNames(app core.App, pageIDs []string) map[string]linkedPageName {
	encoded, err := json.Marshal(pageIDs)
	if len(pageIDs) == 0 || err != nil {
		return nil
	}
	rows := []struct {
		PageID string `db:"page_id"`
		linkedPageName
	}{}
	// dropped read: names only; unread, the pages go as titled — the same
	// read that names them (pageNameSpans, loadDatabasePageBlock) fails
	// alike, so a failure here alone is a broken database.
	if app.DB().NewQuery(`
		SELECT [[page]].[[id]] AS [[page_id]], [[block]].[[id]] AS [[block_id]], [[page]].[[title]], [[page]].[[created_by]],
			COALESCE(json_extract([[block]].[[content]], '$.generatedPageTitle'), '') AS [[made]],
			[[container]].[[source_container_id]], [[source]].[[title]] AS [[source_title]],
			COALESCE([[source]].[[title_spans]], '') AS [[source_spans]], COALESCE([[source]].[[id]], '') AS [[source_data_source_id]]
		FROM {{leafen_pages}} [[page]]
		JOIN {{leafen_blocks}} [[block]] ON [[block]].[[id]] = (
			SELECT [[top]].[[id]] FROM {{leafen_blocks}} [[top]] INDEXED BY [[idx_leafen_blocks_page_order]]
			WHERE [[top]].[[owner]] = [[page]].[[owner]] AND [[top]].[[page_id]] = [[page]].[[id]]
				AND [[top]].[[parent_id]] = '' AND [[top]].[[type]] = 'inline_database'
			ORDER BY [[top]].[[position]], [[top]].[[id]] LIMIT 1)
		JOIN {{leafen_database_containers}} [[container]] ON [[container]].[[owner]] = [[page]].[[owner]]
			AND [[container]].[[page_id]] = [[page]].[[id]] AND [[container]].[[block_id]] = [[block]].[[id]]
		LEFT JOIN {{leafen_data_sources}} [[source]] ON [[source]].[[id]] = json_extract([[block]].[[content]], '$.dataSourceId')
		WHERE [[page]].[[id]] IN (SELECT [[value]] FROM json_each({:ids})) AND [[page]].[[kind]] = {:kind}
			AND [[container]].[[kind]] = {:linked} AND json_extract([[block]].[[content]], '$.linkedDatabaseSource') = 1
	`).Bind(dbx.Params{"ids": string(encoded), "kind": pageKindDatabase, "linked": databaseContainerKindLinked}).All(&rows) != nil {
		return nil
	}
	names := make(map[string]linkedPageName, len(rows))
	for _, row := range rows {
		names[row.PageID] = row.linkedPageName
	}
	return names
}

// madeNamesAsRead is, of the pages, each that goes by the name it was made
// with, that name as a reader's closer reads it: its source's name now,
// a mention in it closed to them in marks on a screen, "Untitled" to an agent
// (linked_page_source_names.go), or none where the database its source is
// from is closed to them — gone, it shows nothing the name says either.
func madeNamesAsRead(app core.App, closer func() searchMentionCloser, pageIDs []string, screen bool) map[string]string {
	names := linkedPageNames(app, pageIDs)
	read := make(map[string]string, len(names))
	languages := madeNameLanguages(app)
	for id, name := range names {
		switch {
		case !name.goesByMadeName():
		case !name.opensTo(closer):
			read[id] = ""
		default:
			read[id] = name.asRead(closer, screen).madeNameNow(languages)
		}
	}
	return read
}

// pageMadeNameAsRead is a page's title, as kept (title), as a reader's
// closer reads it while it goes by the name it was made with
// (madeNamesAsRead), and whether it does.
func pageMadeNameAsRead(app core.App, closer func() searchMentionCloser, pageID, title string, screen bool) (string, bool) {
	name, found := linkedPageNames(app, []string{pageID})[pageID]
	if !found || !name.goesByMadeName() || name.Title != title {
		return "", false
	}
	if !name.opensTo(closer) {
		return "", true
	}
	return name.asRead(closer, screen).madeNameNow(madeNameLanguages(app)), true
}

// linkedPageMadeName is the name a linked database's page goes by while it
// has none of its own, as anyone its source opens to reads it — what search
// finds it by, less the words of its source's mentions as that source is
// found, a reader it is closed to finding it by nothing
// (workspace_search_reader.go namedFound) — and whether it has none.
func linkedPageMadeName(app core.App, pageID string) (string, bool) {
	name, found := linkedPageNames(app, []string{pageID})[pageID]
	if !found || !name.goesByMadeName() {
		return "", false
	}
	return name.asSearched().madeNameNow(madeNameLanguages(app)), true
}

// markSearchLinkedPagesDirty queues the search entries of the linked
// databases' own pages showing a source a graph change renames, which are
// found by its name while they have none of their own, as a source renamed
// queues its own database's (schema_baseline.json).
func markSearchLinkedPagesDirty(app core.App, operations []graphOperation) error {
	ids := []string{}
	for _, operation := range operations {
		if source := operation.DataSource; operation.Kind == graphOperationKindUpsertDataSource && source != nil && !source.TitleOmitted {
			ids = append(ids, source.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	queued, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_search_dirty}} ([[page_id]], [[workspace_id]], [[version]], [[enqueued_at]])
		SELECT DISTINCT [[container]].[[page_id]], [[container]].[[workspace_id]], 1, unixepoch('subsec') * 1000
		FROM {{leafen_database_container_sources}} [[place]]
		JOIN {{leafen_database_containers}} [[container]] ON [[container]].[[id]] = [[place]].[[container_id]]
		WHERE [[place]].[[data_source_id]] IN (SELECT [[value]] FROM json_each({:ids})) AND [[container]].[[kind]] = {:linked}
			AND [[container]].[[parent_block_id]] = ''
		ON CONFLICT ([[page_id]]) DO UPDATE SET [[version]] = [[leafen_search_dirty]].[[version]] + 1,
			[[enqueued_at]] = excluded.[[enqueued_at]]
	`).Bind(dbx.Params{"ids": string(encoded), "linked": databaseContainerKindLinked}).Execute()
	if err != nil {
		return err
	}
	if rows, _ := queued.RowsAffected(); rows > 0 {
		wakeWorkspaceSearchIndexer(app)
	}
	return nil
}

// linkedPagesMadeNames puts on the pages listed for a reader, each a linked
// database's own page whose source opens to them, the name it goes by
// without one of its own (madeName): the title they read while it has
// none, with the source it is named after (madeNameSource), else its
// source's name now in their language — what its rename boxes show while
// empty (pageRename.ts). The screen names it after that
// source as it is named there now — a full-page database's page's name
// (namingSource) or an inline database's name typed, at each key before it
// is saved (pageNameRecords.ts) — following each letter: its linked page's
// sidebar row, path, window and head in the key's own frame, its link
// there within a frame or two after the key.
func linkedPagesMadeNames(app core.App, readerID string, closer func() searchMentionCloser, pages []*pageResponse) {
	ids := make([]string, 0, len(pages))
	for _, page := range pages {
		if page.Kind == pageKindDatabase {
			ids = append(ids, page.ID)
		}
	}
	names := linkedPageNames(app, ids)
	if len(names) == 0 {
		return
	}
	languages := madeNameLanguages(app)
	for _, page := range pages {
		name, found := names[page.ID]
		switch {
		case !found || !name.opensTo(closer):
		case name.goesByMadeName():
			page.MadeName = name.asRead(closer, true).madeNameNow(languages)
			page.MadeNameSource = name.SourceRecord
		case name.Source.Valid:
			page.MadeName = madeNameIn(languages(readerID), name.asRead(closer, true).Source.String)
		}
	}
}
