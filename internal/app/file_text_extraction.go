package app

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/filenames"
	"leafen.org/leafen/internal/filetext"
)

// The words of pdf, docx, xlsx, pptx, HWP, HWPX, OpenDocument (odt, ods,
// odp) and older Office (doc, xls, ppt) files reach search, so an
// agent or a person finds a document nobody has opened. The server reads each
// such file once, lightly — the text only, no layout, as internal/filetext
// reads it for the services beside the documents too — and keeps it beside
// the file; a page's search body takes the text of its file blocks as it
// takes their place in the page, and a database page's that of the files its
// properties hold. What can read
// the page can find the text, nothing else can: the text lives in the page's
// search entry, and it goes with the file. A file read only in part says so
// (partial: "length" past fileTextMaxRunes or a bound the reading keeps,
// "size" past fileTextMaxSourceBytes, unread; "unread" one the readers
// couldn't read), which the documents list and search show.

const (
	fileTextTable          = "leafen_file_text_extracts"
	fileTextMaxSourceBytes = filetext.MaxSourceBytes
	fileTextMaxRunes       = filetext.MaxRunes
	fileTextBatch          = 8
	fileTextIdleDelay      = 30 * time.Second
	fileTextFailureDelay   = time.Minute
	fileTextStatusDone     = "done"
	fileTextStatusSkipped  = "skipped"
	fileTextStatusFailed   = "failed"
	fileTextPartialLength  = "length"
	fileTextPartialSize    = "size"
	fileTextPartialUnread  = "unread"
)

// extractFileText reads a file's words, at most fileTextMaxRunes of them,
// and whether it stopped short of the rest (internal/filetext).
func extractFileText(kind string, source io.ReaderAt, size int64) (text string, cut bool, err error) {
	return filetext.Extract(kind, source, size)
}

const fileTextRunnerStoreKey = "leafen.fileTextRunner"

// notifyFileText wakes the reader of documents, as when a file finished
// uploading.
func notifyFileText(app core.App) {
	if runner, ok := app.Store().Get(fileTextRunnerStoreKey).(*fileTextRunner); ok && runner != nil {
		runner.notify()
	}
}

// fileTextRunner reads the documents not read yet, a few at a time, and
// has the pages that hold them indexed again.
type fileTextRunner struct {
	app  core.App
	wake chan struct{}

	mu     sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
}

func newFileTextRunner(app core.App) *fileTextRunner {
	return &fileTextRunner{app: app, wake: make(chan struct{}, 1)}
}

func (runner *fileTextRunner) Start() {
	runner.mu.Lock()
	defer runner.mu.Unlock()
	if runner.cancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	runner.cancel, runner.done = cancel, make(chan struct{})
	go runGuardedLoop(ctx, runner.app, "file text runner", runner.done, runner.run)
}

func (runner *fileTextRunner) Shutdown(ctx context.Context) error {
	runner.mu.Lock()
	cancel, done := runner.cancel, runner.done
	runner.cancel, runner.done = nil, nil
	runner.mu.Unlock()
	if cancel == nil {
		return nil
	}
	cancel()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// notify wakes the runner, as when a file finishes uploading.
func (runner *fileTextRunner) notify() {
	select {
	case runner.wake <- struct{}{}:
	default:
	}
}

func (runner *fileTextRunner) run(ctx context.Context, done chan struct{}) {
	defer close(done)
	settleFileTextReadingMark(runner.app)
	for {
		read, err := runFileTextTurn(ctx, runner.app)
		wait := fileTextIdleDelay
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			wait = runnerTurnNextWait(runner.app, "file-text.extract", err, fileTextFailureDelay,
				func() { runner.app.Logger().Warn("leafen file text extraction failed", "error", err) })
		} else if read == fileTextBatch {
			wait = 0
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-runner.wake:
			timer.Stop()
		case <-timer.C:
		}
	}
}

// runFileTextTurn reads up to a batch of documents and answers how many.
func runFileTextTurn(ctx context.Context, app core.App) (int, error) {
	candidates := []struct {
		ID string `db:"id"`
	}{}
	// A file that failed before failures said "unread" is read once more:
	// the readers now keep what they read of a file they once dropped whole.
	params := dbx.Params{"pending": productFileUploadPendingDigest, "limit": fileTextBatch}
	if err := app.DB().NewQuery(`
		SELECT [[file]].[[id]] FROM {{leafen_files}} [[file]]
		LEFT JOIN {{leafen_file_text_extracts}} [[text]] ON [[text]].[[file_id]] = [[file]].[[id]]
		WHERE ([[text]].[[file_id]] IS NULL OR [[text]].[[status]] = 'failed' AND [[text]].[[partial]] = '')
			AND [[file]].[[workspace]] != '' AND [[file]].[[sha256]] != {:pending}
			AND ` + fileTextCandidateSQL("[[file]]", params) + `
		ORDER BY [[file]].[[created]], [[file]].[[id]] LIMIT {:limit}
	`).Bind(params).All(&candidates); err != nil {
		return 0, err
	}
	for _, candidate := range candidates {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		if err := readFileTextContext(ctx, app, candidate.ID); err != nil {
			return 0, err
		}
	}
	return len(candidates), nil
}

