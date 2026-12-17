package v3

import (
	"context"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// A file made new in an editor's kind — the New menu's blank file under its
// untitled name — and left as it was made goes when its editor is left, as
// the original's untitled files do: nothing written in it, its name as it was
// given, nothing changed of it since the editor opened it. The editor says so
// as its page goes, with the version it opened; the file goes for good a
// little after — as files.delete takes it, and only while that is still its
// version — unless it is opened again meanwhile: the page read again, or the
// person come back to it.

// untouchedGrace is how long a file left as it was made waits before it goes,
// for a page read again to open it once more.
var untouchedGrace = 15 * time.Second

// untouchedDrops are the files left as they were made, each waiting to go.
type untouchedDrops struct {
	mu      sync.Mutex
	pending map[string]*time.Timer
}

var leftAsMade = &untouchedDrops{pending: map[string]*time.Timer{}}

// cancel keeps a file that was to go: it is opened again.
func (drops *untouchedDrops) cancel(fileID string) {
	drops.mu.Lock()
	defer drops.mu.Unlock()
	if timer := drops.pending[fileID]; timer != nil {
		timer.Stop()
		delete(drops.pending, fileID)
	}
}

// later runs drop once the grace is over, unless the file is opened again first.
func (drops *untouchedDrops) later(fileID string, drop func()) {
	drops.mu.Lock()
	defer drops.mu.Unlock()
	if timer := drops.pending[fileID]; timer != nil {
		timer.Stop()
	}
	var timer *time.Timer
	timer = time.AfterFunc(untouchedGrace, func() {
		drops.mu.Lock()
		mine := drops.pending[fileID] == timer
		if mine {
			delete(drops.pending, fileID)
		}
		drops.mu.Unlock()
		if mine {
			drop()
		}
	})
	drops.pending[fileID] = timer
}

// leftUntouched answers the editor of a file made new as its page goes, the
// file still as it was made: {"version": the version it opened}. Only one who
// may delete the file for good has it go; it goes after the grace.
func (api *API) leftUntouched(response http.ResponseWriter, request *http.Request, person member) {
	var wanted struct {
		Version string `json:"version"`
	}
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	version, err := strconv.ParseInt(wanted.Version, 10, 64)
	if err != nil || version <= 0 {
		writeInvalid(response, "Give version: the file's version as its editor opened it.")
		return
	}
	id := request.PathValue("fileId")
	item, err := api.deletable(request.Context(), person, id)
	if !api.answerRefused(response, id, err) {
		return
	}
	if !asMade(item, version) {
		writeError(response, http.StatusPreconditionFailed, "conditionNotMet", "The file has changed since it was made.")
		return
	}
	leftAsMade.later(id, func() { api.dropUntouched(person, id, version) })
	response.WriteHeader(http.StatusAccepted)
}

// asMade says whether an item is still a file as it was made, at the version
// its editor opened: never changed — not written in, not renamed — and in no
// one's trash.
func asMade(item *file, version int64) bool {
	return !item.isFolder() && !item.isShortcut() && !item.Trashed && item.Version == version && item.Modified == item.Created
}

// dropUntouched deletes for good a file left as it was made, once its grace
// is over: only while it is still so, no editor holds it and no one has
// commented on it.
func (api *API) dropUntouched(person member, id string, version int64) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	db := api.store.DB()
	item, err := api.deletable(ctx, person, id)
	if err != nil || !asMade(item, version) {
		return
	}
	if held, err := api.currentLock(ctx, db, id, ""); err != nil || held != "" {
		return
	}
	var commented bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM comments WHERE file_id = ?)`, id).Scan(&commented); err != nil || commented {
		return
	}
	_ = api.removeTree(ctx, person, item, stillGoing(`SELECT id FROM files WHERE version = ? AND trashed = 0`, id, version))
}
