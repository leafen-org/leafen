package app

import (
	"database/sql"
	"errors"
	"strings"
)

// What an archive's settings, actions and block contents name — a property a
// chart stacks by, a template a button uses, the rows a filter holds, a
// total keyed by its column — takes the name the restored thing has, by the
// name itself, whatever field holds it: an ID is made of so many letters
// that a word is never one by chance. The fields the import knows (a source
// it can't do without, a link kept when its page isn't here) are read by
// their own rules first (rewriteWorkspaceImportArchiveNode). Read by a list
// of fields alone, a name in a field the list lacked came in as it was,
// naming nothing here: a linked table on a database page showed no rows, a
// table lost its totals, a button made its pages without their template
// (2026-12-22).

// workspaceImportArchiveNamedKinds are the kinds a name is looked up among,
// first to last: a sub-page's block has its page's ID, and names the page.
var workspaceImportArchiveNamedKinds = []string{
	workspaceExportItemProperty, workspaceExportItemView, workspaceExportItemDataSource, workspaceExportItemPage,
	workspaceExportItemRow, workspaceExportItemTemplate, workspaceExportItemBlock, workspaceExportItemRowPageBlock,
	workspaceExportItemComment, workspaceExportItemCustomEmoji,
}

// workspaceImportArchiveIDShaped reports whether a value has the form of an
// ID a Leafen server makes: a UUID, a record's fifteen letters and digits —
// capitals among them in what a move from another tool made — or that of a
// relation Leafen makes for sub-items, a wiki's sub-pages or dependencies, a
// word and twenty-four hexadecimal digits (databaseSubitemPairIDsFor).
// Another tool's bundle may name things by words ("status"), which only the
// fields that hold such names are read as.
func workspaceImportArchiveIDShaped(value string) bool {
	switch len(value) {
	case 15:
		return validNotionCompatibleInternalID(value)
	case 36:
		return mcpUUIDShaped(value)
	}
	at := strings.LastIndexByte(value, '-')
	return at > 0 && len(value)-at-1 == 24 && strings.Trim(value[at+1:], "0123456789abcdef") == ""
}

// workspaceImportArchiveNamed is the restored thing a value names, of any
// kind, or who a moved workspace's person is here: the account they were
// paired with, or the stand-in of one not paired, by which everything that
// names them reads their name and is theirs once they are paired
// (imported_people_mapping_apply.go) — whom a button notifies, whom a to-do
// is given to, whom a filter or a condition compares —, or whom the workspace
// had invited, by their ID here (workspace_move_invitees.go). A group's key and a
// formula name them within (workspace_import_archive_people_within.go).
// False for a value that names nothing the archive holds.
func workspaceImportArchiveNamed(db *sql.DB, field, value string) (string, bool, error) {
	if workspaceFormulaFields[field] {
		return peopleNamedWithin(value, func(id string) (string, bool, error) {
			person, _, known, err := workspaceImportArchivePerson(db, id)
			return person, known, err
		})
	}
	if prefix, id, key := workspaceGroupKeyNamed(value); key {
		target, found, err := workspaceImportArchiveNamed(db, "", id)
		return prefix + target, found, err
	}
	if !workspaceImportArchiveIDShaped(value) {
		return value, false, nil
	}
	kinds := make([]any, 0, len(workspaceImportArchiveNamedKinds)+1)
	order := &strings.Builder{}
	kinds = append(kinds, value)
	for index, kind := range workspaceImportArchiveNamedKinds {
		kinds = append(kinds, kind)
		order.WriteString(" WHEN '" + kind + "' THEN " + string(rune('0'+index)))
	}
	var target string
	err := db.QueryRow(`
		SELECT target_id FROM mappings WHERE source_id = ? AND kind IN (?`+
		strings.Repeat(", ?", len(workspaceImportArchiveNamedKinds)-1)+`)
		ORDER BY CASE kind`+order.String()+` END LIMIT 1
	`, kinds...).Scan(&target)
	if err == nil {
		return target, true, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", false, workspaceImportStorageError(err)
	}
	if len(value) != workspaceMoveAccountIDLength && !peopleValueInviteeIDShape(value) {
		return value, false, nil
	}
	person, _, known, err := workspaceImportArchivePerson(db, value)
	if err != nil {
		return "", false, err
	}
	return person, known, nil
}

// renameWorkspaceImportArchiveNamedKeys gives a map's keys that name an
// archived thing the restored one's name: settings keyed by properties.
func renameWorkspaceImportArchiveNamedKeys(db *sql.DB, value map[string]any) error {
	renamed := map[string]any{}
	for key, child := range value {
		target, found, err := workspaceImportArchiveNamed(db, "", key)
		if err != nil {
			return err
		}
		if found && target != key {
			renamed[target] = child
			delete(value, key)
		}
	}
	for key, child := range renamed {
		value[key] = child
	}
	return nil
}
