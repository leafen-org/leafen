package app

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What an archive carries beside its pages' and databases' own changes —
// comments, templates, automations, blocks in the trash, custom emojis and
// the bodies of database pages — goes in a chunk at a time, in the write that
// moves the import on. Most are read again here against what is in by then,
// and one refused took the whole chunk with it, and the chunk the whole
// archive: a workspace's backup came to nothing for one comment.
//
// So a chunk refused is written again an item at a time: each as it was, or
// in the nearest shape the workspace takes, or not at all, and the import
// says which (workspace_import_archive_left_out.go). What stops the whole
// import still does: the database failing, someone who may no longer import
// here, and the organization's own rules and limits.

// workspaceImportItemRefusal is why a write refused what an item holds;
// false for an error that isn't about the item, which is the import's.
func workspaceImportItemRefusal(err error) (string, bool) {
	pathError := &os.PathError{}
	if err == nil || storageFailure(err) || isPermissionDenied(err) || errors.As(err, &pathError) ||
		errors.Is(err, errDLPPolicyBlocked) || errors.Is(err, errDLPPolicyUnavailable) {
		return "", false
	}
	if refusal := (&graphRequestError{}); errors.As(err, &refusal) {
		switch refusal.status {
		case http.StatusBadRequest, http.StatusNotFound, http.StatusConflict, http.StatusUnprocessableEntity:
			return refusalMessage(refusal.message, refusal.reason), true
		}
		return "", false
	}
	failure := &workspaceImportFailureError{}
	if errors.As(err, &failure) {
		switch failure.code {
		case errorCodeWorkspaceImportStorageUnavailable, errorCodeWorkspaceImportDatabaseBusy, errorCodeWorkspaceImportTargetNotFresh:
			return "", false
		}
	}
	if refusal := workspaceImportRefusal(err); refusal != nil && refusal.detail != "" {
		return refusal.detail, true
	}
	return workspaceImportLeftOutUnfit, true
}

const workspaceImportLeftOutUnfit = "It doesn't fit what came in with it"

// inWorkspaceImportSavepoint writes something in the transaction app is in,
// and takes back what it wrote when it fails.
func inWorkspaceImportSavepoint(app core.App, write func() error) error {
	run := func(statement string) error {
		_, err := app.DB().NewQuery(statement).Execute()
		return err
	}
	if err := run(`SAVEPOINT leafen_import_item`); err != nil {
		return err
	}
	if err := write(); err != nil {
		return errors.Join(err, run(`ROLLBACK TO leafen_import_item`), run(`RELEASE leafen_import_item`))
	}
	return run(`RELEASE leafen_import_item`)
}

// applyWorkspaceArchiveItems writes a chunk's items and moves the import on,
// in one transaction.
func (r *durableJobRunner) applyWorkspaceArchiveItems(
	job storedJob, payload workspaceImportJobPayload, chunk workspaceImportStagedChunk, nextOffset int64,
	write func(app core.App, current storedJob, authorization workspaceAuthorization, items []workspaceImportStagedItem) error,
) error {
	return r.app.RunInTransaction(func(txApp core.App) error {
		current, currentPayload, authorization, err := loadWorkspaceImportItemTurn(txApp, job, payload)
		if err != nil || current.ID == "" {
			return err
		}
		left, err := writeWorkspaceImportItems(txApp, chunk.Items, func(items []workspaceImportStagedItem) error {
			return write(txApp, current, authorization, items)
		})
		if err != nil {
			return err
		}
		currentPayload.LeftOut.add(left...)
		return finishWorkspaceImportItemTurn(r, txApp, current, currentPayload, chunk, nextOffset)
	})
}

