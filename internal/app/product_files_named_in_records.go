package app

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// Some records name an uploaded file inside their own text: a form's cover and
// icon in its view's settings, a picture a button adds, an icon in a
// property's settings, a file an automation gives. Of a view, a property and
// a button, whoever may give the file makes a reference to it too, which opens
// it (settings_file_references.go); one named without one is held all the same.
// The file is theirs as a page's picture is the page's, so the cleanup of
// files nothing holds leaves a file any of these records still names, in
// whatever field: they are asked for the file's ID in their whole text, not
// for the fields known today, so a setting added later keeps its files too.
// Before, a form's cover was deleted a day after it was uploaded while the
// form still named it.
//
// Finding a name reads a workspace's every such record, so it is asked when a
// file would otherwise go — its cleanup came due, a pass looks for uploads
// nothing holds, someone deletes it — and never in a write: a file let go of
// there is only scheduled, and looked for before it goes. A turn's files are
// looked for together, the records read once (productFileNamedReader).

// productFileNamingRecords are those records: where to read them (each as
// [[naming]], with its page), their workspace and the text that may name a file.
var productFileNamingRecords = []productFileNamingRecord{
	// A view's settings: a form's cover and icon, the view's own icon.
	{from: `{{leafen_database_views}} AS [[naming]]`, text: `[[naming]].[[config]]`},
	// A property's settings: its icon, what a button property does.
	{from: `{{leafen_database_properties}} AS [[naming]]`, text: `[[naming]].[[config]]`},
	{from: `{{leafen_database_automation_definitions}} AS [[naming]]`, text: `[[naming]].[[action_json]]`,
		narrow: ` AND [[naming]].[[status]] <> 'deleted'`},
	// A files value kept from before its property changed type, for the
	// change to be taken back.
	{from: `{{leafen_database_property_conversions}} AS [[naming]] JOIN {{leafen_database_property_conversion_cells}} AS [[naming_cell]]
			ON [[naming_cell]].[[conversion_id]] = [[naming]].[[id]]`, text: `[[naming_cell]].[[value]]`,
		narrow: ` AND [[naming_cell]].[[value_type]] = '` + graphValueTypeFiles + `'`},
	// A deleted database's block, whose icon comes back with it.
	{from: `{{leafen_deleted_databases}} AS [[naming]]`, text: `[[naming]].[[block_content]]`},
	// Its views of other databases' sources, a form's cover say.
	{from: `{{leafen_deleted_databases}} AS [[naming]]`, text: `[[naming]].[[linked_views]]`},
	// What a button block does, found by its page: blocks have no index of
	// their kinds by workspace. One in block trash is found by the workspace.
	{from: `{{leafen_pages}} AS [[naming_page]] CROSS JOIN {{leafen_blocks}} AS [[naming]] INDEXED BY [[idx_leafen_blocks_search_projection]]
			ON [[naming]].[[page_id]] = [[naming_page]].[[id]] AND [[naming]].[[type]] = '` + graphBlockTypeButton + `'`,
		workspace: `[[naming_page]].[[workspace]]`, text: `[[naming]].[[content]]`},
	{from: `{{leafen_block_trash_tombstones}} AS [[naming]]`, text: `[[naming]].[[snapshot_json]]`},
	// What came from outside turned off, a step that gives the file beside a
	// picture of another site's: nothing else names it till it is on.
	{from: `{{leafen_held_things}} AS [[naming]]`, text: `[[naming]].[[value_json]]`},
	// What an import has brought before a page holds it, till it is done or
	// canceled: one takes days, and one that failed may be gone on with.
	{from: `{{leafen_jobs}} AS [[naming_job]] JOIN {{leafen_notion_import_file_tasks}} AS [[naming]] ON [[naming]].[[job_id]] = [[naming_job]].[[id]]`,
		workspace: `[[naming_job]].[[workspace_id]]`, text: `[[naming]].[[file_id]]`,
		narrow: ` AND [[naming_job]].[[status]] NOT IN ('` + durableJobStatusCompleted + `', '` + durableJobStatusCanceled + `') AND [[naming]].[[file_id]] <> ''`, ofNoPage: true},
	{from: `{{leafen_jobs}} AS [[naming_job]] JOIN {{leafen_workspace_import_batch_items}} AS [[naming]] ON [[naming]].[[job_id]] = [[naming_job]].[[id]]`,
		workspace: `[[naming_job]].[[workspace_id]]`, text: `[[naming]].[[file_id]]`,
		narrow: ` AND [[naming_job]].[[status]] NOT IN ('` + durableJobStatusCompleted + `', '` + durableJobStatusCanceled + `') AND [[naming]].[[file_id]] <> ''`, ofNoPage: true},
}

// productFileNamingRecord is one of them; ofNoPage says it is no page's, so
// that naming a file opens it to nobody and no page takes it along.
type productFileNamingRecord struct {
	from, workspace, text, narrow string
	ofNoPage                      bool
}

