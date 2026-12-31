package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a person's imports into a workspace left out — files that didn't come
// in, places that couldn't be put back, cells no property read — is kept in
// the imports' own records, which the settings' import screen lists. A moved
// workspace has the pages, and not the word of what they lack, unless the
// records go too: those of the people paired with an account there, as lines
// of the file that goes beside the bundle (workspace_move_access_lines.go).
// A record goes as what is said of it, without the files it read, and of a
// batch's files those with something to say. It is no import that goes on
// when its files are chosen again (workspaceImportBatchGoesOn).

// workspaceMoveImportRequest begins the request a moved record is kept under.
const workspaceMoveImportRequest = "moved-import:"

const (
	workspaceMoveImportsRead      = 200
	workspaceMoveImportItemsALine = 500
)

type workspaceMoveImport struct {
	ID        string                    `db:"id" json:"id"`
	Owner     string                    `db:"owner" json:"owner"`
	PageID    string                    `db:"page_id" json:"pageId,omitempty"`
	Status    string                    `db:"status" json:"status"`
	ErrorCode string                    `db:"error_code" json:"errorCode,omitempty"`
	Created   int64                     `db:"created" json:"created"`
	Updated   int64                     `db:"updated" json:"updated"`
	Processed int                       `db:"processed_items" json:"processed,omitzero"`
	Total     int                       `db:"total_items" json:"total,omitzero"`
	Stored    string                    `db:"payload_json" json:"-"`
	Payload   workspaceImportJobPayload `db:"-" json:"payload"`
	// Items are the files of the batch named by ID alone.
	Items []workspaceMoveImportItem `db:"-" json:"items,omitempty"`
}

type workspaceMoveImportItem struct {
	Position       int    `db:"position" json:"position"`
	ParentPosition int    `db:"parent_position" json:"parentPosition"`
	Kind           string `db:"kind" json:"kind"`
	Turn           int    `db:"turn" json:"turn,omitzero"`
	Name           string `db:"name" json:"name"`
	Title          string `db:"title" json:"title"`
	PageID         string `db:"page_id" json:"pageId,omitempty"`
	State          string `db:"state" json:"state"`
	Format         string `db:"format" json:"format,omitempty"`
	ErrorCode      string `db:"error_code" json:"errorCode,omitempty"`
	Message        string `db:"message" json:"message,omitempty"`
	Details        string `db:"details" json:"details,omitempty"`
}

var workspaceMoveImportStatuses = []string{durableJobStatusCompleted, durableJobStatusFailed, durableJobStatusCanceled}

// workspaceMoveImportSaid is what an import's record says of it, without
// where its files are and how far it was.
func workspaceMoveImportSaid(payload workspaceImportJobPayload) workspaceImportJobPayload {
	return workspaceImportJobPayload{
		SchemaVersion: payload.SchemaVersion, Format: payload.Format, Title: payload.Title, Phase: payload.Phase,
		RootPageID: payload.RootPageID, RootPageIDs: payload.RootPageIDs, ParentPageID: payload.ParentPageID,
		TerminalErrorCode: payload.TerminalErrorCode, TerminalErrorDetail: payload.TerminalErrorDetail,
		AppendToExistingPage: payload.AppendToExistingPage, ReplaceExistingPage: payload.ReplaceExistingPage,
		ArchivePages: payload.ArchivePages, LeftOut: payload.LeftOut, MissingFiles: payload.MissingFiles,
		MergeDataSourceID: payload.MergeDataSourceID, MergeRows: payload.MergeRows, CSVUnread: payload.CSVUnread, CSVDayOrders: payload.CSVDayOrders,
		Locale: payload.Locale, FillsPlace: payload.FillsPlace, FillEmptyPage: payload.FillEmptyPage, DataSourceID: payload.DataSourceID,
	}
}

// writeWorkspaceMoveImports reads, on the old server, the ended imports of
// the people whose accounts go, a window at a time by their ID.
func writeWorkspaceMoveImports(app core.App, workspaceID string, owners []string, write func(workspaceMoveAccessLine) error) error {
	statuses, err := json.Marshal(workspaceMoveImportStatuses)
	if err != nil {
		return err
	}
	people, err := json.Marshal(append([]string{}, owners...))
	if err != nil {
		return err
	}
	for after := ""; ; {
		imports := []workspaceMoveImport{}
		if err := app.DB().NewQuery(`
			SELECT [[id]], [[owner]], [[page_id]], [[status]], [[error_code]], [[created]], [[updated]], [[processed_items]], [[total_items]], [[payload_json]]
			FROM {{leafen_jobs}}
			WHERE [[workspace_id]] = {:workspace} AND [[status]] IN (SELECT [[value]] FROM json_each({:statuses})) AND [[kind]] = {:kind}
				AND [[owner]] IN (SELECT [[value]] FROM json_each({:people})) AND [[request_id]] NOT LIKE 'workspace-move:%'
				AND COALESCE(json_extract([[payload_json]], '$.batchJobId'), '') = '' AND [[id]] > {:after}
			ORDER BY [[id]] LIMIT {:limit}`).Bind(dbx.Params{
			"workspace": workspaceID, "statuses": string(statuses), "kind": workspaceImportJobKind, "people": string(people), "after": after,
			"limit": workspaceMoveImportsRead,
		}).All(&imports); err != nil {
			return err
		}
		for index := range imports {
			record := &imports[index]
			after = record.ID
			payload, err := decodeWorkspaceImportPayload(storedJob{PayloadJSON: record.Stored})
			// dropped read: a record this server doesn't read itself has nothing to say there either
			if err != nil {
				continue
			}
			record.Payload = workspaceMoveImportSaid(payload)
			if err := write(workspaceMoveAccessLine{Import: record}); err != nil {
				return err
			}
			if payload.Format != workspaceImportFormatFileBatch {
				continue
			}
			if err := writeWorkspaceMoveImportItems(app, record.ID, write); err != nil {
				return err
			}
		}
		if len(imports) < workspaceMoveImportsRead {
			return nil
		}
	}
}

