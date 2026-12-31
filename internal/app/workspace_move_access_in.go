package app

import (
	"errors"
	"net/http"
	"path/filepath"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The new server's side of who could open what (workspace_move_access_lines.go).

// access takes the file of who could open what, once, after the bundle.
func (in *workspaceMoveIn) access(event *core.RequestEvent) error {
	in.mu.Lock()
	slot := in.held(event)
	if slot == nil || slot.state != workspaceMoveInReceiving || slot.upload == nil || slot.access != nil {
		in.mu.Unlock()
		return workspaceMoveRefused(event)
	}
	in.mu.Unlock()
	directory := filepath.Join(event.App.DataDir(), workspaceImportDirectory)
	key := workspaceMoveFilePrefix + slot.code.ID + ".access.ndjson"
	sum, size, err := stageWorkspaceImportArchiveBytes(directory, key, workspaceMoveInBody(event))
	if err != nil || size > workspaceMoveBundleBytes {
		if err == nil {
			_ = removeWorkspaceImportSourceFile(event.App.DataDir(), key)
		}
		return apiError(event, http.StatusBadRequest, errorCodeWorkspaceMoveFailed, "Couldn't keep who could open what.")
	}
	in.mu.Lock()
	defer in.mu.Unlock()
	if in.held(event) != slot || slot.state != workspaceMoveInReceiving {
		_ = removeWorkspaceImportSourceFile(event.App.DataDir(), key)
		return workspaceMoveRefused(event)
	}
	slot.access = &workspaceImportArchiveUpload{StorageKey: key, SHA256: sum, Bytes: size}
	return event.JSON(http.StatusOK, workspaceMoveAccessFile{SHA256: sum, Bytes: size})
}

// keptAccess is what the move's import keeps of who could open what: the
// file the old server sent, or one written of the lists an older server's
// request carries, and the public pages, read from it, to offer again.
func (in *workspaceMoveIn) keptAccess(app core.App, slot *workspaceMoveInSlot, sent *workspaceMoveAccess) (*workspaceMoveAccess, error) {
	if sent == nil {
		return nil, nil
	}
	in.mu.Lock()
	staged := slot.access
	in.mu.Unlock()
	kept := &workspaceMoveAccess{}
	if sent.File != nil {
		if staged == nil || staged.SHA256 != sent.File.SHA256 || staged.Bytes != sent.File.Bytes {
			return nil, errors.New("who could open what isn't the file this server kept")
		}
		kept.File = &workspaceMoveAccessFile{StorageKey: staged.StorageKey, SHA256: staged.SHA256, Bytes: staged.Bytes}
	} else {
		key := workspaceMoveFilePrefix + slot.code.ID + ".access.ndjson"
		sum, size, err := writeWorkspaceMoveAccessListed(filepath.Join(app.DataDir(), workspaceImportDirectory, key), sent)
		if err != nil {
			return nil, err
		}
		in.mu.Lock()
		slot.access = &workspaceImportArchiveUpload{StorageKey: key, SHA256: sum, Bytes: size}
		in.mu.Unlock()
		kept.File = &workspaceMoveAccessFile{StorageKey: key, SHA256: sum, Bytes: size}
	}
	if sum, size, err := workspaceMoveHistoryDigest(filepath.Join(app.DataDir(), workspaceImportDirectory, kept.File.StorageKey)); err != nil ||
		sum != kept.File.SHA256 || size != kept.File.Bytes {
		return nil, errors.Join(errors.New("who could open what isn't the bytes the old server sent"), err)
	}
	err := eachWorkspaceMoveAccessLine(app.DataDir(), kept, 0, func(line workspaceMoveAccessLine, _ int64) (bool, error) {
		if line.Link != nil {
			kept.Links = append(kept.Links, *line.Link)
		}
		if line.Site != nil {
			kept.Sites = append(kept.Sites, *line.Site)
		}
		if line.Form != nil {
			kept.Forms = append(kept.Forms, *line.Form)
		}
		return true, nil
	})
	return kept, err
}

// workspaceMoveSourceKeys are the files beside a moved workspace's bundle its
// import removes once it is done: its pages' history — with the files only
// the history names, when withFiles — and who could open what.
func workspaceMoveSourceKeys(payload workspaceImportJobPayload, withFiles bool) []string {
	keys := []string{}
	if payload.History != nil {
		keys = append(keys, payload.History.StorageKey)
		for _, file := range payload.History.Files {
			if withFiles {
				keys = append(keys, file.StorageKey)
			}
		}
	}
	if payload.MoveAccess != nil && payload.MoveAccess.File != nil {
		keys = append(keys, payload.MoveAccess.File.StorageKey)
	}
	return keys
}
