package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A copy into another workspace takes the files only its records' text names
// (product_files_named_in_records.go) as it takes those a reference holds: a
// form's cover and icon and the view's own in a view's settings, a property's
// icon, the pictures and files a button puts in. They are met as the copied
// text is written, wherever in it they are named (workspace_file_names.go);
// each joins the copy's files then, named by its own copy, and the copy waits
// for them as it does for a workspace emoji's picture
// (page_duplication_custom_emoji.go). One the copy's maker may not read, or
// gone, is named no longer: the text would name a file of the workspace it
// left, which no one there opens. Before, a copied form had an empty band
// where its cover was. A copy within its workspace names the same files.

// nameCopiedRecordFiles names, in copied settings and button blocks, the
// copies of the files they name.
func nameCopiedRecordFiles(app core.App, jobID string, records []map[string]any) error {
	named := map[string]struct{}{}
	for _, record := range records {
		mapWorkspaceFileNames(record, func(name workspaceFileName) (string, bool) {
			if fileID, managed := name.fileID(); managed {
				named[fileID] = struct{}{}
			}
			return name.Text, true
		})
	}
	if len(named) == 0 {
		return nil
	}
	copies, crosses, err := copiedNamedFiles(app, jobID, referenceIDs(named))
	if err != nil || !crosses {
		return err
	}
	for _, record := range records {
		mapWorkspaceFileNames(record, func(name workspaceFileName) (string, bool) {
			fileID, managed := name.fileID()
			if !managed {
				return name.Text, true
			}
			if copied := copies[fileID]; copied != "" {
				return productFilePresentationWithID(name.Text, copied), true
			}
			return name.Text, name.Loose && !name.addressed()
		})
	}
	return nil
}

// nameCopiedButtonFiles is nameCopiedRecordFiles for the buttons among a
// copied page's blocks.
func nameCopiedButtonFiles(app core.App, jobID string, blocks []pageDuplicationSourceBlock) error {
	places, contents := []int{}, []map[string]any{}
	for index := range blocks {
		if blocks[index].Type != graphBlockTypeButton {
			continue
		}
		content := map[string]any{}
		if err := json.Unmarshal([]byte(blocks[index].Content), &content); err != nil {
			return err
		}
		places, contents = append(places, index), append(contents, content)
	}
	if err := nameCopiedRecordFiles(app, jobID, contents); err != nil {
		return err
	}
	for at, index := range places {
		encoded, err := json.Marshal(contents[at])
		if err != nil {
			return err
		}
		blocks[index].Content = string(encoded)
	}
	return nil
}

// copiedNamedFiles are the copies, by the file each is of, that a job from
// another workspace makes of the files named, taking along those it hadn't
// met; crosses is whether it is such a job.
func copiedNamedFiles(app core.App, jobID string, fileIDs []string) (copies map[string]string, crosses bool, err error) {
	job, err := loadPageDuplicationJobByID(app, jobID, "")
	page := !errors.Is(err, sql.ErrNoRows)
	if err != nil && page {
		return nil, false, err
	}
	block := storedBlockMoveJob{}
	if !page {
		if block, err = loadBlockMoveJobByID(app, jobID, ""); errors.Is(err, sql.ErrNoRows) {
			return nil, false, nil
		} else if err != nil {
			return nil, false, err
		}
		job = blockCopyDuplicationJob(block)
	}
	if !job.crossWorkspace() {
		return nil, false, nil
	}
	copies, err = pageDuplicationReferenceMappings(app, jobID, "file", fileIDs)
	// A published site's copy takes the files its site shows alone, met with
	// its pages (siteCopyFileReferences).
	if err != nil || !pageDuplicationReadsAsActor(job) {
		return copies, true, err
	}
	taken := []string{}
	for _, fileID := range fileIDs {
		if copies[fileID] != "" {
			continue
		}
		record, err := personAccessSubject(job.ActorID).readWorkspaceFile(app, fileID)
		if isPermissionDenied(err) || errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, true, err
		}
		if workspaceFileRecordBelongsTo(record, job.sourceWorkspace()) {
			taken = append(taken, fileID)
		}
	}
	if len(taken) == 0 {
		return copies, true, nil
	}
	now := time.Now().UTC().UnixMilli()
	if page {
		err = takePageDuplicationNamedFiles(app, job, taken, now)
	} else {
		err = mapBlockCopyFiles(app, block, taken, now)
	}
	if err != nil {
		return nil, true, err
	}
	copies, err = pageDuplicationReferenceMappings(app, jobID, "file", fileIDs)
	return copies, true, err
}

func takePageDuplicationNamedFiles(app core.App, job storedPageDuplicationJob, fileIDs []string, now int64) error {
	for start := 0; start < len(fileIDs); start += pageDuplicationFileMappingBatch {
		references := []pageDuplicationFileReference{}
		for _, fileID := range fileIDs[start:min(start+pageDuplicationFileMappingBatch, len(fileIDs))] {
			references = append(references, pageDuplicationFileReference{
				SourcePageID: job.SourceRootPageID, TargetPageID: job.TargetRootPageID, SourceFileID: fileID,
			})
		}
		if err := storePageDuplicationFileMappings(app, job.ID, references); err != nil {
			return err
		}
	}
	_, err := app.DB().NewQuery(`
		UPDATE {{leafen_page_duplication_file_state}} SET [[files_complete]]=0, [[updated_at]]={:now}
		WHERE [[job_id]]={:jobId} AND EXISTS (SELECT 1 FROM {{leafen_page_duplication_files}}
			WHERE [[job_id]]={:jobId} AND [[status]]='pending')
	`).Bind(dbx.Params{"jobId": job.ID, "now": now}).Execute()
	return err
}

// blockCopyFilesPending is whether a block copy from another workspace named
// files it has yet to copy, its templates' last of all: it isn't done until
// its next turn copies them (advanceBlockCopyFiles).
func blockCopyFilesPending(app core.App, jobID string) (bool, error) {
	pending := 0
	err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_block_copy_files}}
		WHERE [[job_id]]={:jobId} AND [[status]]='pending')`).Bind(dbx.Params{"jobId": jobID}).Row(&pending)
	return pending == 1, err
}
