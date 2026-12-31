package app

import (
	"context"
	"encoding/json"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/bringin"
)

// Words someone outside wrote are theirs wherever they stand here. People make
// what they were given their own: a line of it goes to a page of theirs, a
// template of it fills one, a synced block shows it on another, a page goes
// out in a file and comes back. An agent that reads them there has read what
// came from outside as much as one that reads the page they came on.
//
// So a page says it of itself (leafen_brought_pages) from when it takes words
// of one that does, and says it still once that one is gone: whatever on this
// server puts one page's words on another tells carryBroughtIn, and a copy job
// keepBroughtInCopies. What only shows another's, a synced block's copy, is
// followed as it is read (outsideShownSQL), as it shows what is there then.
// What a person types or pastes themselves is theirs to judge.

// broughtPagesSQL are, of the pages in the table of, those that came from
// outside: itself, or the page of the database it is a row or a template of.
func broughtPagesSQL(of string) string {
	return `SELECT [[page_id]] FROM {{leafen_brought_pages}} WHERE [[page_id]] IN (
			SELECT [[page]] FROM ` + of + `
			UNION SELECT [[page_id]] FROM {{leafen_database_rows}} WHERE [[id]] IN (SELECT [[page]] FROM ` + of + `)
			UNION SELECT [[page_id]] FROM {{leafen_database_templates}} WHERE [[id]] IN (SELECT [[page]] FROM ` + of + `))`
}

// outsideShownSQL is the table shown of the pages in the table given and those
// whose words their synced blocks show: an original's page, and those shown by
// the synced blocks inside that original, however deep. A line is a page all of
// which is shown, or with block the original on it that is. Which of the
// page's synced blocks are inside is found from each of those, copy, upward by
// at: a long original has many blocks and few of them. A copy may show a whole
// page's body (synced_block_page_original.go).
var outsideShownSQL = `[[shown]]([[page]], [[block]], [[copy]], [[at]]) AS (
		SELECT [[page]], '', '', '' FROM [[given]]
		UNION SELECT ` + outsideOriginalSQL + ` FROM [[shown]]
			CROSS JOIN {{leafen_blocks}} [[copy]] ON [[copy]].[[page_id]] = [[shown]].[[page]] AND [[copy]].[[type]] = 'synced_block'
			LEFT JOIN {{leafen_blocks}} [[original]] ON [[original]].[[id]] = ` + outsideOriginalID + `
			WHERE [[shown]].[[copy]] = '' AND [[shown]].[[block]] = '' AND ` + outsideOriginalID + ` != ''
		UNION SELECT [[shown]].[[page]], [[shown]].[[block]], [[copy]].[[id]], [[copy]].[[id]] FROM [[shown]]
			CROSS JOIN {{leafen_blocks}} [[copy]] ON [[copy]].[[page_id]] = [[shown]].[[page]] AND [[copy]].[[type]] = 'synced_block'
			WHERE [[shown]].[[copy]] = '' AND [[shown]].[[block]] != '' AND ` + outsideOriginalID + ` != ''
		UNION SELECT [[shown]].[[page]], [[shown]].[[block]], [[shown]].[[copy]], [[holds]].[[parent_id]] FROM [[shown]]
			CROSS JOIN {{leafen_blocks}} [[holds]] ON [[holds]].[[id]] = [[shown]].[[at]]
			WHERE [[shown]].[[copy]] != '' AND [[shown]].[[at]] != [[shown]].[[block]] AND [[holds]].[[parent_id]] != ''
		UNION SELECT ` + outsideOriginalSQL + ` FROM [[shown]]
			CROSS JOIN {{leafen_blocks}} [[copy]] ON [[copy]].[[id]] = [[shown]].[[copy]]
			LEFT JOIN {{leafen_blocks}} [[original]] ON [[original]].[[id]] = ` + outsideOriginalID + `
			WHERE [[shown]].[[copy]] != '' AND [[shown]].[[at]] = [[shown]].[[block]])`

const (
	// outsideOriginalID is the block or the page the synced block copy shows.
	outsideOriginalID  = `TRIM(COALESCE(` + notionSyncedCopyOriginalSQL + `, ''))`
	outsideOriginalSQL = `COALESCE([[original]].[[page_id]], ` + outsideOriginalID + `), COALESCE([[original]].[[id]], ''), '', ''`
)

