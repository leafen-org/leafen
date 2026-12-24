package app

import (
	"database/sql"
	"errors"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/filenames"
)

// The words of the documents a page's file blocks hold, and a database
// page's file properties, go into its search entry as far as half of what an
// entry holds (appendSearchFileText). They are read where each document
// stands, and only as many as there is room for: read all at once, the words
// of a page of a hundred long documents — some 530 MB — took a server of
// 512 MiB past its memory as it made the page's entry, at every start again
// (2026-12-22), though the entry kept the first two documents' words alone.

// searchFileWordsMostBytes is about the most of the documents' words a page's
// entry reads: half of what an entry holds, at the most bytes a character
// takes.
const searchFileWordsMostBytes = maxWorkspaceSearchBodyRunes / 2 * utf8.UTFMax

// searchFileText is a file block's line and a document's words for a search
// body: the file block's name, as the page shows it, its words — at hand
// (Text), or the document they are read from where the block stands
// (document) — and whether they are only its beginning or none of it for its
// size.
type searchFileText struct {
	Name     string
	Text     string
	Partial  bool
	document string
}

// searchFileTexts are a page's file blocks by block, for its search body: a
// file block's name as it shows (filenames.Kept: one kept before that rule
// is found and shown without what would turn it around), which its page is
// found by (a file block named
// "….txt" found by its name, a PDF's, an embed's or an image's file name
// not), and the document a file, PDF or embed block holds
// (workspaceDocumentHolders), whose words are read where the block stands
// (appendSearchFileWords).
// A file whose words weren't read is still found by its name (2026-11-12:
// "docx" found nothing, though the page held plan.docx).
func searchFileTexts(app core.App, pageID string) (map[string]searchFileText, error) {
	rows := []struct {
		BlockID  string `db:"block_id"`
		Name     string `db:"name"`
		Document string `db:"document"`
		Partial  string `db:"partial"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[block]].[[id]] AS [[block_id]],
			CASE WHEN [[block]].[[type]] = 'file' AND json_valid([[block]].[[content]])
				THEN COALESCE(json_extract([[block]].[[content]], '$.name'), '') ELSE '' END AS [[name]],
			CASE WHEN octet_length([[text]].[[text]]) > 0 THEN [[text]].[[file_id]] ELSE '' END AS [[document]],
			COALESCE([[text]].[[partial]], '') AS [[partial]]
		FROM {{leafen_blocks}} [[block]]
		LEFT JOIN {{leafen_file_text_extracts}} [[text]] ON [[text]].[[file_id]] = json_extract([[block]].[[content]], '$.fileId')
			AND ([[text]].[[status]] = 'done' OR [[text]].[[partial]] != '')
		WHERE [[block]].[[page_id]] = {:pageId} AND [[block]].[[type]] IN ` + workspaceDocumentHoldersSQL + `
	`).Bind(dbx.Params{"pageId": pageID}).All(&rows); err != nil {
		return nil, err
	}
	texts := make(map[string]searchFileText, len(rows))
	for _, row := range rows {
		name := filenames.Kept(row.Name)
		if name == "" && row.Document == "" && row.Partial == "" {
			continue
		}
		texts[row.BlockID] = searchFileText{Name: name, Partial: row.Partial != "", document: row.Document}
	}
	return texts, nil
}

// searchPropertyFileTexts are the documents a database page's file
// properties hold, in the properties' order and each value's, leaving out
// properties the database's access rules keep from search; their words are
// read where they stand (appendSearchFileWords).
func searchPropertyFileTexts(app core.App, rowID string, hidden func(propertyID string) bool) ([]searchFileText, error) {
	rows := []struct {
		PropertyID string `db:"property_id"`
		Document   string `db:"document"`
		Partial    string `db:"partial"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[value]].[[property_id]],
			CASE WHEN octet_length([[text]].[[text]]) > 0 THEN [[text]].[[file_id]] ELSE '' END AS [[document]],
			[[text]].[[partial]]
		FROM {{leafen_database_row_values}} [[value]]
		JOIN {{leafen_database_properties}} [[property]] ON [[property]].[[id]] = [[value]].[[property_id]]
		JOIN json_each(CASE WHEN json_valid([[value]].[[value]]) THEN [[value]].[[value]] ELSE '[]' END) AS [[attachment]]
		JOIN {{leafen_file_text_extracts}} [[text]] ON [[text]].[[file_id]] = json_extract([[attachment]].[[value]], '$.fileId')
		WHERE [[value]].[[row_id]] = {:rowId} AND [[value]].[[type]] = 'files'
			AND ` + databasePropertyNotTrashedSQL("[[property]].[[id]]") + `
			AND ([[text]].[[status]] = 'done' OR [[text]].[[partial]] != '')
		ORDER BY [[property]].[[position]], [[property]].[[id]], [[attachment]].[[key]]
	`).Bind(dbx.Params{"rowId": rowID}).All(&rows); err != nil {
		return nil, err
	}
	texts := make([]searchFileText, 0, len(rows))
	for _, row := range rows {
		if !hidden(row.PropertyID) {
			texts = append(texts, searchFileText{Partial: row.Partial != "", document: row.Document})
		}
	}
	return texts, nil
}

// appendSearchFileWords adds a file block's name and its document's words
// as appendSearchFileText does, reading of the words only what the body has
// room for — one more character, so that a document cut short says so — and
// none once it has no room left.
func appendSearchFileWords(app core.App, parts []string, file searchFileText, partial *bool) ([]string, error) {
	if file.document == "" {
		return appendSearchFileText(parts, file, partial), nil
	}
	total := searchPartsRunes(parts)
	if file.Name != "" {
		total += utf8.RuneCountInString(file.Name) + 1
	}
	room := maxWorkspaceSearchBodyRunes/2 - total
	if room <= 0 {
		*partial = true
		return appendSearchFileText(parts, file, partial), nil
	}
	words := ""
	err := app.DB().NewQuery(`
		SELECT substr([[text]], 1, {:runes}) FROM {{leafen_file_text_extracts}}
		WHERE [[file_id]] = {:fileId} AND ([[status]] = 'done' OR [[partial]] != '')
	`).Bind(dbx.Params{"fileId": file.document, "runes": room + 1}).Row(&words)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	file.Text = words
	return appendSearchFileText(parts, file, partial), nil
}

// appendSearchFileText adds a file block's name as its line of the body,
// then its document's words at hand while the body stays within half of what
// an entry may hold — the page's own words come first — and the beginning of
// one that doesn't fit; partial notes a document whose words are not all in.
func appendSearchFileText(parts []string, file searchFileText, partial *bool) []string {
	if file.Name != "" {
		parts = append(parts, file.Name)
	}
	if file.Partial {
		*partial = true
	}
	if file.Text == "" {
		return parts
	}
	room := maxWorkspaceSearchBodyRunes/2 - searchPartsRunes(parts)
	if length := utf8.RuneCountInString(file.Text); length > room {
		*partial = true
		if room <= 0 {
			return parts
		}
		return append(parts, string([]rune(file.Text)[:room]))
	}
	return append(parts, file.Text)
}

// searchPartsRunes is how many characters a body's parts take, a line break
// after each.
func searchPartsRunes(parts []string) int {
	total := 0
	for _, part := range parts {
		total += utf8.RuneCountInString(part) + 1
	}
	return total
}
