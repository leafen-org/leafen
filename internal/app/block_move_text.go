package app

import (
	"context"
	"database/sql"
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// blockMoveText is a page's text document as one window of a move or copy
// changes it: taken up from the job's last window, as its structure is
// (blockMoveStructures), and stored as what the window changed in it. Read
// from storage and stored whole by every window of 32 blocks, the text made
// a move or a copy take the square of the page's length.
type blockMoveText struct {
	pageID string
	doc    *crdt.Doc
	since  crdt.ChangeMark
	mark   int64
	marked bool
	bytes  int
}

func loadBlockMoveText(app core.App, pageID string) (*blockMoveText, error) {
	text := &blockMoveText{pageID: pageID}
	var err error
	if text.mark, text.marked, err = loadYgoStreamMark(app, ygoCollaborationStream, pageID); err != nil {
		return nil, err
	}
	writer := ygoServerWriters.lease(app, ygoCollaborationStream, pageID)
	if text.marked {
		text.doc, text.bytes = writer.take(ygoTextDocuments, pageID, text.mark)
	}
	if text.doc == nil {
		_, parts, _, err := loadYgoStreamParts(app, ygoCollaborationStream, pageID)
		if err != nil {
			return nil, err
		}
		if text.doc, err = writer.document(parts); err != nil {
			return nil, err
		}
		text.bytes = ygoStreamPartsBytes(parts)
	}
	writer.keepAtCommit(app, text.doc)
	text.since = crdt.MarkChanges(text.doc)
	return text, nil
}

// storeRoomTypingBeforeBlockMove stores the typing the open rooms of a move's
// or copy's pages hold before a window of it, which takes its blocks' words as
// they are stored: a line moved within a few seconds of the last key in it
// left them behind, under no line (2026-12-24, through the API and as another
// person typed on). The screen waits for its own words to be stored
// (page_text_stored.go), and no one's else.
func storeRoomTypingBeforeBlockMove(ctx context.Context, app core.App, jobID string) error {
	if !storesRoomTypingAhead(ctx, app) {
		return nil
	}
	job, err := loadBlockMoveJobByID(app, jobID, "")
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	storeRoomTypingBeforeWrite(ctx, app, job.SourcePageID, job.DestinationPageID)
	return nil
}

// store stores what the window changed in the page's text, and leaves the
// document, once the window is committed, for the job's next.
func (text *blockMoveText) store(app core.App) error {
	update := crdt.EncodeChangesSinceV1(text.doc, text.since)
	changes, err := inspectYgoUpdateChanges(update)
	if err != nil {
		return err
	}
	if changes.hasStructs || changes.hasDeletes {
		if err := storeYgoChange(app, ygoCollaborationStream, text.pageID, update); err != nil {
			return err
		}
		publishStoredYgoUpdateAfterCommit(app, text.pageID, update)
		text.bytes += len(update)
		if text.mark, text.marked, err = loadYgoStreamMark(app, ygoCollaborationStream, text.pageID); err != nil {
			return err
		}
	}
	if text.marked {
		ygoTextDocuments.putAtCommit(app, text.pageID, text.mark, text.doc, text.bytes)
	}
	return nil
}

// blockCopySource is the page a copy's blocks are on, its structure and its
// text, as one window reads them until done is called: lent by those who keep
// them (ygo_document_reads.go), or for a copy within its page the documents
// the window writes.
type blockCopySource struct {
	structure, text *crdt.Doc
	done            func()
}

func readBlockCopySource(
	app core.App, job storedBlockMoveJob, item storedBlockMoveItem, structure, text *crdt.Doc,
) (blockCopySource, error) {
	if job.SourcePageID == job.DestinationPageID {
		return blockCopySource{structure: structure, text: text, done: func() {}}, nil
	}
	text, _, textRead, err := borrowYgoStreamDocument(app, ygoCollaborationStream, job.SourcePageID)
	if err != nil {
		return blockCopySource{}, err
	}
	structure, _, structureRead, err := borrowYgoStreamDocument(app, ygoStructuralStream, job.SourcePageID)
	if err != nil {
		textRead()
		return blockCopySource{}, err
	}
	source := blockCopySource{structure: structure, text: text, done: func() { structureRead(); textRead() }}
	if metadata := structure.GetMap(ygoBlockMetadataRoot); metadata.Has(item.BlockID) || len(metadata.Keys()) > 0 {
		return source, nil
	}
	// A body written with its page, before anyone's change, has its structure
	// from its stored blocks, as a change to it reads it
	// (loadStructuralMutationBatch): a page made with blocks through the
	// Public API, copied, had none, and its copy failed (2026-11-14).
	source.structure, _, err = loadYgoStructuralDoc(app, job.SourcePageID)
	if err == nil {
		err = seedStructuralGraphDocument(app, job.SourcePageID, source.structure)
	}
	if err != nil {
		source.done()
	}
	return source, err
}