// broughtPageAmong is one of the pages that came from outside, where any of
// these is one, shows one in a synced block or by its values
// (broughtShownByValues), or is a row of a database on one, or where one shows
// any of the files; "" for none.
func broughtPageAmong(app core.App, pages, files []string) (string, error) {
	pageID, any := "", false
	if len(pages) == 0 && len(files) == 0 {
		return "", nil
	}
	if err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_brought_pages}})`).Row(&any); err != nil || !any {
		return "", err
	}
	pageIDs, _ := json.Marshal(pages)
	fileIDs, _ := json.Marshal(files)
	params := dbx.Params{"pages": string(pageIDs), "files": string(fileIDs)}
	given := `[[given]]([[page]]) AS (SELECT [[value]] FROM json_each({:pages})
		UNION SELECT [[page_id]] FROM {{leafen_file_references}} WHERE [[file_id]] IN (SELECT [[value]] FROM json_each({:files}))
		UNION SELECT [[owner_id]] FROM {{leafen_file_references}} WHERE [[file_id]] IN (SELECT [[value]] FROM json_each({:files})))`
	if found, err := queryRow(app.DB().NewQuery(`WITH `+given+` `+broughtPagesSQL("[[given]]")+` LIMIT 1`).Bind(params), &pageID); err != nil || found || len(pages) == 0 {
		return pageID, err
	}
	if found, err := queryRow(app.DB().NewQuery(`WITH RECURSIVE [[given]]([[page]]) AS (SELECT [[value]] FROM json_each({:pages})), `+
		outsideShownSQL+` `+broughtPagesSQL("[[shown]]")+` LIMIT 1`).Bind(dbx.Params{"pages": string(pageIDs)}), &pageID); err != nil || found {
		return pageID, err
	}
	return broughtShownByValues(app, pages)
}

// carryBroughtIn has pages read as ones that came from outside once they take
// words of another that did, rows and templates of a database too. One that
// says so already stays as it is.
func carryBroughtIn(app core.App, fromID string, toIDs ...string) error {
	to, err := json.Marshal(slices.DeleteFunc(toIDs, func(id string) bool { return id == fromID }))
	if err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`WITH [[given]]([[page]]) AS (SELECT {:from}),
			[[brought]]([[bring_in]]) AS (SELECT [[bring_in]] FROM {{leafen_brought_pages}} WHERE [[page_id]] IN (` + broughtPagesSQL("[[given]]") + `) LIMIT 1)
		INSERT OR IGNORE INTO {{leafen_brought_pages}} ([[page_id]], [[bring_in]])
		SELECT [[page]].[[id]], [[brought]].[[bring_in]] FROM [[brought]] CROSS JOIN json_each({:to}) [[one]]
			CROSS JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]] = [[one]].[[value]]`).
		Bind(dbx.Params{"to": string(to), "from": fromID}).Execute()
	return err
}

// carryingBroughtFile is the context of a request that puts a page's file in
// another service here, which says there what it is.
func carryingBroughtFile(ctx context.Context, app core.App, fileID string) (context.Context, error) {
	pageID, err := broughtPageAmong(app, nil, []string{fileID})
	if err != nil || pageID == "" {
		return ctx, err
	}
	of := ""
	_, err = queryRow(app.DB().NewQuery(`SELECT [[bring_in]] FROM {{leafen_brought_pages}} WHERE [[page_id]] = {:page}`).Bind(dbx.Params{"page": pageID}), &of)
	return bringin.Carrying(ctx, of), err
}

// carryBroughtIn has the rows a button or an automation of a page wrote on
// another's database, once its steps gave them words, say what that page does.
func (write interactiveAutomationOtherPageWrite) carryBroughtIn(app core.App) error {
	rows := []string{}
	for _, operation := range write.Operations {
		if operation.Row == nil {
			continue
		}
		for _, value := range operation.Row.Values {
			if value.Type == graphValueTypeTitle || value.Type == graphValueTypeRichText || value.Type == graphValueTypeURL {
				rows = append(rows, operation.Row.ID)
				break
			}
		}
	}
	if write.From == "" || len(rows) == 0 {
		return nil
	}
	return carryBroughtIn(app, write.From, rows...)
}

// keepBroughtInCopies has the copies a job made of pages that came from
// outside, and of rows of a database that did, read as such: a page brought in
// to be filled in is copied each time.
func keepBroughtInCopies(app core.App, jobID string) error {
	_, err := app.DB().NewQuery(`INSERT OR IGNORE INTO {{leafen_brought_pages}} ([[page_id]], [[bring_in]])
		SELECT [[copy]].[[id]], [[brought]].[[bring_in]] FROM {{leafen_page_duplication_identity_map}} [[made]]
		JOIN {{leafen_pages}} [[copy]] ON [[copy]].[[id]] = [[made]].[[target_id]]
		JOIN {{leafen_brought_pages}} [[brought]] ON [[brought]].[[page_id]] = [[made]].[[source_id]]
			OR [[brought]].[[page_id]] = (SELECT [[page_id]] FROM {{leafen_database_rows}} WHERE [[id]] = [[made]].[[source_id]])
		WHERE [[made]].[[job_id]] = {:job}`).Bind(dbx.Params{"job": jobID}).Execute()
	return err
}

// An archive this server made says of each page which of them it is, by the
// bringing in it came by, and one brought back here says it again
// (archiveBroughtIn.keep). A file from anywhere else is all from outside.

// workspaceExportBroughtPatch is what a page's or a row's line adds where the
// page came from outside; '{}' for one made here.
func workspaceExportBroughtPatch(pageID string) string {
	return `COALESCE((SELECT json_object('broughtIn', [[brought]].[[bring_in]]) FROM {{leafen_brought_pages}} [[brought]]
		WHERE [[brought]].[[page_id]] = ` + pageID + `), '{}')`
}

// archiveBroughtIn is what such a line says of itself: nil for a page made
// here.
type archiveBroughtIn struct {
	BroughtIn *string `json:"broughtIn,omitempty"`
}

// keep has a page an archive brought back read as what it was.
// Where the archive is another server's all of its pages are marked once they
// are in, whatever it says of them (keepBroughtPages).
func (line archiveBroughtIn) keep(app core.App, pageID string) error {
	if line.BroughtIn == nil {
		return nil
	}
	_, err := app.DB().NewQuery(`INSERT OR IGNORE INTO {{leafen_brought_pages}} ([[page_id]], [[bring_in]])
		SELECT [[id]], {:bringIn} FROM {{leafen_pages}} WHERE [[id]] = {:page}`).
		Bind(dbx.Params{"page": pageID, "bringIn": *line.BroughtIn}).Execute()
	return err
}
