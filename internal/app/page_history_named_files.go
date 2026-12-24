package app

import (
	"bytes"
	"cmp"
	"encoding/json"
	"io"
	"strconv"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A page's version keeps the files it names, so going back to it brings its
// pictures back with it: a cover or an icon changed since, a form's cover, a
// picture a button adds, a file taken out of a database page. They are held
// as a picture in the page's body already was (schema_baseline.json), by a
// reference of the page's history, and go the usual way once the history
// does: with its page deleted for good, or its workspace. A history is never
// cut otherwise.
//
// A row of the history is asked for the files it names as it is written,
// in its whole text (fileNameWords), as the records that name files in
// theirs are (product_files_named_in_records.go): not by the fields known
// today, so whatever a version keeps later keeps its files too. A file is
// named by the change that put it there, or by the page as its history
// began, so a version between two checkpoints has its files as well.
// History written before this is read once
// (page_history_named_files_kept_before.go).
//
// Being named holds a file and opens it to nobody: anyone may write a file's
// ID in a title or a paragraph. Whoever reads the versions reads a file the
// page itself showed, by a reference of its own, which a person makes only
// for a file they may give (given_file_access.go): as the page lets go of it,
// its versions open it (openPageHistoryFiles). A place that shows files some
// day and lets go of them without that keeps them held and closed; going back
// to a version puts a file in its place again, and the place opens it.

// pageHistoryNamedFilesOwner is the owner_id of the references a page's
// versions hold files by, one for each file, whether they open it
// (productFileReferenceOwnerPageHistory) or not
// (productFileReferenceOwnerPageHistoryNamed): its body's own name the block
// and the version it was put in.
const pageHistoryNamedFilesOwner = "versions"

// pageHistoryNaming is the words of a page's history that may name a file.
type pageHistoryNaming struct {
	PageID string
	// RowOf is the page holding the database, for what a change of its rows
	// names: a row's files are its own page's, and go with the row when it is
	// deleted for good, which no version brings back.
	RowOf string
	words map[string]struct{}
}

// pageHistoryNamings gathers them, a page's together.
type pageHistoryNamings struct {
	writer pageHistoryNamer
	order  []string
	kept   map[string]*pageHistoryNaming
}

func (namings *pageHistoryNamings) of(pageID, rowOf string) *pageHistoryNaming {
	key := pageID + "/" + rowOf
	if naming, found := namings.kept[key]; found {
		return naming
	}
	if namings.kept == nil {
		namings.kept = map[string]*pageHistoryNaming{}
	}
	naming := &pageHistoryNaming{PageID: pageID, RowOf: rowOf, words: map[string]struct{}{}}
	namings.kept[key], namings.order = naming, append(namings.order, key)
	return naming
}

// text takes in what a page's history says of the page itself.
func (namings *pageHistoryNamings) text(pageID string, text []byte) {
	addFileNameWords(namings.of(pageID, "").words, text)
}

// event takes in a change's payload as written: what it says of the page,
// and of each of its databases' rows apart.
func (namings *pageHistoryNamings) event(pageID string, payload []byte) {
	parts := map[string]json.RawMessage{}
	rows := []json.RawMessage{}
	if !bytes.Contains(payload, []byte(`"rows":[`)) || json.Unmarshal(payload, &parts) != nil ||
		json.Unmarshal(parts["rows"], &rows) != nil {
		namings.text(pageID, payload)
		return
	}
	for name, part := range parts {
		if name != "rows" {
			namings.text(pageID, part)
		}
	}
	for _, row := range rows {
		named := struct {
			ID string `json:"id"`
		}{}
		if json.Unmarshal(row, &named) != nil || named.ID == "" {
			namings.text(pageID, row)
			continue
		}
		addFileNameWords(namings.of(named.ID, pageID).words, row)
	}
}

// storedEvent takes in a change's payload as its row keeps it.
func (namings *pageHistoryNamings) storedEvent(pageID string, kept []byte) error {
	payload, err := unpackPageHistory(kept)
	if err == nil {
		namings.event(pageID, payload)
	}
	return err
}

// storedText takes in columns of a page kept whole, as its row keeps them,
// each read as it unpacks: one of tens of megabytes is never held so.
func (namings *pageHistoryNamings) storedText(pageID string, columns ...[]byte) error {
	for _, kept := range columns {
		gathering := fileNameWords{words: namings.of(pageID, "").words}
		content, done := pageHistoryContent(kept)
		_, err := io.Copy(&gathering, content)
		done()
		if err != nil {
			return err
		}
		gathering.end(nil)
	}
	return nil
}

// holdPageHistoryEventFiles holds the files a change of actorID's names, as
// it is recorded in a page's history.
func holdPageHistoryEventFiles(app core.App, workspaceID, pageID, actorID string, payload []byte) error {
	namings := pageHistoryNamings{writer: pageHistoryNamer{PrincipalID: actorID, WorkspaceID: workspaceID, wrote: [][]byte{payload}}}
	namings.event(pageID, payload)
	return namings.hold(app)
}

// holdPageHistoryCheckpointFiles holds the files a page as it stands names —
// in its state, its databases and its blocks' content —, as its history
// keeps it whole.
func holdPageHistoryCheckpointFiles(app core.App, page *core.Record, state, databases []byte, blocks []pageHistoryBlockState) error {
	texts := [][]byte{state, databases}
	for _, block := range blocks {
		texts = append(texts, block.Content)
	}
	namings := pageHistoryNamings{writer: pageHistoryNamer{WorkspaceID: page.GetString("workspace"), wrote: texts,
		PrincipalID: cmp.Or(page.GetString("last_edited_by"), page.GetString("created_by"))}}
	for _, text := range texts {
		namings.text(page.Id, text)
	}
	return namings.hold(app)
}

// pageHistoryNamer is who wrote what names the files, nobody where that
// isn't known, and what they wrote.
type pageHistoryNamer struct {
	PrincipalID string
	WorkspaceID string
	wrote       [][]byte
	placed      map[string]struct{}
}

// holds is whether what they wrote holds a file for the page: one standing
// where a file does (workspace_file_names.go), or one they may give the page.
// Someone else's file, named in words by a person who may not open it, isn't
// kept from being deleted by them.
func (writer *pageHistoryNamer) holds(app core.App, pageID, fileID string) (bool, error) {
	if writer.PrincipalID == "" {
		return true, nil
	}
	if writer.placed == nil {
		writer.placed = map[string]struct{}{}
		for _, text := range writer.wrote {
			record := map[string]any{}
			if json.Unmarshal(text, &record) != nil {
				continue
			}
			mapWorkspaceFileNames(record, func(name workspaceFileName) (string, bool) {
				if fileID, managed := name.fileID(); managed {
					writer.placed[fileID] = struct{}{}
				}
				return name.Text, true
			})
		}
	}
	if _, placed := writer.placed[fileID]; placed {
		return true, nil
	}
	return mayGiveFile(app, fileGiver{PrincipalID: writer.PrincipalID, WorkspaceID: writer.WorkspaceID, PageID: pageID}, fileID)
}

// hold references those of the words that are files, each from the page
// whose history names it, and takes back a cleanup waiting for them. Few
// words are: most changes end at the first question, having written nothing.
// A file already being deleted is left to that: its bytes may be gone.
func (namings *pageHistoryNamings) hold(app core.App) error {
	asked := map[string]struct{}{}
	for _, naming := range namings.kept {
		for word := range naming.words {
			asked[word] = struct{}{}
		}
	}
	if len(asked) == 0 {
		return nil
	}
	encoded, err := json.Marshal(referenceIDs(asked))
	if err != nil {
		return err
	}
	found := []string{}
	if err := app.DB().NewQuery(`SELECT [[file]].[[id]] FROM {{leafen_files}} AS [[file]]
		WHERE [[file]].[[id]] IN (SELECT [[value]] FROM json_each({:words}))
			AND NOT EXISTS (SELECT 1 FROM {{leafen_file_reference_cleanups}} AS [[cleanup]]
				WHERE [[cleanup]].[[file_id]] = [[file]].[[id]] AND [[cleanup]].[[status]] = {:cleaning})
			AND NOT EXISTS (SELECT 1 FROM {{leafen_file_delete_receipts}} AS [[deletion]]
				WHERE [[deletion]].[[file_id]] = [[file]].[[id]] AND [[deletion]].[[status]] = {:deleting})`).
		Bind(dbx.Params{"words": string(encoded), "cleaning": fileReferenceCleanupStatusCleanupPending,
			"deleting": fileDeleteStatusPending}).Column(&found); err != nil || len(found) == 0 {
		return err
	}
	named := []pageHistoryNamedFile{}
	for _, key := range namings.order {
		naming := namings.kept[key]
		for _, fileID := range found {
			if _, there := naming.words[fileID]; there {
				named = append(named, pageHistoryNamedFile{Page: naming.PageID, RowOf: naming.RowOf, File: fileID})
			}
		}
	}
	return namings.holdNamed(app, named)
}

// pageHistoryNamedFile is a file a page's history names (pageHistoryNaming).
type pageHistoryNamedFile struct {
	Page  string `json:"page"`
	RowOf string `json:"rowOf"`
	File  string `json:"file"`
}

// pageHistoryHeldFile is one its page's versions are to hold.
type pageHistoryHeldFile struct {
	WorkspaceID string `db:"workspace_id" json:"workspaceId"`
	PageID      string `db:"page_id" json:"pageId"`
	FileID      string `db:"file_id" json:"fileId"`
}

func (namings *pageHistoryNamings) holdNamed(app core.App, named []pageHistoryNamedFile) error {
	encoded, err := json.Marshal(named)
	if err != nil {
		return err
	}
	// Those not held yet, each of its page's own workspace alone: a page saved
	// with the cover it had names it again. A row whose page was never made
	// has no history of its own: the page holding its database keeps what it
	// names. A row gone keeps nothing.
	found := []pageHistoryHeldFile{}
	if err := app.DB().NewQuery(`
		SELECT DISTINCT [[page]].[[workspace]] AS [[workspace_id]], [[page]].[[id]] AS [[page_id]], [[file]].[[id]] AS [[file_id]]
		FROM json_each({:named}) AS [[named]]
		CROSS JOIN {{leafen_files}} AS [[file]] ON [[file]].[[id]] = json_extract([[named]].[[value]], '$.file')
		CROSS JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[id]] = CASE
				WHEN json_extract([[named]].[[value]], '$.rowOf') = ''
					OR EXISTS (SELECT 1 FROM {{leafen_pages}} AS [[own]] WHERE [[own]].[[id]] = json_extract([[named]].[[value]], '$.page'))
					THEN json_extract([[named]].[[value]], '$.page')
				WHEN EXISTS (SELECT 1 FROM {{leafen_database_rows}} AS [[row]] WHERE [[row]].[[id]] = json_extract([[named]].[[value]], '$.page'))
					THEN json_extract([[named]].[[value]], '$.rowOf') END
			AND [[page]].[[workspace]] = [[file]].[[workspace]]
		WHERE NOT EXISTS (SELECT 1 FROM {{leafen_file_references}} AS [[reference]]
			WHERE [[reference]].[[workspace_id]] = [[page]].[[workspace]] AND [[reference]].[[page_id]] = [[page]].[[id]]
				AND [[reference]].[[owner_kind]] IN ({:holding}, {:opening}) AND [[reference]].[[owner_id]] = {:versions}
				AND [[reference]].[[property_id]] = '' AND [[reference]].[[file_id]] = [[file]].[[id]])`).
		Bind(dbx.Params{"named": string(encoded), "holding": productFileReferenceOwnerPageHistoryNamed,
			"opening": productFileReferenceOwnerPageHistory, "versions": pageHistoryNamedFilesOwner}).All(&found); err != nil {
		return err
	}
	held := []pageHistoryHeldFile{}
	for _, file := range found {
		if holds, err := namings.writer.holds(app, file.PageID, file.FileID); err != nil {
			return err
		} else if holds {
			held = append(held, file)
		}
	}
	if len(held) == 0 {
		return nil
	}
	if encoded, err = json.Marshal(held); err != nil {
		return err
	}
	if _, err := app.DB().NewQuery(`INSERT OR IGNORE INTO {{leafen_file_references}}
			([[workspace_id]], [[page_id]], [[owner_kind]], [[owner_id]], [[property_id]], [[file_id]])
		SELECT json_extract([[value]], '$.workspaceId'), json_extract([[value]], '$.pageId'), {:holding}, {:versions}, '',
			json_extract([[value]], '$.fileId') FROM json_each({:held})`).
		Bind(dbx.Params{"held": string(encoded), "holding": productFileReferenceOwnerPageHistoryNamed,
			"versions": pageHistoryNamedFilesOwner}).Execute(); err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`DELETE FROM {{leafen_file_reference_cleanups}}
		WHERE [[file_id]] IN (SELECT json_extract([[value]], '$.fileId') FROM json_each({:held})) AND [[status]] = {:pending}`).
		Bind(dbx.Params{"held": string(encoded), "pending": fileReferenceCleanupStatusPending}).Execute()
	return err
}