// selectSQL reads what (SQL on [[naming]]) of the workspace's records.
func (records productFileNamingRecord) selectSQL(what, workspaceID string) string {
	return `SELECT ` + what + ` FROM ` + records.from + ` WHERE ` +
		cmp.Or(records.workspace, `[[naming]].[[workspace_id]]`) + ` = ` + workspaceID + records.narrow
}

// productFileNamingSQL is those of the records, in the workspace, naming the file, each
// read as what (SQL on [[naming]]) and joined by between. fileID and
// workspaceID are SQL naming them.
func productFileNamingSQL(records []productFileNamingRecord, what, between, fileID, workspaceID string, whole func(string) string) string {
	queries := make([]string, len(records))
	for index, naming := range records {
		queries[index] = whole(naming.selectSQL(what, workspaceID) + ` AND instr(` + naming.text + `, ` + fileID + `) > 0`)
	}
	return strings.Join(queries, between)
}

// productFileNamingPageRecords are those of the records that are a page's.
func productFileNamingPageRecords() []productFileNamingRecord {
	return slices.DeleteFunc(slices.Clone(productFileNamingRecords), func(records productFileNamingRecord) bool { return records.ofNoPage })
}

// productFileNamedInRecordsSQL is SQL saying a record of the workspace names
// the file in its text.
func productFileNamedInRecordsSQL(fileID, workspaceID string) string {
	return `(` + productFileNamingSQL(productFileNamingRecords, `1`, `
		OR `, fileID, workspaceID, func(query string) string { return `EXISTS (` + query + `)` }) + `)`
}

// productFileNamingPages are the pages whose records name the file.
func productFileNamingPages(app core.App, workspaceID, fileID string) ([]string, error) {
	pageIDs := []string{}
	err := app.DB().NewQuery(productFileNamingSQL(productFileNamingPageRecords(), `[[naming]].[[page_id]]`, `
		UNION `, `{:file}`, `{:workspace}`, func(query string) string { return query })).
		Bind(dbx.Params{"workspace": workspaceID, "file": fileID}).Column(&pageIDs)
	return pageIDs, err
}

// productFileNamedReader answers whether a workspace's records name a file,
// having read them once: every word in their text of a file ID's shape.
type productFileNamedReader struct {
	ctx        context.Context
	app        core.App
	workspaces map[string]map[string]struct{}
}

func newProductFileNamedReader(ctx context.Context, app core.App) *productFileNamedReader {
	return &productFileNamedReader{ctx: ctx, app: app, workspaces: map[string]map[string]struct{}{}}
}

func (reader *productFileNamedReader) names(workspaceID, fileID string) (bool, error) {
	named, read := reader.workspaces[workspaceID]
	if !read {
		named = map[string]struct{}{}
		for _, records := range productFileNamingRecords {
			if err := reader.read(records, workspaceID, named); err != nil {
				return false, err
			}
		}
		reader.workspaces[workspaceID] = named
	}
	_, found := named[fileID]
	return found, nil
}

func (reader *productFileNamedReader) read(records productFileNamingRecord, workspaceID string, named map[string]struct{}) error {
	rows, err := reader.app.DB().NewQuery(records.selectSQL(records.text, "{:workspace}")).WithContext(reader.ctx).
		Bind(dbx.Params{"workspace": workspaceID}).Rows()
	if err != nil {
		return err
	}
	defer rows.Close()
	text := sql.RawBytes{}
	for rows.Next() {
		if err := rows.Scan(&text); err != nil {
			return err
		}
		addFileNameWords(named, text)
	}
	return rows.Err()
}

// productFileIDLength is a file's ID's length (workspaceExportFileRecordIDPattern).
const productFileIDLength = 15

func fileIDByte(char byte) bool {
	return 'a' <= char && char <= 'z' || '0' <= char && char <= '9' || 'A' <= char && char <= 'Z' || char == '_' || char == '-'
}

// addFileNameWords adds to words every word of the text of a file's ID's
// shape: each may name a file, in whatever field it stands.
func addFileNameWords(words map[string]struct{}, text []byte) {
	gathering := fileNameWords{words: words}
	_, _ = gathering.Write(text)
	gathering.end(nil)
}

// fileNameWords gathers such words from a text written to it a part at a
// time, a word cut between two parts whole; end(nil) ends the text.
type fileNameWords struct {
	words map[string]struct{}
	open  []byte
}

func (gathering *fileNameWords) Write(text []byte) (int, error) {
	start := 0
	for at, char := range text {
		if fileIDByte(char) {
			continue
		}
		gathering.end(text[start:at])
		start = at + 1
	}
	// Of a word still open, no more than tells it is too long is kept.
	rest := text[start:]
	gathering.open = append(gathering.open, rest[:min(len(rest), max(0, productFileIDLength+1-len(gathering.open)))]...)
	return len(text), nil
}

func (gathering *fileNameWords) end(word []byte) {
	if len(gathering.open) > 0 {
		word = append(gathering.open, word...)
		gathering.open = gathering.open[:0]
	}
	if len(word) == productFileIDLength {
		gathering.words[string(word)] = struct{}{}
	}
}

