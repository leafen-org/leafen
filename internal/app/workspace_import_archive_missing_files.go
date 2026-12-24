package app

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An archive made by 0.10.2 or before could name a file it doesn't hold — a
// form's cover, a Teamspace's uploaded icon, a picture a button sets — and was
// refused whole for it, a workspace's only copy with it. It now comes in: what
// names a missing file is empty, as an export leaves it for a file it couldn't
// take, everything else is as it was, and the import says how many files were
// missing and on which pages.

// takeWorkspaceImportArchiveFiles counts the files an archived record names
// (workspace_file_names.go) and empties what names one the archive doesn't
// hold. It answers false for a record that is nothing without its file, a
// workspace emoji.
func takeWorkspaceImportArchiveFiles(tx *sql.Tx, kind string, record map[string]any) (bool, error) {
	missing := []string{}
	var failed error
	fail := func(err error) (string, bool) {
		if failed == nil {
			failed = err
		}
		return "", false
	}
	mapWorkspaceFileNames(record, func(name workspaceFileName) (string, bool) {
		sourceID, marked := strings.CutPrefix(name.Text, workspaceImportArchiveFileMarkerPrefix)
		if !marked {
			return name.Text, true
		}
		if name.Scope == "" || !workspaceExportFileRecordIDPattern.MatchString(sourceID) {
			return fail(workspaceImportInputError())
		}
		result, err := tx.Exec(`UPDATE files SET reference_count = reference_count + 1 WHERE source_id = ?`, sourceID)
		if err != nil {
			return fail(workspaceImportStorageErrorAt(err, "archive-file-reference-inventory"))
		}
		changed, err := result.RowsAffected()
		if err != nil {
			return fail(workspaceImportStorageErrorAt(err, "archive-file-reference-inventory"))
		}
		if changed != 1 {
			missing = append(missing, sourceID)
			return "", false
		}
		return name.Text, true
	})
	if failed != nil || len(missing) == 0 {
		return failed == nil, failed
	}
	pageID, _ := record["pageId"].(string)
	if id, _ := record["id"].(string); kind == workspaceExportItemPage || kind == workspaceExportItemRow {
		pageID = id
	}
	if _, err := tx.Exec(workspaceImportArchiveMissingFilesTable); err != nil {
		return false, workspaceImportStorageErrorAt(err, "archive-missing-files")
	}
	for _, sourceID := range missing {
		if _, err := tx.Exec(`INSERT OR IGNORE INTO missing_files (source_id, page_id) VALUES (?, ?)`, sourceID, pageID); err != nil {
			return false, workspaceImportStorageErrorAt(err, "archive-missing-files")
		}
	}
	return kind != workspaceExportItemCustomEmoji, nil
}

// workspaceImportArchiveMissingFilesTable is what was missing, in the import's
// map; made where it is asked for, as an import begun before it has none.
const workspaceImportArchiveMissingFilesTable = `CREATE TABLE IF NOT EXISTS missing_files (
	source_id TEXT NOT NULL, page_id TEXT NOT NULL, PRIMARY KEY (source_id, page_id))`

// workspaceImportAbsentFiles are the files an archive named and didn't hold,
// and the first pages, here, that named one.
type workspaceImportAbsentFiles struct {
	Files   int      `json:"files"`
	PageIDs []string `json:"pageIds"`
}

// workspaceImportArchiveMissing reads what an archive's records missed, once
// they are all read; nil for none.
func workspaceImportArchiveMissing(db interface {
	workspaceImportArchiveReferenceValidator
	Exec(string, ...any) (sql.Result, error)
}) (*workspaceImportAbsentFiles, error) {
	if _, err := db.Exec(workspaceImportArchiveMissingFilesTable); err != nil {
		return nil, workspaceImportStorageErrorAt(err, "archive-missing-files")
	}
	missing := &workspaceImportAbsentFiles{PageIDs: []string{}}
	if err := db.QueryRow(`SELECT COUNT(DISTINCT source_id) FROM missing_files`).Scan(&missing.Files); err != nil {
		return nil, workspaceImportStorageErrorAt(err, "archive-missing-files")
	}
	if missing.Files == 0 {
		return nil, nil
	}
	rows, err := db.Query(`SELECT DISTINCT page.target_id FROM missing_files AS missing
		JOIN mappings AS page ON page.source_id = missing.page_id AND page.kind IN ('page', 'row')
		ORDER BY page.target_id LIMIT ?`, workspaceExportOmittedPagesShown)
	if err != nil {
		return nil, workspaceImportStorageErrorAt(err, "archive-missing-files")
	}
	defer rows.Close()
	for rows.Next() {
		pageID := ""
		if err := rows.Scan(&pageID); err != nil {
			return nil, workspaceImportStorageErrorAt(err, "archive-missing-files")
		}
		missing.PageIDs = append(missing.PageIDs, pageID)
	}
	if err := rows.Err(); err != nil {
		return nil, workspaceImportStorageErrorAt(err, "archive-missing-files")
	}
	return missing, nil
}

// workspaceImportMissingFilesSaid is it as the import's answer says it, once
// its pages are in.
func workspaceImportMissingFilesSaid(
	app core.App, readerID, workspaceID string, missing *workspaceImportAbsentFiles, status string,
) (int, []workspaceImportMissingFilePage, error) {
	if missing == nil || status != workspaceImportStatusCompleted {
		return 0, nil, nil
	}
	named, err := workspaceFilePages(app, readerID, workspaceID, missing.PageIDs)
	pages := make([]workspaceImportMissingFilePage, len(named))
	for index, page := range named {
		pages[index] = workspaceImportMissingFilePage(page)
	}
	return missing.Files, pages, err
}

// workspaceImportMissingFilesWarning says it in words.
func workspaceImportMissingFilesWarning(files int, pages []workspaceImportMissingFilePage) string {
	if files == 0 {
		return ""
	}
	said := fmt.Sprintf("%d file(s) weren't in the archive, so what showed them is empty", files)
	names := make([]string, len(pages))
	for index, page := range pages {
		names[index] = fmt.Sprintf("%q", page.Title)
	}
	if len(names) > 0 {
		said += ": on " + strings.Join(names, ", ")
	}
	return said + "."
}

// workspaceFilePages names, for whoever asks, the pages a file was left out
// of, those they may read alone.
func workspaceFilePages(app core.App, readerID, workspaceID string, pageIDs []string) ([]workspaceFilePage, error) {
	if len(pageIDs) == 0 {
		return nil, nil
	}
	titles, err := loadPageTitles(context.Background(), app, readerID, workspaceID, pageIDs)
	if err != nil {
		return nil, err
	}
	pages := []workspaceFilePage{}
	for _, pageID := range pageIDs {
		title, there := titles[pageID]
		if !there {
			continue
		}
		if _, err := authorizeReferencedFilePage(app, readerID, pageID); isPermissionDenied(err) {
			continue
		} else if err != nil {
			return nil, err
		}
		pages = append(pages, workspaceFilePage{ID: pageID, Title: title})
	}
	return pages, nil
}
