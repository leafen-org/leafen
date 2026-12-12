package app

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A result found by the words of a document said only its page — not which
// of the page's files held them (2026-10-16: a phrase only budget.xlsx holds
// found "문서 모음" and nothing more). The result's line is the words as they
// stand in the search body, which takes a file block's name and a document's
// words as they are, so the file whose name or words hold the line is the one
// it came from: a file block of the page, in the page's order, or else a file
// a database item's property holds, leaving out properties whose access rules
// keep them from search.

// workspaceSearchFileOf names the file a result's line came from, or nothing.
func workspaceSearchFileOf(app core.App, pageID, dataSourceID, line string) (*workspaceSearchFile, error) {
	if line == "" {
		return nil, nil
	}
	found := struct {
		BlockID string `db:"block_id"`
		Name    string `db:"name"`
	}{}
	err := app.DB().NewQuery(`
		SELECT [[block]].[[id]] AS [[block_id]], COALESCE(json_extract([[block]].[[content]], '$.name'), '') AS [[name]]
		FROM {{leafen_blocks}} [[block]]
		LEFT JOIN {{leafen_file_text_extracts}} [[text]] ON [[text]].[[file_id]] = json_extract([[block]].[[content]], '$.fileId')
			AND ([[text]].[[status]] = 'done' OR [[text]].[[partial]] != '')
		WHERE [[block]].[[page_id]] = {:pageId} AND [[block]].[[type]] IN ('file', 'pdf')
			AND (instr(COALESCE([[text]].[[text]], ''), {:line}) > 0
				OR [[block]].[[type]] = 'file' AND instr(trim(COALESCE(json_extract([[block]].[[content]], '$.name'), '')), {:line}) > 0)
		ORDER BY [[block]].[[parent_id]], [[block]].[[position]], [[block]].[[id]]
		LIMIT 1
	`).Bind(dbx.Params{"pageId": pageID, "line": line}).One(&found)
	if err == nil {
		return &workspaceSearchFile{BlockID: found.BlockID, Name: found.Name}, nil
	}
	if !errors.Is(err, sql.ErrNoRows) || dataSourceID == "" {
		return nil, ignoreNoRows(err)
	}
	rules, err := loadDatabasePropertyAccessRules(app, []string{dataSourceID})
	if err != nil {
		return nil, err
	}
	rows := []struct {
		PropertyID string `db:"property_id"`
		Name       string `db:"name"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[value]].[[property_id]], COALESCE(json_extract([[attachment]].[[value]], '$.name'), '') AS [[name]]
		FROM {{leafen_database_row_values}} [[value]]
		CROSS JOIN {{leafen_database_properties}} [[property]] ON [[property]].[[id]] = [[value]].[[property_id]]
		CROSS JOIN json_each(CASE WHEN json_valid([[value]].[[value]]) THEN [[value]].[[value]] ELSE '[]' END) AS [[attachment]]
		CROSS JOIN {{leafen_file_text_extracts}} [[text]] ON [[text]].[[file_id]] = json_extract([[attachment]].[[value]], '$.fileId')
		WHERE [[value]].[[row_id]] = {:rowId} AND [[value]].[[type]] = 'files'
			AND ` + databasePropertyNotTrashedSQL("[[property]].[[id]]") + `
			AND ([[text]].[[status]] = 'done' OR [[text]].[[partial]] != '') AND instr([[text]].[[text]], {:line}) > 0
		ORDER BY [[property]].[[position]], [[property]].[[id]], [[attachment]].[[key]]
	`).Bind(dbx.Params{"rowId": pageID, "line": line}).All(&rows); err != nil {
		return nil, err
	}
	for _, row := range rows {
		if rules[dataSourceID][row.PropertyID] == nil {
			return &workspaceSearchFile{Name: row.Name}, nil
		}
	}
	return nil, nil
}

func ignoreNoRows(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	return err
}

// A page's other files can hold the search's words too: its result named
// only the file its line came from, and its preview put the other files'
// lines under that one file's name (2026-12-09: five files' lines showed
// under "찾기워드.docx"). The result says how many more of the page's files
// hold a keyword, and each highlight says the file it came from.

// workspaceSearchOtherFiles counts a page's file blocks, other than the one
// a result's line came from, whose words hold a keyword of the search.
func workspaceSearchOtherFiles(app core.App, pageID, blockID, plainQuery string) (int, error) {
	words := strings.Fields(plainQuery)
	if blockID == "" || len(words) == 0 {
		return 0, nil
	}
	params := dbx.Params{"pageId": pageID, "blockId": blockID}
	holds := make([]string, 0, len(words))
	for index, word := range words {
		key := fmt.Sprintf("word%d", index)
		params[key] = word
		holds = append(holds, "instr(lower([[text]].[[text]]), lower({:"+key+"})) > 0")
	}
	count := 0
	err := app.DB().NewQuery(`
		SELECT COUNT(DISTINCT [[block]].[[id]]) FROM {{leafen_blocks}} [[block]]
		JOIN {{leafen_file_text_extracts}} [[text]] ON [[text]].[[file_id]] = json_extract([[block]].[[content]], '$.fileId')
			AND ([[text]].[[status]] = 'done' OR [[text]].[[partial]] != '')
		WHERE [[block]].[[page_id]] = {:pageId} AND [[block]].[[type]] IN ('file', 'pdf') AND [[block]].[[id]] != {:blockId}
			AND (` + strings.Join(holds, " OR ") + `)
	`).Bind(params).Row(&count)
	return count, err
}

// workspaceSearchHighlightFiles names the file each of a page's highlights
// came from, nil for the page's own lines; none at all when every line is
// the page's own.
func workspaceSearchHighlightFiles(app core.App, pageID string, highlights []string) ([]*workspaceSearchFile, error) {
	files := make([]*workspaceSearchFile, len(highlights))
	named := false
	for index, highlight := range highlights {
		line := strings.TrimSpace(highlight)
		line = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(line, workspaceSearchHighlightCut), workspaceSearchHighlightCut))
		file, err := workspaceSearchFileOf(app, pageID, "", line)
		if err != nil {
			return nil, err
		}
		files[index], named = file, named || file != nil
	}
	if !named {
		return nil, nil
	}
	return files, nil
}
