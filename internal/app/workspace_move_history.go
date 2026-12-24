package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A workspace moved from another Leafen server brings its pages' history
// (a page's history is never cut).
// The move keeps the bundle's IDs (workspaceImportKeepIDsSalt), so the
// history the old server sends after the bundle — each page's and database
// page's versions, events, checkpoints, history spans and bookmarks as it
// keeps them (workspace_move_history_out.go) — names this server's pages
// and blocks. Once the import has put the pages in, the history goes in
// place of the history the import wrote, with the people paired: inside
// its JSON and its Ygo updates (crdt.RewriteUpdateV1) a person paired names
// the account here and one not paired the stand-in the content names. The
// page's last version is then taken again from the page as imported: the
// import made its documents anew, and the edits after the move go on from
// them, while the versions before replay from the old checkpoints. The file
// is read as it comes (workspace_move_history_read.go) and its columns
// renamed as they are read (renameJSON, crdt.RewriteUpdateV1To), so what a
// line holds is what it keeps, whatever the server's memory. All of it is
// read once before the pages are shown (workspace_move_history_check.go), so
// a history that doesn't read ends the move with nothing put in.

const (
	// workspaceMoveHistoryLineBytes is the longest line the file may have;
	// none of it is held but the columns it keeps.
	workspaceMoveHistoryLineBytes = 512 << 20
	workspaceMoveHistoryTurnLines = 2000
	workspaceMoveHistoryTurnBytes = 64 << 20
)

// workspaceMoveHistorySource is a moved workspace's history file and how
// far it is in.
type workspaceMoveHistorySource struct {
	StorageKey string `json:"storageKey"`
	SHA256     string `json:"sha256"`
	Bytes      int64  `json:"bytes"`
	Verified   bool   `json:"verified,omitempty"`
	workspaceMoveHistoryPlace
	Done bool `json:"done,omitempty"`
	// Checking is how far it is read before the pages are shown, Checked
	// once it is whole.
	Checking workspaceMoveHistoryPlace `json:"checking,omitzero"`
	Checked  bool                      `json:"checked,omitzero"`
	// Files are those only the history names (workspace_move_history_files.go),
	// put in before it, FilesDone once they are.
	Files     []workspaceMoveHistoryFile `json:"files,omitempty"`
	FilesDone bool                       `json:"filesDone,omitzero"`
}

// workspaceMoveHistoryPlace is how far a reading of the file is: Offset the
// bytes read, Page the page whose lines are coming, Skip when that page
// isn't here.
type workspaceMoveHistoryPlace struct {
	Offset int64  `json:"offset,omitempty"`
	Page   string `json:"page,omitempty"`
	Skip   bool   `json:"skip,omitzero"`
}

// workspaceMoveHistoryLine is one line of the file: a page's start, one of
// its rows, or its end.
type workspaceMoveHistoryLine struct {
	Page       string                          `json:"page,omitempty"`
	End        string                          `json:"end,omitempty"`
	Version    *workspaceMoveHistoryVersion    `json:"version,omitempty"`
	Event      *workspaceMoveHistoryEvent      `json:"event,omitempty"`
	Checkpoint *workspaceMoveHistoryCheckpoint `json:"checkpoint,omitempty"`
	BlockSpan  *workspaceMoveHistoryBlockSpan  `json:"blockSpan,omitempty"`
	TextSpan   *workspaceMoveHistoryTextSpan   `json:"textSpan,omitempty"`
	Bookmark   *workspaceMoveHistoryBookmark   `json:"bookmark,omitempty"`
}

type workspaceMoveHistoryVersion struct {
	ID             string `db:"id" json:"id"`
	VersionCursor  int    `db:"version_cursor" json:"versionCursor"`
	ActorID        string `db:"actor_id" json:"actorId"`
	Source         string `db:"source" json:"source"`
	CreatedAt      int64  `db:"created_at" json:"createdAt"`
	ConnectionName string `db:"connection_name" json:"connectionName,omitempty"`
}

type workspaceMoveHistoryEvent struct {
	VersionCursor int    `db:"version_cursor" json:"versionCursor"`
	Kind          string `db:"kind" json:"kind"`
	Payload       []byte `db:"payload" json:"payload"`
	CreatedAt     int64  `db:"created_at" json:"createdAt"`
}