func writeWorkspaceMoveImportItems(app core.App, jobID string, write func(workspaceMoveAccessLine) error) error {
	for after := -1; ; {
		items := []workspaceMoveImportItem{}
		if err := app.DB().NewQuery(`
			SELECT [[position]], [[parent_position]], [[kind]], [[turn]], [[name]], [[title]], [[page_id]], [[state]], [[format]], [[error_code]], [[message]], [[details]]
			FROM {{leafen_workspace_import_batch_items}}
			WHERE [[job_id]] = {:job} AND [[position]] > {:after} AND [[kind]] <> 'folder'
				AND ([[state]] <> 'imported' OR [[error_code]] <> '' OR [[message]] <> '' OR [[details]] <> '')
			ORDER BY [[position]] LIMIT {:limit}`).
			Bind(dbx.Params{"job": jobID, "after": after, "limit": workspaceMoveImportItemsALine}).All(&items); err != nil {
			return err
		}
		if len(items) == 0 {
			return nil
		}
		after = items[len(items)-1].Position
		if err := write(workspaceMoveAccessLine{ImportItems: &workspaceMoveImport{ID: jobID, Items: items}}); err != nil {
			return err
		}
		if len(items) < workspaceMoveImportItemsALine {
			return nil
		}
	}
}

// workspaceMoveImportID is a moved record's ID here: its own, as the server
// it left may take the workspace back and has the record still.
func workspaceMoveImportID(workspaceID, jobID string) string {
	sum := sha256.Sum256([]byte("workspace-move-import|" + workspaceID + "|" + jobID))
	return hex.EncodeToString(sum[:])[:15]
}

// applyWorkspaceMoveImport keeps an import's record, or some of its files,
// for the account its person was paired with.
func applyWorkspaceMoveImport(app core.App, workspaceID string, line workspaceMoveAccessLine, paired map[string]string) error {
	if record := line.Import; record != nil {
		owner := paired[record.Owner]
		if owner == "" || !slices.Contains(workspaceMoveImportStatuses, record.Status) {
			return nil
		}
		encoded, err := json.Marshal(workspaceMoveImportSaid(record.Payload))
		if err != nil {
			return err
		}
		id := workspaceMoveImportID(workspaceID, record.ID)
		_, err = app.DB().NewQuery(`
			INSERT OR IGNORE INTO {{leafen_jobs}} ([[id]], [[owner]], [[workspace_id]], [[request_id]], [[request_hash]], [[kind]], [[page_id]], [[status]],
				[[error_code]], [[not_before]], [[created]], [[updated]], [[payload_json]], [[processed_items]], [[total_items]])
			VALUES ({:id}, {:owner}, {:workspace}, {:request}, '', {:kind}, {:page}, {:status}, {:error}, 0, {:created}, {:updated}, {:payload}, {:processed}, {:total})`).
			Bind(dbx.Params{
				"id": id, "owner": owner, "workspace": workspaceID, "request": workspaceMoveImportRequest + id, "kind": workspaceImportJobKind, "page": record.PageID,
				"status": record.Status, "error": record.ErrorCode, "created": record.Created, "updated": record.Updated, "payload": string(encoded),
				"processed": max(record.Processed, 0), "total": max(record.Total, 0),
			}).Execute()
		return err
	}
	if line.ImportItems == nil {
		return nil
	}
	encoded, err := json.Marshal(line.ImportItems.Items)
	if err != nil {
		return err
	}
	// Those of a record that didn't come go nowhere; one still under way when
	// its import ended is one that didn't come in.
	_, err = app.DB().NewQuery(`
		INSERT OR IGNORE INTO {{leafen_workspace_import_batch_items}} ([[job_id]], [[position]], [[parent_position]], [[kind]], [[turn]], [[name]], [[title]],
			[[page_id]], [[state]], [[format]], [[error_code]], [[message]], [[details]])
		SELECT [[job]].[[id]], json_extract([[item]].[[value]], '$.position'), json_extract([[item]].[[value]], '$.parentPosition'),
			json_extract([[item]].[[value]], '$.kind'), COALESCE(json_extract([[item]].[[value]], '$.turn'), 0),
			json_extract([[item]].[[value]], '$.name'), json_extract([[item]].[[value]], '$.title'), COALESCE(json_extract([[item]].[[value]], '$.pageId'), ''),
			CASE WHEN json_extract([[item]].[[value]], '$.state') IN ('imported', 'failed', 'skipped') THEN json_extract([[item]].[[value]], '$.state') ELSE 'cancelled' END,
			COALESCE(json_extract([[item]].[[value]], '$.format'), ''), COALESCE(json_extract([[item]].[[value]], '$.errorCode'), ''),
			COALESCE(json_extract([[item]].[[value]], '$.message'), ''), COALESCE(json_extract([[item]].[[value]], '$.details'), '')
		FROM json_each({:items}) AS [[item]] JOIN {{leafen_jobs}} AS [[job]] ON [[job]].[[id]] = {:job} AND [[job]].[[workspace_id]] = {:workspace}`).
		Bind(dbx.Params{"items": string(encoded), "job": workspaceMoveImportID(workspaceID, line.ImportItems.ID), "workspace": workspaceID}).Execute()
	return err
}