// writeWorkspaceImportItems writes items together, or apart once they are
// refused together, and gives the places that didn't come in as they were.
func writeWorkspaceImportItems(
	app core.App, items []workspaceImportStagedItem, write func([]workspaceImportStagedItem) error,
) ([]workspaceImportLeftOut, error) {
	err := inWorkspaceImportSavepoint(app, func() error { return write(items) })
	if err == nil {
		return nil, nil
	}
	if _, refused := workspaceImportItemRefusal(err); !refused {
		return nil, err
	}
	left := []workspaceImportLeftOut{}
	for _, item := range items {
		first, waits := "", workspaceImportLeftOut{}
		for index, shape := range workspaceImportItemShapes(item) {
			err := inWorkspaceImportSavepoint(app, func() error { return write([]workspaceImportStagedItem{shape}) })
			if err == nil {
				// An automation is there whole, off until its importer sees to it.
				if index > 0 && shape.Automation != nil {
					waits.What = workspaceImportLeftOutAutomations
				}
				break
			}
			if closed := (*importedAutomationClosed)(nil); errors.As(err, &closed) {
				waits = closed.left()
			}
			why, refused := workspaceImportItemRefusal(err)
			if !refused {
				return nil, err
			}
			if first == "" {
				first = why
			}
		}
		if first != "" {
			place := workspaceImportItemPlace(item)
			place.Why = first
			if waits.What != "" {
				place.What, place.Steps, place.Trigger, place.Name = waits.What, waits.Steps, waits.Trigger, strings.TrimSpace(item.Automation.Name)
				if place.Database, err = importedDatabaseTitle(app, item.Automation.DataSourceID); err != nil {
					return nil, err
				}
			}
			left = append(left, place)
		}
	}
	return left, nil
}

// workspaceImportItemPlace is an item as a place left out: the page here it
// is on, and what it is.
func workspaceImportItemPlace(item workspaceImportStagedItem) workspaceImportLeftOut {
	place := workspaceImportLeftOut{PageID: item.PageID}
	switch {
	case item.Comment != nil:
		place.ID, place.What = item.Comment.ID, workspaceExportItemComment
		if item.Comment.TargetKind == commentTargetDatabaseRow {
			place.PageID = item.Comment.TargetID
		}
	case item.Template != nil:
		place.ID, place.What = item.Template.ID, workspaceExportItemTemplate
	case item.Automation != nil:
		place.ID, place.What = item.Automation.ID, workspaceExportItemDatabaseAutomation
	case item.BlockTrash != nil:
		place.ID, place.What = item.BlockTrash.RootBlockID, workspaceExportItemBlockTrash
	case item.RowBlockTrash != nil:
		place.ID, place.What, place.PageID = item.RowBlockTrash.RootBlockID, workspaceExportItemRowBlockTrash, item.RowBlockTrash.RowID
	case item.CustomEmoji != nil:
		place.ID, place.What = item.CustomEmoji.ID, workspaceExportItemCustomEmoji
	case item.RowPageBlock != nil:
		place.ID, place.What, place.PageID = item.RowPageBlock.ID, item.RowPageBlock.Type, item.RowPageBlock.RowID
	}
	return place
}