// A checkpoint's columns are kept as stored, deflated or not.
type workspaceMoveHistoryCheckpoint struct {
	VersionCursor      int    `db:"version_cursor" json:"versionCursor"`
	PageJSON           []byte `db:"page_json" json:"pageJson"`
	BlocksJSON         []byte `db:"blocks_json" json:"blocksJson"`
	StructuralState    []byte `db:"structural_state" json:"structuralState"`
	CollaborationState []byte `db:"collaboration_state" json:"collaborationState"`
	DatabasesJSON      []byte `db:"databases_json" json:"databasesJson"`
	CreatedAt          int64  `db:"created_at" json:"createdAt"`
}

type workspaceMoveHistoryBlockSpan struct {
	BlockID      string `db:"block_id" json:"blockId"`
	ValidFrom    int    `db:"valid_from" json:"validFrom"`
	ValidThrough *int64 `db:"valid_through" json:"validThrough"`
	AfterID      string `db:"after_id" json:"afterId"`
	ParentID     string `db:"parent_id" json:"parentId"`
	Type         string `db:"type" json:"type"`
	Content      string `db:"content" json:"content"`
	CreatedAt    int64  `db:"created_at" json:"createdAt"`
	UpdatedAt    int64  `db:"updated_at" json:"updatedAt"`
}

type workspaceMoveHistoryTextSpan struct {
	BlockID      string `db:"block_id" json:"blockId"`
	ValidFrom    int    `db:"valid_from" json:"validFrom"`
	ValidThrough *int64 `db:"valid_through" json:"validThrough"`
	PlainText    string `db:"plain_text" json:"plainText"`
	RichText     string `db:"rich_text" json:"richText"`
}

type workspaceMoveHistoryBookmark struct {
	ID        string `db:"id" json:"id"`
	VersionID string `db:"version_id" json:"versionId"`
	Name      string `db:"name" json:"name"`
	AuthorID  string `db:"author_id" json:"authorId"`
	CreatedAt int64  `db:"created_at" json:"createdAt"`
	UpdatedAt int64  `db:"updated_at" json:"updatedAt"`
}

// applyWorkspaceMoveHistoryTurn takes in a turn of a moved workspace's
// history, once its pages are in.
func (r *durableJobRunner) applyWorkspaceMoveHistoryTurn(job storedJob, payload workspaceImportJobPayload) error {
	history := payload.History
	file, err := openWorkspaceMoveHistory(r.app, history)
	if err != nil {
		return err
	}
	defer file.Close()
	lines := newWorkspaceMoveHistoryReader(file, history.Offset)
	people := workspaceMoveHistoryPeopleOf(payload.People)
	if len(history.Files) > 0 && !history.FilesDone {
		r.publishWorkspaceMoveHistoryFiles(job, history)
		history.FilesDone = true
	}
	return r.app.RunInTransaction(func(txApp core.App) error {
		current, err := loadStoredJob(txApp, job.ID, job.Owner)
		if err != nil || current.Status != durableJobStatusQueued {
			return err
		}
		if history.Offset == 0 && history.Page == "" {
			if err := keepWorkspaceMovedPeople(txApp, current.WorkspaceID, payload.People); err != nil {
				return err
			}
		}
		if history.Done, err = takeWorkspaceMoveHistoryLines(txApp, current.WorkspaceID, &history.workspaceMoveHistoryPlace, people, lines, true); err != nil {
			return err
		}
		payload.History = history
		encoded, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		now := r.clock.now().UnixMilli()
		_, err = txApp.DB().NewQuery(`
			UPDATE {{leafen_jobs}} SET [[payload_json]] = {:payload}, [[not_before]] = {:notBefore}, [[updated]] = {:updated}
			WHERE [[id]] = {:id} AND [[owner]] = {:owner} AND [[status]] = 'queued'
		`).Bind(dbx.Params{
			"id": current.ID, "owner": current.Owner, "payload": string(encoded),
			"notBefore": now + durableJobReadyDelay.Milliseconds(), "updated": now,
		}).Execute()
		return err
	})
}