// openPageHistoryFiles opens files the page showed, and lets go of now, to
// whoever may read its versions that name them.
func openPageHistoryFiles(app core.App, pageID string, fileIDs []string) error {
	encoded, err := json.Marshal(fileIDs)
	if err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`UPDATE OR REPLACE {{leafen_file_references}} SET [[owner_kind]] = {:opening}
		WHERE [[page_id]] = {:page} AND [[owner_kind]] = {:holding} AND [[owner_id]] = {:versions}
			AND [[file_id]] IN (SELECT [[value]] FROM json_each({:files}))`).
		Bind(dbx.Params{"page": pageID, "files": string(encoded), "versions": pageHistoryNamedFilesOwner,
			"holding": productFileReferenceOwnerPageHistoryNamed, "opening": productFileReferenceOwnerPageHistory}).Execute()
	return err
}

// letGoOfPageHistoryFilesSQL takes back what the versions of the pages which
// names hold, as their history is taken out.
func letGoOfPageHistoryFilesSQL(which string) string {
	return `DELETE FROM {{leafen_file_references}} WHERE ` + which + `
			AND [[owner_kind]] IN ('` + productFileReferenceOwnerPageHistory + `', '` + productFileReferenceOwnerPageHistoryNamed + `')
			AND [[owner_id]] = '` + pageHistoryNamedFilesOwner + `'`
}