// workspaceImportItemShapes are an item and what stands nearest to it, the
// first the workspace takes being written: a comment as one of its own, not a
// reply, without its reactions, without its files or without all three, its
// words kept all the while; a template with the blocks of its body that don't
// read as text, then without its values and look, then with its name alone; an
// emoji under a name no one else's; a database page's block as text, then at
// the top of its page; an automation stopped, all of it there. A deletion
// stands as it was or not at all: half of one would do something else.
func workspaceImportItemShapes(item workspaceImportStagedItem) []workspaceImportStagedItem {
	shapes := []workspaceImportStagedItem{item}
	switch {
	case item.Comment != nil:
		apart := func(comment *workspaceImportStagedComment) { comment.ParentID = "" }
		plain := func(comment *workspaceImportStagedComment) { comment.Reactions, comment.ThreadState = nil, nil }
		words := func(comment *workspaceImportStagedComment) { comment.Body = commentBodyWithoutFiles(comment.Body) }
		for _, changes := range [][]func(*workspaceImportStagedComment){{apart}, {plain}, {words}, {apart, plain, words}} {
			comment := *item.Comment
			for _, change := range changes {
				change(&comment)
			}
			shapes = append(shapes, workspaceImportStagedItem{PageID: item.PageID, Comment: &comment})
		}
	case item.Template != nil:
		read := templateBlocksThatRead(item.Template.Blocks)
		for _, body := range []struct {
			blocks json.RawMessage
			bare   bool
		}{{read, false}, {read, true}, {json.RawMessage(`[]`), true}} {
			template := *item.Template
			template.Blocks = body.blocks
			if body.bare {
				template.Properties, template.PropertySpans, template.Icon = json.RawMessage(`{}`), nil, ""
				template.workspaceImportStagedPageLook = workspaceImportStagedPageLook{}
			}
			shapes = append(shapes, workspaceImportStagedItem{PageID: item.PageID, Template: &template})
		}
	case item.Automation != nil && item.Automation.Status == databaseAutomationStatusActive:
		stopped := *item.Automation
		stopped.Status, stopped.PausedReason = databaseAutomationStatusPaused, databaseAutomationPausedReasonProperty
		shapes = append(shapes, workspaceImportStagedItem{PageID: item.PageID, Automation: &stopped})
	case item.CustomEmoji != nil:
		emoji := *item.CustomEmoji
		emoji.Carried = true
		shapes = append(shapes, workspaceImportStagedItem{PageID: item.PageID, CustomEmoji: &emoji})
	case item.RowPageBlock != nil:
		text := *item.RowPageBlock
		encoded, _ := json.Marshal(map[string]any{"content": text.Content})
		text.Type = graphBlockTypeParagraph
		text.Content, _ = json.Marshal(workspaceImportArchivePlainContent(string(encoded)))
		top := text
		top.ParentID = ""
		shapes = append(shapes, workspaceImportStagedItem{PageID: item.PageID, RowPageBlock: &text},
			workspaceImportStagedItem{PageID: item.PageID, RowPageBlock: &top})
	}
	return shapes
}

// templateBlockReads says whether a template's body takes a block, wherever
// it stands.
func templateBlockReads(block graphBlock) bool {
	block.ParentID, block.AfterID = nil, nil
	_, err := prepareDatabaseTemplateBody([]graphBlock{block}, true)
	return err == nil
}

// commentBodyWithoutFiles is a comment's body without the files it names.
func commentBodyWithoutFiles(body json.RawMessage) json.RawMessage {
	fields := map[string]any{}
	if json.Unmarshal(body, &fields) != nil {
		return body
	}
	delete(fields, "attachmentIds")
	without, err := json.Marshal(fields)
	if err != nil {
		return body
	}
	return without
}

// templateBlocksThatRead are a template's body blocks as a body takes them,
// each asked alone: one it doesn't as text, and where that doesn't read
// either, the blocks under it stand where it stood.
func templateBlocksThatRead(raw json.RawMessage) json.RawMessage {
	blocks := []graphBlock{}
	if json.Unmarshal(raw, &blocks) != nil {
		return json.RawMessage(`[]`)
	}
	above := map[string]*string{}
	kept := []graphBlock{}
	for _, block := range blocks {
		if !templateBlockReads(block) {
			encoded, _ := json.Marshal(map[string]any{"content": block.Content})
			block.Type = graphBlockTypeParagraph
			block.Content, _ = json.Marshal(workspaceImportArchivePlainContent(string(encoded)))
		}
		if !templateBlockReads(block) {
			above[block.ID] = block.ParentID
			continue
		}
		kept = append(kept, block)
	}
	for index := range kept {
		for steps := 0; kept[index].ParentID != nil && steps < len(blocks); steps++ {
			parent, gone := above[*kept[index].ParentID]
			if !gone {
				break
			}
			kept[index].ParentID = parent
		}
	}
	encoded, err := json.Marshal(kept)
	if err != nil {
		return json.RawMessage(`[]`)
	}
	return encoded
}