// openWorkspaceMoveHistory opens the history's file, once it is the bytes
// the old server sent.
func openWorkspaceMoveHistory(app core.App, history *workspaceMoveHistorySource) (*os.File, error) {
	path := filepath.Join(app.DataDir(), workspaceImportDirectory, history.StorageKey)
	if filepath.Base(history.StorageKey) != history.StorageKey || history.StorageKey == "" {
		return nil, workspaceImportStateErrorAt("move-history-key")
	}
	if !history.Verified {
		sum, size, err := workspaceMoveHistoryDigest(path)
		if err != nil || sum != history.SHA256 || size != history.Bytes {
			return nil, workspaceImportInvalid("the moved workspace's history isn't the bytes the old server sent")
		}
		history.Verified = true
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, workspaceImportStorageError(err)
	}
	return file, nil
}

func workspaceMoveHistoryDigest(path string) (string, int64, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer file.Close()
	digest := sha256.New()
	size, err := io.Copy(digest, file)
	return hex.EncodeToString(digest.Sum(nil)), size, err
}

// takeWorkspaceMoveHistoryLines takes a turn of the history's lines from
// where place is, and says whether they ended: each read with the people here
// in it and, when puts, put in; else only read.
func takeWorkspaceMoveHistoryLines(app core.App, workspaceID string, place *workspaceMoveHistoryPlace,
	people workspaceMoveHistoryPeople, lines *workspaceMoveHistoryReader, puts bool) (bool, error) {
	read := int64(0)
	for count := 0; count < workspaceMoveHistoryTurnLines && read < workspaceMoveHistoryTurnBytes; count++ {
		entry, length, err := lines.next()
		if errors.Is(err, io.EOF) {
			if place.Page != "" {
				return false, workspaceImportInvalid("the moved workspace's history ends inside a page")
			}
			place.Offset += read
			return true, nil
		}
		if err != nil {
			return false, err
		}
		read += length
		if err := takeWorkspaceMoveHistoryLine(app, workspaceID, place, people, entry, puts); err != nil {
			return false, err
		}
	}
	place.Offset += read
	return false, nil
}