// readFileText reads one file's words, keeps them and has its pages
// indexed again.
func readFileText(app core.App, fileID string) error {
	return readFileTextContext(context.Background(), app, fileID)
}

// readFileTextContext is readFileText that gives up, keeping nothing, when
// ctx ends — the file is read again when the server is back.
func readFileTextContext(ctx context.Context, app core.App, fileID string) error {
	record, err := app.FindRecordById(filesCollection, fileID)
	if err != nil {
		return refusedUnlessStorage(nil, err)
	}
	status, text, partial := fileTextStatusSkipped, "", ""
	kind := fileTextKind(record.GetString("content_type"), record.GetString("original_name"))
	size := int64(record.GetInt("size"))
	switch {
	case kind != "" && size > fileTextMaxSourceBytes:
		partial = fileTextPartialSize
	case kind != "" && size > 0:
		cut := false
		err = guardedError(app, "file text", func() (err error) {
			text, cut, err = readStoredFileText(ctx, app, record, kind)
			return err
		})
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		status = fileTextStatusDone
		if cut {
			partial = fileTextPartialLength
		}
		if err != nil {
			app.Logger().Info("leafen file text unreadable", "file", fileID, "kind", kind, "error", err)
			status, text, partial = fileTextStatusFailed, "", fileTextPartialUnread
		}
	}
	if err := keepFileText(app, fileID, record.GetString("workspace"), status, text, partial); err != nil {
		return err
	}
	if text == "" && partial == "" {
		return nil
	}
	// The pages holding the file in a block that lists a document
	// (workspaceDocumentHolders), and the database pages whose file
	// properties hold it, found by the file among the
	// references every write of a block or a value keeps beside it
	// (product_file_reference_schema.go): a read the size of the file's
	// holders, where a look through the blocks and the values read every
	// file block on the server and every file value of the workspace for
	// each document read. Found by the file alone (+): the workspace's
	// references are many, the file's few.
	pages := []string{}
	if err := app.DB().NewQuery(`
		SELECT DISTINCT [[block]].[[page_id]] FROM {{leafen_file_references}} [[reference]]
		CROSS JOIN {{leafen_blocks}} [[block]] ON [[block]].[[id]] = [[reference]].[[owner_id]]
		WHERE [[reference]].[[file_id]] = {:fileId} AND [[reference]].[[owner_kind]] = {:block}
			AND [[block]].[[type]] IN ` + workspaceDocumentHoldersSQL + ` AND json_extract([[block]].[[content]], '$.fileId') = {:fileId}
	`).Bind(dbx.Params{"fileId": fileID, "block": productFileReferenceOwnerBlock}).Column(&pages); err != nil {
		return err
	}
	rows := []string{}
	if err := app.DB().NewQuery(`
		SELECT DISTINCT [[stored]].[[row_id]] FROM {{leafen_file_references}} [[reference]]
		CROSS JOIN {{leafen_database_row_values}} [[stored]] ON [[stored]].[[row_id]] = [[reference]].[[owner_id]]
			AND [[stored]].[[property_id]] = [[reference]].[[property_id]]
		WHERE [[reference]].[[file_id]] = {:fileId} AND +[[reference]].[[workspace_id]] = {:workspaceId}
			AND [[reference]].[[owner_kind]] = {:rowValue}
			AND [[stored]].[[workspace_id]] = {:workspaceId} AND [[stored]].[[type]] = 'files'
			AND json_valid([[stored]].[[value]]) AND EXISTS (
				SELECT 1 FROM json_each([[stored]].[[value]]) AS [[attachment]]
				WHERE json_extract([[attachment]].[[value]], '$.fileId') = {:fileId})
	`).Bind(dbx.Params{
		"fileId": fileID, "workspaceId": record.GetString("workspace"), "rowValue": productFileReferenceOwnerRow,
	}).Column(&rows); err != nil {
		return err
	}
	if len(rows) > 0 {
		if err := markDatabaseRowsSearchDirty(context.Background(), app, record.GetString("workspace"), rows); err != nil {
			return err
		}
	}
	for _, pageID := range pages {
		if err := markSearchDirtyByPageID(app, pageID); err != nil {
			return err
		}
	}
	return nil
}