// productFileCleanupsNamed are the files of these cleanups a record names,
// one already being deleted aside: its bytes may be gone.
func productFileCleanupsNamed(
	ctx context.Context, app core.App, cleanups []storedProductFileReferenceCleanup,
) (map[string]struct{}, error) {
	reader, kept := newProductFileNamedReader(ctx, app), map[string]struct{}{}
	for _, cleanup := range cleanups {
		if cleanup.Status != fileReferenceCleanupStatusPending {
			continue
		}
		if named, err := reader.names(cleanup.WorkspaceID, cleanup.FileID); err != nil {
			return nil, err
		} else if named {
			kept[cleanup.FileID] = struct{}{}
		}
	}
	return kept, nil
}

// recordNamedFileIDs are the uploaded files a record's JSON text names, by
// their IDs or their addresses, in any field. A word may look like an ID, so
// a caller asks for the files.
func recordNamedFileIDs(text string) []string {
	value := any(nil)
	if text == "" || json.Unmarshal([]byte(text), &value) != nil {
		return nil
	}
	named := []string{}
	var walk func(any)
	walk = func(value any) {
		switch typed := value.(type) {
		case string:
			if fileID, managed := productFilePresentationID(typed); managed && !slices.Contains(named, fileID) {
				named = append(named, fileID)
			}
		case []any:
			for _, child := range typed {
				walk(child)
			}
		case map[string]any:
			for _, child := range typed {
				walk(child)
			}
		}
	}
	walk(value)
	return named
}

// settleRecordNamedFiles keeps the files a view's or a property's settings
// name now, taking back a cleanup already scheduled for them, and lets go of
// those they named before the usual way: a short wait, then the cleanup. A
// file already being deleted is left to that. Their references are
// placeSettingsFiles's.
func settleRecordNamedFiles(app core.App, workspaceID, before, after string) error {
	if before == after {
		return nil
	}
	had, has := recordNamedFileIDs(before), recordNamedFileIDs(after)
	if len(has) > 0 {
		encoded, err := json.Marshal(has)
		if err != nil {
			return err
		}
		if _, err := app.DB().NewQuery(`DELETE FROM {{leafen_file_reference_cleanups}}
			WHERE [[file_id]] IN (SELECT [[value]] FROM json_each({:ids})) AND [[workspace_id]] = {:workspace} AND [[status]] = {:pending}`).
			Bind(dbx.Params{"ids": string(encoded), "workspace": workspaceID, "pending": fileReferenceCleanupStatusPending}).Execute(); err != nil {
			return err
		}
	}
	gone := slices.DeleteFunc(had, func(fileID string) bool { return slices.Contains(has, fileID) })
	if len(gone) == 0 {
		return nil
	}
	encoded, err := json.Marshal(gone)
	if err != nil {
		return err
	}
	files := []string{}
	if err := app.DB().NewQuery(`SELECT [[file]].[[id]] FROM {{leafen_files}} AS [[file]]
		WHERE [[file]].[[id]] IN (SELECT [[value]] FROM json_each({:ids})) AND [[file]].[[workspace]] = {:workspace}
			AND NOT EXISTS (SELECT 1 FROM {{leafen_file_reference_cleanups}} AS [[cleanup]]
				WHERE [[cleanup]].[[file_id]] = [[file]].[[id]] AND [[cleanup]].[[status]] = {:cleaning})`).
		Bind(dbx.Params{"ids": string(encoded), "workspace": workspaceID, "cleaning": fileReferenceCleanupStatusCleanupPending}).
		Column(&files); err != nil || len(files) == 0 {
		return err
	}
	return reconcileProductFileReferenceLifecycle(app, workspaceID, files)
}

// writeDatabaseViewSettlingFiles writes a view (writeDatabaseViewRecord) and
// settles the files its settings named and name.
func writeDatabaseViewSettlingFiles(
	app core.App, doc *crdt.Doc, owner, workspaceID, pageID, actorID string, view graphDatabaseView, now int64,
) error {
	return settlingSettingsFiles(app, "leafen_database_views", workspaceID, pageID, actorID, view.ID, func() error {
		return writeDatabaseViewRecord(app, doc, owner, workspaceID, pageID, actorID, view, now)
	})
}

// settlingSettingsFiles runs actorID's write of a view's or a property's
// settings (table and its id) and settles the files they named and name.
func settlingSettingsFiles(app core.App, table, workspaceID, pageID, actorID, id string, write func() error) error {
	settings := func() (string, error) {
		config := ""
		_, err := queryRow(app.DB().NewQuery(`SELECT [[config]] FROM {{`+table+`}} WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"id": id}), &config)
		return config, err
	}
	before, err := settings()
	if err != nil {
		return err
	}
	if err := write(); err != nil {
		return err
	}
	after, err := settings()
	if err != nil {
		return err
	}
	if err := settleRecordNamedFiles(app, workspaceID, before, after); err != nil {
		return err
	}
	return placeSettingsFiles(app, fileGiver{PrincipalID: actorID, WorkspaceID: workspaceID, PageID: pageID},
		settingsFileOwners[table], id, before, after)
}