// takeWorkspaceMoveHistoryLine reads one line of the history with the people
// here in it, and puts it in when puts.
func takeWorkspaceMoveHistoryLine(app core.App, workspaceID string, place *workspaceMoveHistoryPlace,
	people workspaceMoveHistoryPeople, entry workspaceMoveHistoryLine, puts bool) error {
	switch {
	case entry.Page != "":
		if place.Page != "" {
			return workspaceImportInvalid("a page's history starts inside another's")
		}
		var here int
		if err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_pages}} WHERE [[id]] = {:page} AND [[workspace]] = {:workspace}`).
			Bind(dbx.Params{"page": entry.Page, "workspace": workspaceID}).Row(&here); err != nil {
			return err
		}
		place.Page, place.Skip = entry.Page, here != 1
		if puts && !place.Skip {
			return clearWorkspaceMovedPageHistory(app, entry.Page)
		}
		return nil
	case entry.End != "":
		if entry.End != place.Page {
			return workspaceImportInvalid("a page's history ends without starting")
		}
		page, settles := place.Page, puts && !place.Skip
		place.Page, place.Skip = "", false
		if settles {
			return settleWorkspaceMovedPageHistory(app, workspaceID, page)
		}
		return nil
	case place.Page == "":
		return workspaceImportInvalid("a history row comes outside a page")
	case place.Skip:
		return nil
	}
	if err := people.row(&entry); err != nil || !puts {
		return err
	}
	return putWorkspaceMoveHistoryRow(app, workspaceID, place.Page, entry)
}

// row renames the people a line's row names, each column as its kind of row
// keeps it, and says of one that doesn't read which it is.
func (people workspaceMoveHistoryPeople) row(entry *workspaceMoveHistoryLine) error {
	switch {
	case entry.Version != nil:
		entry.Version.ActorID = people.id(entry.Version.ActorID)
	case entry.Event != nil:
		row := entry.Event
		payload, err := people.event(row.Kind, row.Payload)
		if err != nil {
			return workspaceImportInvalid(fmt.Sprintf("an event of the moved workspace's history doesn't read (%.40q)", row.Kind))
		}
		row.Payload = payload
	case entry.Checkpoint != nil:
		if err := people.checkpoint(entry.Checkpoint); err != nil {
			return workspaceImportInvalid("a checkpoint of the moved workspace's history doesn't read")
		}
	case entry.BlockSpan != nil:
		content, err := people.json([]byte(entry.BlockSpan.Content))
		if err != nil {
			return workspaceImportInvalid("a block of the moved workspace's history doesn't read")
		}
		entry.BlockSpan.Content = string(content)
	case entry.TextSpan != nil:
		rich, err := people.json([]byte(entry.TextSpan.RichText))
		if err != nil {
			return workspaceImportInvalid("a text of the moved workspace's history doesn't read")
		}
		entry.TextSpan.RichText = string(rich)
	case entry.Bookmark != nil:
		entry.Bookmark.AuthorID = people.id(entry.Bookmark.AuthorID)
	default:
		return workspaceImportInvalid("a line of the moved workspace's history holds nothing Leafen keeps")
	}
	return nil
}

// checkpoint renames the people in a checkpoint, its columns one at a time,
// each as it was kept let go once it is renamed.
func (people workspaceMoveHistoryPeople) checkpoint(row *workspaceMoveHistoryCheckpoint) error {
	for _, column := range []struct {
		kept *[]byte
		as   func([]byte) ([]byte, error)
	}{
		{&row.PageJSON, people.storedJSON}, {&row.BlocksJSON, people.storedJSON}, {&row.DatabasesJSON, people.storedJSON},
		{&row.StructuralState, people.storedYgo}, {&row.CollaborationState, people.storedYgo},
	} {
		renamed, err := column.as(*column.kept)
		if err != nil {
			return err
		}
		*column.kept = renamed
	}
	return nil
}

// putWorkspaceMoveHistoryRow puts a row of a page's history in, the people
// here in it already.
func putWorkspaceMoveHistoryRow(app core.App, workspaceID, page string, entry workspaceMoveHistoryLine) error {
	table, values := "", dbx.Params{}
	switch {
	case entry.Version != nil:
		row := entry.Version
		table, values = "leafen_page_history_versions", dbx.Params{
			"id": row.ID, "workspace_id": workspaceID, "page_id": page, "version_cursor": row.VersionCursor,
			"actor_id": row.ActorID, "source": row.Source, "created_at": row.CreatedAt,
			"connection_name": row.ConnectionName, "connection_id": "",
		}
	case entry.Event != nil:
		row := entry.Event
		table, values = "leafen_page_history_events", dbx.Params{
			"workspace_id": workspaceID, "page_id": page, "version_cursor": row.VersionCursor,
			"kind": row.Kind, "payload": row.Payload, "created_at": row.CreatedAt,
		}
	case entry.Checkpoint != nil:
		row := entry.Checkpoint
		table, values = "leafen_page_history_checkpoints", dbx.Params{
			"workspace_id": workspaceID, "page_id": page, "version_cursor": row.VersionCursor,
			"page_json": pageHistoryKeptText(row.PageJSON), "blocks_json": pageHistoryKeptText(row.BlocksJSON),
			"structural_state": row.StructuralState, "collaboration_state": row.CollaborationState,
			"databases_json": pageHistoryKeptText(row.DatabasesJSON), "created_at": row.CreatedAt,
		}
	case entry.BlockSpan != nil:
		row := entry.BlockSpan
		table, values = pageHistoryBlockSpansTable, dbx.Params{
			"workspace_id": workspaceID, "page_id": page, "block_id": row.BlockID, "valid_from": row.ValidFrom,
			"valid_through": row.ValidThrough, "after_id": row.AfterID, "parent_id": row.ParentID, "type": row.Type,
			"content": row.Content, "created_at": row.CreatedAt, "updated_at": row.UpdatedAt,
		}
	case entry.TextSpan != nil:
		row := entry.TextSpan
		table, values = pageHistoryTextSpansTable, dbx.Params{
			"workspace_id": workspaceID, "page_id": page, "block_id": row.BlockID, "valid_from": row.ValidFrom,
			"valid_through": row.ValidThrough, "plain_text": row.PlainText, "rich_text": row.RichText,
		}
	case entry.Bookmark != nil:
		row := entry.Bookmark
		table, values = "leafen_page_history_bookmarks", dbx.Params{
			"id": row.ID, "page_id": page, "version_id": row.VersionID, "name": row.Name,
			"author_id": row.AuthorID, "created_at": row.CreatedAt, "updated_at": row.UpdatedAt,
		}
	}
	if _, err := app.DB().Insert(table, values).Execute(); err != nil {
		return err
	}
	return holdWorkspaceMoveHistoryFiles(app, page, entry)
}

// holdWorkspaceMoveHistoryFiles holds the files the row names, which the
// move brought: a body's by its block's own reference, the others here.
func holdWorkspaceMoveHistoryFiles(app core.App, page string, entry workspaceMoveHistoryLine) error {
	namings := pageHistoryNamings{}
	switch {
	case entry.Event != nil:
		if err := namings.storedEvent(page, entry.Event.Payload); err != nil {
			return err
		}
	case entry.Checkpoint != nil:
		row := entry.Checkpoint
		if err := namings.storedText(page, row.PageJSON, row.BlocksJSON, row.DatabasesJSON); err != nil {
			return err
		}
	}
	return namings.hold(app)
}

// clearWorkspaceMovedPageHistory drops the history the import wrote for a
// page whose own history comes.
func clearWorkspaceMovedPageHistory(app core.App, page string) error {
	_, err := app.DB().NewQuery(`
		DELETE FROM {{leafen_page_history_bookmarks}} WHERE [[page_id]] = {:page};
		DELETE FROM {{leafen_page_history_snapshot_blocks}} WHERE [[materialization_id]] IN
			(SELECT [[materialization_id]] FROM {{leafen_page_history_snapshot_jobs}} WHERE [[page_id]] = {:page});
		DELETE FROM {{leafen_page_history_snapshot_jobs}} WHERE [[page_id]] = {:page};
		DELETE FROM {{leafen_page_history_block_spans}} WHERE [[page_id]] = {:page};
		DELETE FROM {{leafen_page_history_text_spans}} WHERE [[page_id]] = {:page};
		DELETE FROM {{leafen_page_history_events}} WHERE [[page_id]] = {:page};
		DELETE FROM {{leafen_page_history_checkpoints}} WHERE [[page_id]] = {:page};
		DELETE FROM {{leafen_page_history_restore_receipts}} WHERE [[page_id]] = {:page};
		DELETE FROM {{leafen_page_history_versions}} WHERE [[page_id]] = {:page};
		` + letGoOfPageHistoryFilesSQL("[[page_id]] = {:page}") + `;
	`).Bind(dbx.Params{"page": page}).Execute()
	return err
}

// settleWorkspaceMovedPageHistory takes the page's last version again from
// the page as imported, so the edits after the move replay on the documents
// the import made; a history that doesn't start where Leafen's starts goes,
// and the page's begins anew.
func settleWorkspaceMovedPageHistory(app core.App, workspaceID, page string) error {
	var last struct {
		Started  bool `db:"started"`
		Frontier int  `db:"frontier"`
	}
	if err := app.DB().NewQuery(`
		SELECT EXISTS(SELECT 1 FROM {{leafen_page_history_checkpoints}} WHERE [[page_id]] = {:page} AND [[version_cursor]] = 0) AS [[started]],
			(SELECT COALESCE(MAX([[version_cursor]]), 0) FROM {{leafen_page_history_versions}} WHERE [[page_id]] = {:page}) AS [[frontier]]
	`).Bind(dbx.Params{"page": page}).One(&last); err != nil {
		return err
	}
	if !last.Started {
		if err := clearWorkspaceMovedPageHistory(app, page); err != nil {
			return err
		}
		return ensurePageHistoryBaseline(app, page)
	}
	if _, err := app.DB().NewQuery(`DELETE FROM {{leafen_page_history_checkpoints}} WHERE [[page_id]] = {:page} AND [[version_cursor]] = {:cursor}`).
		Bind(dbx.Params{"page": page, "cursor": last.Frontier}).Execute(); err != nil {
		return err
	}
	return capturePageHistoryCheckpointAndSettle(app, workspaceID, page, last.Frontier, nil)
}
