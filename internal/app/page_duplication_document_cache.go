package app

import (
	"database/sql"
	"errors"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// Between a page's windows its copy keeps in memory the source's text, read
// once, and the documents it adds the copy's blocks and text to. Those hold what this server added, which stands
// on its own: no window needs what is stored of the copy, and one that finds
// the stored document changed since it added to it — a window rolled back, a
// restart, its updates compacted — goes on in a new one, under a number of
// its own.

type pageDuplicationDocuments struct {
	// source is the source page's text, nil for a page without any, and
	// sourceMark what its stored document was marked as it was read
	// (ygo_document_marks.go), 0 on a server without marks.
	source          *crdt.Doc
	sourceMark      int64
	structure, text *pageDuplicationDocument
	idle            *time.Timer
}

// pageDuplicationDocument is one of a copy's documents as this server adds
// to it: since is where it stood when it was last stored, mark the stored
// document's then (ygo_document_marks.go).
type pageDuplicationDocument struct {
	doc    *crdt.Doc
	since  crdt.ChangeMark
	mark   int64
	marked bool
}

const (
	maxPageDuplicationDocumentsKept = 8
	// pageDuplicationDocumentsIdle is how long the documents of a copy that
	// went no further stay.
	pageDuplicationDocumentsIdle = time.Minute
)

var pageDuplicationDocumentsKept = struct {
	sync.Mutex
	entries map[string]*pageDuplicationDocuments
}{entries: map[string]*pageDuplicationDocuments{}}

func pageDuplicationDocumentsKey(jobID, sourcePageID string) string {
	return jobID + "\x00" + sourcePageID
}

func newPageDuplicationDocument(doc *crdt.Doc) *pageDuplicationDocument {
	return &pageDuplicationDocument{doc: doc, since: crdt.MarkChanges(doc)}
}

// takePageDuplicationDocuments gives a window the page's documents, taking
// them out of those kept.
func takePageDuplicationDocuments(app core.App, jobID string, item storedPageDuplicationItem) (*pageDuplicationDocuments, error) {
	documents, err := takePageDuplicationSource(app, jobID, item.SourcePageID)
	if err != nil {
		return nil, err
	}
	if documents.structure, err = documents.structure.goesOn(app, ygoStructuralStream, item.TargetPageID); err != nil {
		return nil, err
	}
	documents.text, err = documents.text.goesOn(app, ygoCollaborationStream, item.TargetPageID)
	return documents, err
}

// takePageDuplicationSource takes the page's documents out of those kept
// while its text stands as it was read; changed since — before the copy held
// the page, or as a window that held it was rolled back — it is read again.
func takePageDuplicationSource(app core.App, jobID, sourcePageID string) (*pageDuplicationDocuments, error) {
	key := pageDuplicationDocumentsKey(jobID, sourcePageID)
	pageDuplicationDocumentsKept.Lock()
	documents := pageDuplicationDocumentsKept.entries[key]
	delete(pageDuplicationDocumentsKept.entries, key)
	pageDuplicationDocumentsKept.Unlock()
	if documents != nil {
		documents.idle.Stop()
		if mark, _, err := loadYgoStreamMark(app, ygoCollaborationStream, sourcePageID); err != nil {
			return nil, err
		} else if mark != 0 && mark == documents.sourceMark {
			return documents, nil
		}
	}
	read, err := readPageDuplicationSource(app, sourcePageID)
	if err == nil && documents != nil {
		read.structure, read.text = documents.structure, documents.text
	}
	return read, err
}

func readPageDuplicationSource(app core.App, sourcePageID string) (*pageDuplicationDocuments, error) {
	documents := &pageDuplicationDocuments{}
	mark, _, err := loadYgoStreamMark(app, ygoCollaborationStream, sourcePageID)
	if err != nil {
		return nil, err
	}
	source, found, err := loadYgoDoc(app, sourcePageID)
	if err != nil {
		return nil, err
	}
	if found {
		documents.source, documents.sourceMark = source, mark
	}
	return documents, nil
}

// readPageDuplicationSourceAhead reads the text of the page a copy's turn
// comes to before the turn begins to write: a long page's takes a moment that
// nobody's saving waits for then.
func readPageDuplicationSourceAhead(app core.App, job storedPageDuplicationJob) error {
	item, err := nextPageDuplicationCopyItem(app, job.ID)
	if errors.Is(err, sql.ErrNoRows) || err == nil && item.BlocksCopied {
		return nil
	}
	if err != nil {
		return err
	}
	pageDuplicationDocumentsKept.Lock()
	kept := pageDuplicationDocumentsKept.entries[pageDuplicationDocumentsKey(job.ID, item.SourcePageID)] != nil
	pageDuplicationDocumentsKept.Unlock()
	if kept {
		return nil
	}
	size := 0
	if _, err := queryRow(app.DB().NewQuery(`SELECT length([[state]]) FROM {{`+ygoCollaborationStream.states+`}} WHERE [[room]] = {:room}`).
		Bind(dbx.Params{"room": item.SourcePageID}), &size); err != nil || size < ygoDocumentCacheMinBytes {
		return err
	}
	documents, err := readPageDuplicationSource(app, item.SourcePageID)
	if err == nil {
		keepPageDuplicationDocuments(job.ID, item, documents)
	}
	return err
}

// goesOn is the document a window adds to: this one while what it last
// stored stands, else a new one.
func (document *pageDuplicationDocument) goesOn(app core.App, stream ygoStreamTables, room string) (*pageDuplicationDocument, error) {
	if document != nil && document.marked {
		if mark, marked, err := loadYgoStreamMark(app, stream, room); err != nil {
			return nil, err
		} else if marked && mark == document.mark {
			return document, nil
		}
	}
	return newPageDuplicationDocument(crdt.New()), nil
}

// store adds what the document gained since it was last stored to the
// copy's stored one, which is there from its first window on, blocks or none.
func (document *pageDuplicationDocument) store(app core.App, stream ygoStreamTables, room string) error {
	client := document.doc.ClientID()
	if document.doc.StateVector()[client] == document.since.StateVector()[client] {
		return ensureYgoStreamHead(app, stream, room)
	}
	update := crdt.EncodeChangesSinceV1(document.doc, document.since)
	if err := storeYgoChange(app, stream, room, update); err != nil {
		return err
	}
	if stream.head == ygoCollaborationStream.head {
		publishStoredYgoUpdateAfterCommit(app, room, update)
	}
	var err error
	document.since = crdt.MarkChanges(document.doc)
	document.mark, document.marked, err = loadYgoStreamMark(app, stream, room)
	return err
}

// keepPageDuplicationDocuments keeps the documents for the page's next window.
func keepPageDuplicationDocuments(jobID string, item storedPageDuplicationItem, documents *pageDuplicationDocuments) {
	key := pageDuplicationDocumentsKey(jobID, item.SourcePageID)
	pageDuplicationDocumentsKept.Lock()
	defer pageDuplicationDocumentsKept.Unlock()
	if len(pageDuplicationDocumentsKept.entries) >= maxPageDuplicationDocumentsKept {
		for other := range pageDuplicationDocumentsKept.entries {
			delete(pageDuplicationDocumentsKept.entries, other)
			break
		}
	}
	documents.idle = time.AfterFunc(pageDuplicationDocumentsIdle, func() {
		pageDuplicationDocumentsKept.Lock()
		defer pageDuplicationDocumentsKept.Unlock()
		if pageDuplicationDocumentsKept.entries[key] == documents {
			delete(pageDuplicationDocumentsKept.entries, key)
		}
	})
	pageDuplicationDocumentsKept.entries[key] = documents
}