// ensurePageHistoryNamedFilesLetGo makes a file its page's versions let go of
// wait for its cleanup, which looks for whatever else holds it before it
// goes. The page's record goes in many ways — a row's by its row's own
// trigger — and takes its references along; a file with no record of its
// upload, as a copy's, was then held by nothing and never went.
func ensurePageHistoryNamedFilesLetGo(app core.App) error {
	_, err := app.DB().NewQuery(fileLetGoOfTriggerSQL(pageHistoryNamedFilesTrigger, `OLD.[[owner_id]] = '`+pageHistoryNamedFilesOwner+
		`' AND OLD.[[owner_kind]] IN ('`+productFileReferenceOwnerPageHistory+`', '`+productFileReferenceOwnerPageHistoryNamed+`')`)).Execute()
	return err
}

// fileLetGoOfTriggerSQL makes the trigger that has a file wait for its cleanup
// as a reference to it that meets the condition goes.
func fileLetGoOfTriggerSQL(name, condition string) string {
	return `CREATE TRIGGER IF NOT EXISTS {{` + name + `}}
		AFTER DELETE ON {{leafen_file_references}}
		WHEN ` + condition + `
		BEGIN
			INSERT OR IGNORE INTO {{leafen_file_reference_cleanups}} ([[file_id]], [[workspace_id]], [[status]], [[cleanup_due_at]],
				[[cleanup_attempts]], [[cleanup_error_code]], [[created_at]], [[updated_at]])
			SELECT [[id]], [[workspace]], '` + fileReferenceCleanupStatusPending + `', CAST(unixepoch('subsec') * 1000 AS INTEGER) + ` +
		strconv.Itoa(fileReferenceDeleteGraceSeconds*1000) + `, 0, '', CAST(unixepoch('subsec') * 1000 AS INTEGER),
				CAST(unixepoch('subsec') * 1000 AS INTEGER)
			FROM {{leafen_files}} WHERE [[id]] = OLD.[[file_id]];
		END`
}

const pageHistoryNamedFilesTrigger = "leafen_page_history_named_files_DELETE"
