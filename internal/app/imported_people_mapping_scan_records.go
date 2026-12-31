package app

import (
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Someone may be named by no page's words or values and still have made a
// page, changed a block, written a comment, reacted, verified a page, made a
// version or followed a page there: the records that name who did something, which a mapping makes the member's
// too (mapImportedPeopleRecords). The scan lists them after those the pages
// name, with nothing counted. Read from the pages' contents alone, a moved
// workspace's member who only commented was in no list, and what they did
// could never be theirs.

// importedPeopleRecordPages is how many pages of someone's records are looked
// at together for one the scanning person may change.
const importedPeopleRecordPages = 32

// importedPeopleRecordsRead stands in a scan's cursor for a person whose
// records are read: it sorts after every page's ID.
const importedPeopleRecordsRead = "~read"

// importedPeopleRecords are the records that name who did something, the
// largest last: who, the page they are of, and where they are kept — where
// people alone are asked for, without the page, which finding it for each row
// would take.
var importedPeopleRecords = []struct{ source, page, people, from string }{
	{"[[kept]].[[created_source]]", "[[kept]].[[page_id]]", "", importedPageAuthorsSQL},
	{"[[kept]].[[edited_source]]", "[[kept]].[[page_id]]", "", importedPageAuthorsSQL},
	{"[[kept]].[[user_id]]", "[[kept]].[[page_id]]", "",
		"{{leafen_page_reactions}} AS [[kept]] WHERE [[kept]].[[workspace_id]]={:workspaceId}"},
	{"[[kept]].[[source_id]]", "[[comment]].[[page_id]]", "{{leafen_imported_comment_authors}} AS [[kept]] WHERE 1",
		"{{leafen_imported_comment_authors}} AS [[kept]]" + importedRecordCommentSQL},
	{"[[kept]].[[user_id]]", "[[comment]].[[page_id]]", "{{leafen_comment_reactions}} AS [[kept]] WHERE 1",
		"{{leafen_comment_reactions}} AS [[kept]]" + importedRecordCommentSQL},
	// Who verified a page or a database, and who owns one so.
	{"[[kept]].[[verified_by]]", "[[kept]].[[id]]", "",
		"{{leafen_pages}} AS [[kept]] WHERE [[kept]].[[workspace]]={:workspaceId} AND [[kept]].[[verified_at]]!=''"},
	{"[[kept]].[[verified_by]]", "[[kept]].[[page_id]]", "",
		"{{leafen_data_sources}} AS [[kept]] WHERE [[kept]].[[workspace_id]]={:workspaceId} AND [[kept]].[[verified_at]]!=''"},
	{"[[kept]].[[user_id]]", "[[kept]].[[page_id]]", "{{leafen_wiki_page_owners}} AS [[kept]] WHERE 1",
		"{{leafen_wiki_page_owners}} AS [[kept]] JOIN {{leafen_pages}} AS [[owned]] ON [[owned]].[[id]]=[[kept]].[[page_id]]" +
			" WHERE [[owned]].[[workspace]]={:workspaceId}"},
	// What they set for themselves where a workspace moved from; a guest's is
	// their address's (workspace_move_own_settings.go).
	{"[[kept]].[[cursor]]", "json_extract([[place]].[[value]], '$.pageId')", "{{leafen_jobs}} AS [[kept]]" + importedOwnSettingsSQL,
		"{{leafen_jobs}} AS [[kept]] JOIN json_each([[kept]].[[payload_json]], '$.places') AS [[place]]" + importedOwnSettingsSQL},
	// Read, as the versions are, by the index that names who made each: by the
	// workspace's, a person took as long as all of its blocks or versions do.
	{"[[kept]].[[created_source]]", "[[block]].[[page_id]]",
		"{{leafen_notion_imported_block_authors}} AS [[kept]] WHERE [[kept]].[[created_source]]!=''",
		"{{leafen_notion_imported_block_authors}} AS [[kept]] INDEXED BY [[idx_leafen_notion_imported_block_authors_created]]" +
			importedRecordBlockSQL + " AND [[kept]].[[created_source]]!=''"},
	{"[[kept]].[[edited_source]]", "[[block]].[[page_id]]",
		"{{leafen_notion_imported_block_authors}} AS [[kept]] WHERE [[kept]].[[edited_source]]!=''",
		"{{leafen_notion_imported_block_authors}} AS [[kept]] INDEXED BY [[idx_leafen_notion_imported_block_authors_edited]]" +
			importedRecordBlockSQL + " AND [[kept]].[[edited_source]]!=''"},
	{"[[kept]].[[actor_id]]", "[[kept]].[[page_id]]", "",
		"{{leafen_page_history_versions}} AS [[kept]] INDEXED BY [[idx_leafen_page_history_versions_workspace_time]]" +
			" WHERE [[kept]].[[workspace_id]]={:workspaceId}"},
}

const (
	importedPageAuthorsSQL   = "{{leafen_notion_imported_authors}} AS [[kept]] WHERE [[kept]].[[workspace_id]]={:workspaceId}"
	importedRecordCommentSQL = " JOIN {{leafen_comments}} AS [[comment]] ON [[comment]].[[id]]=[[kept]].[[comment_id]]" +
		" WHERE [[comment]].[[workspace_id]]={:workspaceId}"
	importedOwnSettingsSQL = " WHERE [[kept]].[[workspace_id]]={:workspaceId} AND [[kept]].[[kind]]='" + movedOwnSettingsJobKind + "' AND json_extract([[kept]].[[payload_json]], '$.address') IS NULL"
	importedRecordBlockSQL = " JOIN {{leafen_blocks}} AS [[block]] ON [[block]].[[id]]=[[kept]].[[block_id]]" +
		" WHERE +[[block]].[[workspace_id]]={:workspaceId}"
)

// importedPersonRecorded is someone a kind of record (importedPeopleRecords)
// names.
type importedPersonRecorded struct {
	SourceID string `db:"source"`
	Record   int    `db:"record"`
}

// scanImportedPeopleRecords lists the people the records of the mapping's
// pages (importedPeopleMappingPagesSQL) name, from the cursor's on; false
// when the result filled, or a turn's pages were looked at, before the last.
func scanImportedPeopleRecords(app core.App, ownerID string, cursor *importedPeopleScanCursor, result *notionImportedPeopleScanResult, access importedPeoplePageAccess) (bool, error) {
	recorded, err := importedPeopleWithRecords(app, cursor.WorkspaceID, cursor.SourceID)
	if err != nil {
		return false, err
	}
	for _, person := range recorded {
		if person.SourceID == cursor.SourceID && (person.Record < cursor.Record || cursor.PageID == importedPeopleRecordsRead) {
			continue
		}
		if person.SourceID != cursor.SourceID || person.Record != cursor.Record {
			cursor.SourceID, cursor.Record, cursor.PageID = person.SourceID, person.Record, ""
		}
		if len(result.People) == notionImportedPeopleItems {
			return false, nil
		}
		pageID, more, err := importedPersonRecordPage(app, ownerID, cursor, access)
		if err != nil {
			return false, err
		}
		if pageID != "" {
			appendImportedPeopleSources(result, []importedPeopleSource{{SourceID: person.SourceID, PageID: pageID}}, 0, false)
			cursor.PageID = importedPeopleRecordsRead
		} else if more {
			return false, nil
		}
	}
	return true, nil
}

// importedPeopleWithRecords are the imported people records name, from one
// on, in order, each with the kinds of record that do: no other is looked
// through for them. A record kept without its workspace may be another's:
// its page says so (importedPersonRecordPage).
func importedPeopleWithRecords(app core.App, workspaceID, from string) ([]importedPersonRecorded, error) {
	selects := make([]string, 0, len(importedPeopleRecords))
	for index, record := range importedPeopleRecords {
		place := record.people
		if place == "" {
			place = record.from
		}
		named := make([]string, 0, len(importedPeopleSourcePrefixes))
		for _, prefix := range importedPeopleSourcePrefixes {
			// From the prefix to the letter after its last.
			named = append(named, record.source+`>='`+prefix+`' AND `+record.source+`<'`+prefix[:len(prefix)-1]+`;'`)
		}
		selects = append(selects, `SELECT DISTINCT `+record.source+` AS [[source]], `+strconv.Itoa(index)+` AS [[record]] FROM `+place+
			` AND (`+strings.Join(named, " OR ")+`)`)
	}
	people := []importedPersonRecorded{}
	err := app.DB().NewQuery(`SELECT [[source]], [[record]] FROM (` + strings.Join(selects, "\nUNION ALL ") + `)
		WHERE [[source]]>={:from} ORDER BY [[source]], [[record]]`).
		Bind(dbx.Params{"workspaceId": workspaceID, "from": from}).All(&people)
	return people, err
}

// importedPersonRecordPage is a page the scanning person may change whose
// record of the cursor's kind names its person, "" for none: one of the first
// few records' first, which most often says so with none of the rest read,
// then of the next pages in order, the cursor at the last looked at and more
// true while there may be others.
func importedPersonRecordPage(app core.App, ownerID string, cursor *importedPeopleScanCursor, access importedPeoplePageAccess) (string, bool, error) {
	firsts := []string{" LIMIT {:limit}", ""}
	if cursor.PageID != "" {
		firsts = firsts[1:]
	}
	more := false
	for _, first := range firsts {
		record, pages := importedPeopleRecords[cursor.Record], []string{}
		if err := app.DB().NewQuery(`
			SELECT [[page]].[[id]] FROM {{leafen_pages}} [[page]]
			WHERE [[page]].[[id]] IN (SELECT ` + record.page + ` FROM ` + record.from + ` AND ` + record.source + `={:sourceId}` + first + `)
				AND ` + importedPeopleMappingPagesSQL("[[page]]") + ` AND [[page]].[[id]]>{:pageId}
			ORDER BY [[page]].[[id]] LIMIT {:limit}
		`).Bind(dbx.Params{
			"workspaceId": cursor.WorkspaceID, "owner": ownerID, "sourceId": cursor.SourceID, "pageId": cursor.PageID,
			"limit": importedPeopleRecordPages,
		}).Column(&pages); err != nil {
			return "", false, err
		}
		for _, pageID := range pages {
			if editable, err := access.editable(app, cursor.PrincipalID, pageID); err != nil || editable {
				return pageID, false, err
			}
		}
		if first == "" && len(pages) > 0 {
			cursor.PageID, more = pages[len(pages)-1], len(pages) == importedPeopleRecordPages
		}
	}
	return "", more, nil
}
