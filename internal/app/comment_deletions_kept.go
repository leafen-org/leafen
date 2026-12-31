package app

import (
	"slices"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A comment deleted at a screen can be taken back there, as anything else
// done on the page is (⌘Z; comment_restore.go). What it needs for that — the
// comment's own row and what goes with it: its reactions, each person's state
// of its discussion, who wrote an imported one — is kept here, in the
// server's memory alone, for the person who deleted it: no table holds it, so
// no list, search, export, backup or API reads a deleted comment's words, and
// its page's other readers have it gone from the moment it is deleted.
//
// It is kept a day at most, and less when the server stops, a person deletes
// many, or what is kept grows large; the deletion then stays. Its files,
// which nothing else may name by then, wait to be deleted for as long
// (reconcileProductFileReferenceLifecycle).

const (
	keptCommentDeletionsStoreKey = "leafenKeptCommentDeletions"
	keptCommentDeletionFor       = 24 * time.Hour
	// A page's history holds two hundred steps.
	keptCommentDeletionsPerPerson = 200
	keptCommentDeletionsBytes     = 16 << 20
)

// keptCommentTables are the tables whose rows go with a comment and come back
// with it, by comment_id. Its quoted blocks are written again as it is
// (leafen_comment_quote_blocks).
var keptCommentTables = []string{
	commentReactionsTable, "leafen_comment_thread_states", "leafen_imported_comment_authors", "leafen_comments_waiting",
}

// commentDeletionKey names a deletion by who made it and its request.
type commentDeletionKey struct{ actorID, requestID string }

type keptCommentDeletion struct {
	key     commentDeletionKey
	comment storedComment
	row     dbx.NullStringMap
	with    map[string][]dbx.NullStringMap
	files   []string
	at      time.Time
	bytes   int
}

type keptCommentDeletions struct {
	mu sync.Mutex
	// The oldest first.
	kept []keptCommentDeletion
}

func commentDeletionsKept(app core.App) *keptCommentDeletions {
	return app.Store().GetOrSet(keptCommentDeletionsStoreKey, func() any {
		return &keptCommentDeletions{}
	}).(*keptCommentDeletions)
}

// readCommentToKeep reads a comment about to be deleted with what goes with
// it, before the first of it goes.
func readCommentToKeep(app core.App, comment storedComment, key commentDeletionKey) (keptCommentDeletion, error) {
	kept := keptCommentDeletion{key: key, comment: comment, row: dbx.NullStringMap{}, with: map[string][]dbx.NullStringMap{}, at: time.Now()}
	if err := app.DB().NewQuery(`SELECT * FROM {{leafen_comments}} WHERE [[id]]={:id}`).
		Bind(dbx.Params{"id": comment.ID}).One(kept.row); err != nil {
		return keptCommentDeletion{}, err
	}
	kept.bytes = keptRowBytes(kept.row)
	for _, table := range keptCommentTables {
		rows := []dbx.NullStringMap{}
		if err := app.DB().NewQuery(`SELECT * FROM {{` + table + `}} WHERE [[comment_id]]={:id}`).
			Bind(dbx.Params{"id": comment.ID}).All(&rows); err != nil {
			return keptCommentDeletion{}, err
		}
		for _, row := range rows {
			kept.bytes += keptRowBytes(row)
		}
		kept.with[table] = rows
	}
	return kept, app.DB().NewQuery(`
		SELECT [[file_id]] FROM {{leafen_file_references}}
		WHERE [[workspace_id]]={:workspaceId} AND [[page_id]]={:pageId} AND [[owner_kind]]={:ownerKind} AND [[owner_id]]={:id}
	`).Bind(dbx.Params{
		"workspaceId": comment.WorkspaceID, "pageId": comment.PageID, "ownerKind": productFileReferenceOwnerComment, "id": comment.ID,
	}).Column(&kept.files)
}

func keptRowBytes(row dbx.NullStringMap) int {
	bytes := 0
	for name, value := range row {
		bytes += len(name) + len(value.String)
	}
	return bytes
}

// keep holds a deletion, letting go of those past their day, the person's
// oldest past their count, and the oldest of all past the room there is.
func (d *keptCommentDeletions) keep(deletion keptCommentDeletion) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.kept = slices.DeleteFunc(d.kept, func(one keptCommentDeletion) bool {
		return one.key == deletion.key || !one.stands(deletion.at)
	})
	if deletion.bytes > keptCommentDeletionsBytes {
		return
	}
	d.kept = append(d.kept, deletion)
	own, bytes := 0, 0
	for _, one := range d.kept {
		bytes += one.bytes
		if one.key.actorID == deletion.key.actorID {
			own++
		}
	}
	d.kept = slices.DeleteFunc(d.kept, func(one keptCommentDeletion) bool {
		ownPast := one.key.actorID == deletion.key.actorID && own > keptCommentDeletionsPerPerson
		if !ownPast && bytes <= keptCommentDeletionsBytes {
			return false
		}
		bytes -= one.bytes
		if one.key.actorID == deletion.key.actorID {
			own--
		}
		return true
	})
}

func (d keptCommentDeletion) stands(now time.Time) bool {
	return now.Sub(d.at) < keptCommentDeletionFor
}

// of is a deletion as kept; found false once it is not.
func (d *keptCommentDeletions) of(key commentDeletionKey) (keptCommentDeletion, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	now := time.Now()
	for _, one := range d.kept {
		if one.key == key && one.stands(now) {
			return one, true
		}
	}
	return keptCommentDeletion{}, false
}

// letGo forgets a deletion: one not made after all, or taken back.
func (d *keptCommentDeletions) letGo(key commentDeletionKey) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.kept = slices.DeleteFunc(d.kept, func(one keptCommentDeletion) bool { return one.key == key })
}

// filesKeptUntil is when the last deletion kept that named each file goes, in
// milliseconds: until then the file waits with it.
func (d *keptCommentDeletions) filesKeptUntil() map[string]int64 {
	d.mu.Lock()
	defer d.mu.Unlock()
	now, until := time.Now(), map[string]int64{}
	for _, one := range d.kept {
		if !one.stands(now) {
			continue
		}
		for _, fileID := range one.files {
			until[fileID] = max(until[fileID], one.at.Add(keptCommentDeletionFor).UnixMilli())
		}
	}
	return until
}
