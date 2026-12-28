package app

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// "Opened file only" (personAccess "openedFile"): the narrowest reach an app
// may ask for. Its screen, opened on
// a file from the file's block, or from a database page's files property,
// gets a token held to that file: it reads that file, uploads, and saves to
// it or to a copy it keeps beside it — nothing else of the person's — and
// its own storage. Elsewhere the app reaches no data of the person's. An
// injected script in an editor with such a token stops at the document it
// opened.

const appOpenedFileAccess = "openedFile"

// appConnectionScope is the scope an app's connection keeps: an opened-file
// app's is content, and each of its tokens holds it to the opened file.
func appConnectionScope(manifest appManifest) string {
	if manifest.PersonAccess == appOpenedFileAccess {
		return userKeyScopeNames[userKeyScopeContent]
	}
	return manifest.PersonAccess
}

// appOpenedFile is the file a screen opened on, as the shell names it: a
// block's on the page, or one file of the page's files property (a
// database page's).
type appOpenedFile struct {
	PageID     string
	BlockID    string
	PropertyID string
	FileID     string
}

// A file of a database page's files property is held as
// "files:<property ID>:<file ID>" among the blocks a token reaches; the
// opened page is the database page.
const appOpenedRowFilePrefix = "files:"

func appOpenedRowFileEntry(propertyID, fileID string) string {
	return appOpenedRowFilePrefix + propertyID + ":" + fileID
}

// appOpenedFileHeld checks that the person may read the page and that the
// block on it, or its files property, holds the stored file, answering what
// the token is held to; err is a read the database failed, not a refusal.
func appOpenedFileHeld(app core.App, userID string, opened appOpenedFile) (string, bool, error) {
	if opened.PropertyID != "" || opened.FileID != "" {
		row, err := authorizeDatabaseRowPage(app, userID, opened.PageID, permissionWorkspaceRead)
		if storageFailure(err) {
			return "", false, err
		} else if err != nil {
			return "", false, nil
		}
		target, err := rowFileIn(app, userID, row, opened.PropertyID, opened.FileID)
		if errors.As(err, new(rowFileMissing)) {
			return "", false, nil
		}
		if err != nil {
			return "", false, err
		}
		return appOpenedRowFileEntry(target.PropertyID, opened.FileID), true, nil
	}
	if _, err := authorizePageBody(app, userID, opened.PageID, permissionWorkspaceRead); storageFailure(err) {
		return "", false, err
	} else if err != nil {
		return "", false, nil
	}
	blockID := opened.BlockID
	if resolved, ok := resolveNotionBlockID(app, blockID); ok {
		blockID = resolved
	}
	block, found, err := loadStoredNotionBlock(app, blockID)
	if err != nil || !found || block.PageID != opened.PageID {
		return "", false, err
	}
	if _, managed := graphManagedFileBlockTypes[block.Type]; !managed {
		return "", false, nil
	}
	content, err := parseGraphFileBlockContent(json.RawMessage(block.Content))
	if err != nil || content.FileID == "" {
		return "", false, nil
	}
	return block.ID, true, nil
}

// appOpenedFileKeep adds what a token reaches — a copy the screen kept,
// a block or a files property's file — to it.
func appOpenedFileKeep(app core.App, authority userKeyAuthority, held string) error {
	if slices.Contains(authority.OpenedBlockIDs, held) {
		return nil
	}
	return appOpenedFileHold(app, authority, append(slices.Clone(authority.OpenedBlockIDs), held))
}

// appOpenedFileReaches is whether a token may save to what is held by a name
// so: any but one held to the file it opened may, as far as its person may.
func appOpenedFileReaches(authority userKeyAuthority, held string) bool {
	return authority.DelegationHash == "" || authority.OpenedPageID == "" || slices.Contains(authority.OpenedBlockIDs, held)
}

// appOpenedFileFollow moves a token held to a files property's file to the
// file a save put in its place there.
func appOpenedFileFollow(app core.App, authority userKeyAuthority, from, to string) error {
	held := slices.Clone(authority.OpenedBlockIDs)
	for index, entry := range held {
		if entry == from {
			held[index] = to
		}
	}
	return appOpenedFileHold(app, authority, held)
}

func appOpenedFileHold(app core.App, authority userKeyAuthority, held []string) error {
	if authority.DelegationHash == "" || authority.OpenedPageID == "" {
		return nil
	}
	encoded, err := json.Marshal(held)
	if err != nil {
		return err
	}
	_, err = app.DB().Update(appDelegationsTable, dbx.Params{"file_block_ids": string(encoded)},
		dbx.HashExp{"token_hash": authority.DelegationHash}).Execute()
	return err
}