// keepFileText keeps what was read of a file, once — over a failure from
// before failures said "unread", which is read again.
func keepFileText(app core.App, fileID, workspaceID, status, text, partial string) error {
	_, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_file_text_extracts}} ([[file_id]], [[workspace_id]], [[status]], [[text]], [[partial]], [[extracted_at]])
		VALUES ({:fileId}, {:workspaceId}, {:status}, {:text}, {:partial}, {:now})
		ON CONFLICT ([[file_id]]) DO UPDATE SET [[status]] = excluded.[[status]], [[text]] = excluded.[[text]],
			[[partial]] = excluded.[[partial]], [[extracted_at]] = excluded.[[extracted_at]]
		WHERE {{leafen_file_text_extracts}}.[[status]] = 'failed' AND {{leafen_file_text_extracts}}.[[partial]] = ''
	`).Bind(dbx.Params{"fileId": fileID, "workspaceId": workspaceID, "status": status, "text": text,
		"partial": partial, "now": time.Now().UnixMilli()}).Execute()
	return err
}

// readStoredFileText copies a kept file to a temporary file, which the
// readers need to seek in, and reads it.
func readStoredFileText(ctx context.Context, app core.App, record *core.Record, kind string) (string, bool, error) {
	fsys, err := app.NewFilesystem()
	if err != nil {
		return "", false, err
	}
	defer fsys.Close()
	reader, err := fsys.GetReader(productFileStorageKey(record))
	if err != nil {
		return "", false, err
	}
	defer reader.Close()
	temporary, err := serverSpoolFile(app.DataDir(), "file-text")
	if err != nil {
		return "", false, err
	}
	defer os.Remove(temporary.Name())
	defer temporary.Close()
	size, err := io.Copy(temporary, io.LimitReader(reader, fileTextMaxSourceBytes+1))
	if err != nil {
		return "", false, err
	}
	if size > fileTextMaxSourceBytes {
		return "", false, errors.New("the file is larger than its record says")
	}
	if filetext.ReadsApart() {
		return filetext.ExtractContext(ctx, kind, temporary, size)
	}
	// Read in the server itself, the file is named first: should it bring
	// the server down, it is kept as unread when the server is back rather
	// than read again (settleFileTextReadingMark).
	mark := fileTextReadingMark(app)
	if err := os.WriteFile(mark, []byte(record.Id), 0o600); err != nil {
		return "", false, err
	}
	defer os.Remove(mark)
	return filetext.ExtractContext(ctx, kind, temporary, size)
}

// fileTextReadingMark is where the file being read in the server is named.
func fileTextReadingMark(app core.App) string {
	return filepath.Join(leafenTempDir(app.DataDir()), "file-text-reading")
}

// settleFileTextReadingMark keeps a file whose reading the server stopped in
// as unread.
func settleFileTextReadingMark(app core.App) {
	mark := fileTextReadingMark(app)
	named, err := os.ReadFile(mark)
	if err != nil {
		return
	}
	fileID := strings.TrimSpace(string(named))
	record, err := app.FindRecordById(filesCollection, fileID)
	switch {
	case storageFailure(err):
		// The mark stays for the next start.
		return
	case err == nil:
		app.Logger().Warn("leafen file text left unread: the server stopped while reading it", "file", fileID)
		if err := keepFileText(app, fileID, record.GetString("workspace"), fileTextStatusFailed, "", fileTextPartialUnread); err != nil {
			return
		}
	}
	// A file that is gone needs no mark.
	_ = os.Remove(mark)
}

// searchFileText is a file block's line and a document's words for a search
// body: the file block's name, as the page shows it, and its words, and
// whether they are only its beginning or none of it for its size.
type searchFileText struct {
	Name    string
	Text    string
	Partial bool
}

// searchFileTexts are a page's file blocks by block, for its search body: a
// file block's name as it shows (filenames.Kept: one kept before that rule
// is found and shown without what would turn it around), which its page is
// found by (a file block named
// "….txt" found by its name, a PDF's, an embed's or an image's file name
// not), and the words of the document a file, PDF or embed block holds
// (workspaceDocumentHolders).
// A file whose words weren't read is still found by its name (2026-11-12:
// "docx" found nothing, though the page held plan.docx).
func searchFileTexts(app core.App, pageID string) (map[string]searchFileText, error) {
	rows := []struct {
		BlockID string `db:"block_id"`
		Name    string `db:"name"`
		Text    string `db:"text"`
		Partial string `db:"partial"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[block]].[[id]] AS [[block_id]],
			CASE WHEN [[block]].[[type]] = 'file' AND json_valid([[block]].[[content]])
				THEN COALESCE(json_extract([[block]].[[content]], '$.name'), '') ELSE '' END AS [[name]],
			COALESCE([[text]].[[text]], '') AS [[text]], COALESCE([[text]].[[partial]], '') AS [[partial]]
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
		if name == "" && row.Text == "" && row.Partial == "" {
			continue
		}
		texts[row.BlockID] = searchFileText{Name: name, Text: row.Text, Partial: row.Partial != ""}
	}
	return texts, nil
}

// searchPropertyFileTexts are the words of the files a database page's
// properties hold, in the properties' order and each value's, leaving out
// properties the database's access rules keep from search.
func searchPropertyFileTexts(app core.App, rowID string, hidden func(propertyID string) bool) ([]searchFileText, error) {
	rows := []struct {
		PropertyID string `db:"property_id"`
		Text       string `db:"text"`
		Partial    string `db:"partial"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[value]].[[property_id]], [[text]].[[text]], [[text]].[[partial]]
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
			texts = append(texts, searchFileText{Text: row.Text, Partial: row.Partial != ""})
		}
	}
	return texts, nil
}
