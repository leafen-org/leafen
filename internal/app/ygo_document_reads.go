package app

import (
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// What only reads a page's document — search making a page's entry, a
// preview, an agent's answer — reads the one kept in memory where it is, with
// any others reading it, and a change of the page waits until they are done
// to take it. Taken out to be read, a long page's document was gone for a
// change made meanwhile, which read the whole page again from storage: a
// second copy of it beside the reader's while the change held the one write
// connection, and one more for the next reading, as the document given back
// was no longer the stored one (2026-12-21: a minute of one person's writing
// on a page of 10,000 lines had search and the page's changes read its
// documents whole five to nine times, on a server of 512 MiB).
//
// A reader that finds none kept reads it from storage and leaves it for the
// readings and the changes after, which wait for it the same way rather than
// read a copy each. It holds the document only while it reads it: what it
// makes of the words comes after.

// ygoDocumentReadWait is how long a change waits for the readers of its
// page's document, past which it reads the page itself.
const ygoDocumentReadWait = 5 * time.Second

// ygoDocumentReads is a room's document being read, or read from storage to
// be: how many read it, and the end of the last of them.
type ygoDocumentReads struct {
	count int
	done  chan struct{}
}

// reading counts one reader of the room's document until done is called.
func (cache *ygoDocumentCache) reading(room string) (done func()) {
	cache.mu.Lock()
	defer cache.mu.Unlock()
	reads := cache.reads[room]
	if reads == nil {
		reads = &ygoDocumentReads{done: make(chan struct{})}
		cache.reads[room] = reads
	}
	reads.count++
	ended := false
	return func() {
		cache.mu.Lock()
		defer cache.mu.Unlock()
		if ended {
			return
		}
		ended = true
		if reads.count--; reads.count == 0 {
			if cache.reads[room] == reads {
				delete(cache.reads, room)
			}
			close(reads.done)
		}
	}
}

// awaitReads waits until no one reads the room's document; the caller holds
// the cache, which it lets go of to wait. It gives up on a reader that keeps
// the document too long, or was stopped by a defect with it: the document is
// that reader's alone from then on, and no later change waits for it.
func (cache *ygoDocumentCache) awaitReads(room string) {
	reads := cache.reads[room]
	if reads == nil {
		return
	}
	timer := time.NewTimer(ygoDocumentReadWait)
	defer timer.Stop()
	for ; reads != nil; reads = cache.reads[room] {
		cache.mu.Unlock()
		late := false
		select {
		case <-reads.done:
		case <-timer.C:
			late = true
		}
		cache.mu.Lock()
		if late {
			cache.remove(room)
			delete(cache.reads, room)
			return
		}
	}
}

// awaitYgoDocumentReaders waits for those reading a page's documents before
// a change of it begins, so that it waits without the one write connection;
// one that begins to read after, the change waits for as it takes the document.
func awaitYgoDocumentReaders(room string) {
	for _, cache := range []*ygoDocumentCache{ygoStructuralDocuments, ygoTextDocuments} {
		cache.mu.Lock()
		cache.awaitReads(room)
		cache.mu.Unlock()
	}
}

// loading has one reader read the room's document from storage while the
// others wait for it and then read the one it keeps: two reading a long
// page at once, as its search entry and its reminders do when a server
// starts, held two copies of it (2026-12-22: a page of 33 million characters
// took a server of 512 MiB past its memory as it started). first is false
// for one that waited; done ends a first reader's reading from storage.
func (cache *ygoDocumentCache) loading(room string) (first bool, done func()) {
	cache.mu.Lock()
	if wait := cache.loads[room]; wait != nil {
		cache.mu.Unlock()
		<-wait
		return false, func() {}
	}
	wait := make(chan struct{})
	cache.loads[room] = wait
	cache.mu.Unlock()
	return true, func() {
		cache.mu.Lock()
		if cache.loads[room] == wait {
			delete(cache.loads, room)
		}
		cache.mu.Unlock()
		close(wait)
	}
}

// look is the room's document kept for the stored one with the mark, for
// one who has said it reads it.
func (cache *ygoDocumentCache) look(room string, mark int64) *crdt.Doc {
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if entry := cache.entries[room]; entry != nil && entry.mark == mark {
		return entry.doc
	}
	return nil
}

// borrowYgoStreamDocument lends a page's stored document for reading only:
// the one kept in memory, else one read now, kept for the next reading and
// the next change when no change came while it was read. Until done is called
// a change of the page waits for it (ygo_document_reads.go), so it is called
// as soon as the document is read, and nothing is written before.
func borrowYgoStreamDocument(app core.App, stream ygoStreamTables, room string) (*crdt.Doc, bool, func(), error) {
	cache := ygoDocumentCacheFor(stream)
	mark, marked, err := loadYgoStreamMark(app, stream, room)
	if err != nil {
		return nil, false, nil, err
	}
	if !marked {
		doc, _, found, err := loadYgoStreamDoc(app, stream, room)
		return doc, found, func() {}, err
	}
	done, lent := cache.reading(room), false
	defer func() {
		if !lent {
			done()
		}
	}()
	if doc := cache.look(room, mark); doc != nil {
		lent = true
		return doc, true, done, nil
	}
	// One reading it from storage already, its document is read when kept.
	first, loaded := cache.loading(room)
	defer loaded()
	if !first {
		if doc := cache.look(room, mark); doc != nil {
			lent = true
			return doc, true, done, nil
		}
	}
	doc, state, found, err := loadYgoStreamDoc(app, stream, room)
	if err != nil || !found {
		return doc, found, func() {}, err
	}
	after, markedAfter, err := loadYgoStreamMark(app, stream, room)
	if err != nil || !markedAfter || after != mark || len(state) < ygoDocumentCacheMinBytes { // dropped read: unread, the document isn't kept for reuse; it was read whole above
		return doc, true, func() {}, nil
	}
	cache.put(room, mark, doc, len(state))
	lent = true
	return doc, true, done, nil
}