var (
	appOpenedFileRead    = regexp.MustCompile(`^/files/([^/]+)$`)
	appOpenedFileUpload  = regexp.MustCompile(`^/files/uploads(/[^/]+(/parts/[^/]+|/complete)?)?$`)
	appOpenedFileSave    = regexp.MustCompile(`^/pages/([^/]+)/blocks/([^/]+)/(file|file-copy)$`)
	appOpenedRowFileSave = regexp.MustCompile(`^/pages/([^/]+)/properties/([^/]+)/files/([^/]+)/(file|file-copy)$`)
	appOpenedFileStorage = regexp.MustCompile(`^/apps/([^/]+)/storage(/.*)?$`)
)

var errAppOpenedFileOutside = errors.New("an opened-file app reaches only the file it opened")

// appOpenedFileAllows says whether a call with an opened-file token stays
// within the file it opened.
func appOpenedFileAllows(app core.App, request *http.Request, authority userKeyAuthority, path string, body []byte) error {
	method := request.Method
	if match := appOpenedFileStorage.FindStringSubmatch(path); path == "/app-storage" || match != nil && match[1] == authority.AppInstallID {
		return nil
	}
	if match := appOpenedFileSave.FindStringSubmatch(path); match != nil {
		if (match[3] == "file" && method != http.MethodPut) || (match[3] == "file-copy" && method != http.MethodPost) {
			return errAppOpenedFileOutside
		}
		blockID := match[2]
		if resolved, ok := resolveNotionBlockID(app, blockID); ok {
			blockID = resolved
		}
		if match[1] != authority.OpenedPageID || !slices.Contains(authority.OpenedBlockIDs, blockID) {
			return errAppOpenedFileOutside
		}
		return nil
	}
	if match := appOpenedRowFileSave.FindStringSubmatch(path); match != nil {
		if (match[4] == "file" && method != http.MethodPut) || (match[4] == "file-copy" && method != http.MethodPost) ||
			match[1] != authority.OpenedPageID || !slices.Contains(authority.OpenedBlockIDs, appOpenedRowFileEntry(match[2], match[3])) {
			return errAppOpenedFileOutside
		}
		return nil
	}
	if appOpenedFileUpload.MatchString(path) && method != http.MethodGet {
		// An upload goes to the opened page's workspace.
		if path == "/files/uploads" {
			// Read as the handler reads it, every spelling of the field.
			fields := readUserKeyBodyFields(request.Header.Get("Content-Type"), body)
			fields.addForm(request.URL.Query())
			workspaceID, single := fields.one("workspaceId")
			if !fields.readable || !single || workspaceID != appOpenedFileWorkspace(app, authority.OpenedPageID) {
				return errAppOpenedFileOutside
			}
		}
		return nil
	}
	if match := appOpenedFileRead.FindStringSubmatch(path); match != nil && method == http.MethodGet && match[1] != "uploads" {
		// The file a kept block holds now, or a files property's file the
		// token is held to that the property still holds.
		blocks := []any{}
		for _, held := range authority.OpenedBlockIDs {
			if propertyFile, ok := strings.CutPrefix(held, appOpenedRowFilePrefix); ok {
				propertyID, fileID, _ := strings.Cut(propertyFile, ":")
				if fileID != match[1] {
					continue
				}
				holds, err := appOpenedRowFileHolds(app, authority.OwnerID, authority.OpenedPageID, propertyID, fileID)
				if err != nil {
					return refusedUnlessStorage(errAppOpenedFileOutside, err)
				}
				if holds {
					return nil
				}
				continue
			}
			blocks = append(blocks, held)
		}
		var held int
		if len(blocks) > 0 {
			if err := app.DB().Select("COUNT(*)").From("leafen_blocks").
				Where(dbx.HashExp{"page_id": authority.OpenedPageID}).AndWhere(dbx.In("id", blocks...)).
				AndWhere(dbx.NewExp("json_extract([[content]], '$.fileId') = {:file}", dbx.Params{"file": match[1]})).
				Row(&held); err != nil {
				return refusedUnlessStorage(errAppOpenedFileOutside, err)
			}
		}
		if held == 0 {
			return errAppOpenedFileOutside
		}
		return nil
	}
	return errAppOpenedFileOutside
}

// appOpenedFileWorkspace is the workspace of the page a file was opened on.
func appOpenedFileWorkspace(app core.App, pageID string) string {
	page, err := app.FindRecordById(pagesCollection, pageID)
	// dropped read: unread, the upload is taken as outside the opened file's workspace and refused, the narrower side
	if err != nil {
		return ""
	}
	return page.GetString("workspace")
}

// appOpenedRowFileHolds is whether a database page's files property holds a
// stored file its reader sees now.
func appOpenedRowFileHolds(app core.App, readerID, pageID, propertyID, fileID string) (bool, error) {
	row, err := loadDatabaseRowPageAuthority(app, pageID)
	if storageFailure(err) {
		return false, err
	} else if err != nil {
		return false, nil
	}
	_, err = rowFileIn(app, readerID, row, propertyID, fileID)
	if errors.As(err, new(rowFileMissing)) {
		return false, nil
	}
	return err == nil, err
}
