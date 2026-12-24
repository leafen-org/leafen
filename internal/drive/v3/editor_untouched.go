package v3

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"
)

// A file made new in an editor's kind — the New menu's blank file under its
// untitled name — and left as it was made goes when its editor is closed:
// nothing written in it, nothing done to it since it was made, and open nowhere
// else. Its editor says so as its page goes, with the version the file was made
// at and the name the page opened it by: every opening bears its page's name,
// so one whose answer the page never heard, or which reaches the server after
// the page's word that it goes, is known for the page's own too.
//
// A page that goes isn't always one its person closed: it is read again, it
// waits in the browser's history, the app puts its tab to rest, the server is
// slow to hear of it again. So the file goes a little after, and into the
// trash rather than for good; and opened again by who left it, however much
// later, it is out of the trash by itself, as if it had never gone.

// untouchedGrace is how long a file left as it was made waits before it goes,
// for a page read again to open it once more.
var untouchedGrace = 15 * time.Second

// longestPageName bounds the name a page goes by.
const longestPageName = 100

// untouchedLeaving is a file waiting to go: since when, and the pages that
// left it — more than one where a page was read again and left again.
type untouchedLeaving struct {
	timer *time.Timer
	since time.Time
	pages []string
}

// untouchedDrops are the files left as they were made, each waiting to go.
type untouchedDrops struct {
	mu      sync.Mutex
	pending map[string]*untouchedLeaving
}

var leftAsMade = &untouchedDrops{pending: map[string]*untouchedLeaving{}}

// held keeps a file that was to go, its lock taken again by a page shown
// again. One taken before the page left (asked) keeps nothing.
func (drops *untouchedDrops) held(fileID string, asked time.Time) {
	drops.mu.Lock()
	defer drops.mu.Unlock()
	if leaving := drops.pending[fileID]; leaving != nil && asked.After(leaving.since) {
		leaving.timer.Stop()
		delete(drops.pending, fileID)
	}
}

// opened keeps a file that was to go, opened again by page, and answers the
// pages that had left it. An opening by one of those is one they asked for
// before they went, and keeps nothing.
func (drops *untouchedDrops) opened(fileID, page string) []string {
	drops.mu.Lock()
	defer drops.mu.Unlock()
	leaving := drops.pending[fileID]
	if leaving == nil || slices.Contains(leaving.pages, page) {
		return nil
	}
	leaving.timer.Stop()
	delete(drops.pending, fileID)
	return leaving.pages
}

// later runs drop, given the pages that left the file, once the grace is
// over, unless the file is opened again first.
func (drops *untouchedDrops) later(fileID, page string, drop func(pages []string)) {
	drops.mu.Lock()
	defer drops.mu.Unlock()
	leaving := &untouchedLeaving{since: time.Now(), pages: []string{}}
	if before := drops.pending[fileID]; before != nil {
		before.timer.Stop()
		leaving.pages = before.pages
	}
	if page != "" && !slices.Contains(leaving.pages, page) {
		leaving.pages = append(leaving.pages, page)
	}
	leaving.timer = time.AfterFunc(untouchedGrace, func() {
		drops.mu.Lock()
		mine := drops.pending[fileID] == leaving
		if mine {
			delete(drops.pending, fileID)
		}
		drops.mu.Unlock()
		if mine {
			drop(leaving.pages)
		}
	})
	drops.pending[fileID] = leaving
}

// leftUntouched answers the editor of a file made new as its page goes, the
// file still as it was made: {"version": the version it was made at,
// "page": the name the page opened it by}. Only one who may put the file in
// the trash has it go; it goes after the grace.
func (api *API) leftUntouched(response http.ResponseWriter, request *http.Request, person member) {
	var wanted editorUntouchedWire
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	version, err := strconv.ParseInt(wanted.Version, 10, 64)
	if err != nil || version <= 0 {
		writeInvalid(response, "Give version: the file's version as it was made.")
		return
	}
	if len(wanted.Page) > longestPageName {
		writeInvalid(response, "Give page: the name this page opened the file by, 100 bytes at most.")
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
	leftAsMade.later(id, wanted.Page, func(pages []string) { api.dropUntouched(person, id, version, pages) })
	response.WriteHeader(http.StatusAccepted)
}

// asMade says whether an item is still a file as it was made, at the version
// it was made at: nothing written in it, and neither renamed, moved nor
// shared, each of which raises its version.
func asMade(item *file, version int64) bool {
	return !item.isFolder() && !item.isShortcut() && !item.Trashed && item.Version == version && item.Modified == item.Created
}

// dropUntouched puts a file left as it was made in the trash, once its grace
// is over: only while it is still so and wanted by nothing — it is open
// nowhere but in the pages that left it, and no one commented on it, starred
// it or made a shortcut to it. A lock on it, taken only by one who has it
// open, is then one of those pages', gone before it heard it had it.
func (api *API) dropUntouched(person member, id string, version int64, pages []string) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	tx, err := api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		return
	}
	defer tx.Rollback()
	item, role, err := api.find(ctx, tx, person, id, "reader")
	if err != nil || !asMade(item, version) {
		return
	}
	own, err := json.Marshal(pages)
	if err != nil {
		return
	}
	var wanted bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM comments WHERE file_id = ?1)
		OR EXISTS (SELECT 1 FROM file_user_state WHERE file_id = ?1 AND starred = 1)
		OR EXISTS (SELECT 1 FROM files WHERE shortcut_target_id = ?1)
		OR EXISTS (SELECT 1 FROM editor_tokens WHERE file_id = ?1 AND expires_time >= ?2
			AND page NOT IN (SELECT value FROM json_each(?3)))`, id, Now(), string(own)).Scan(&wanted); err != nil || wanted {
		return
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM editor_locks WHERE file_id = ?`, id); err != nil {
		return
	}
	if err := api.trash(ctx, tx, person, item, role); err != nil {
		return
	}
	if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO files_left_as_made (file_id, user_id, trashed_time)
		SELECT id, ?, trashed_time FROM files WHERE id = ?`, person.UserID, id); err != nil {
		return
	}
	_ = tx.Commit()
}

// wantedAgain keeps a file left as it was made that who left it opens or
// holds again: out of the trash it had gone to by itself, not one it was put
// in since by someone. It says whether it was there.
func (api *API) wantedAgain(ctx context.Context, q querier, person member, item *file, role string) (bool, error) {
	if !item.Trashed {
		return false, nil
	}
	var gone bool
	if err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM files_left_as_made l JOIN files f ON f.id = l.file_id
		WHERE l.file_id = ? AND l.user_id = ? AND f.trashed_time = l.trashed_time)`, item.ID, person.UserID).Scan(&gone); err != nil || !gone {
		return false, err
	}
	if err := api.untrash(ctx, q, person, item, role); err != nil {
		return false, err
	}
	_, err := q.ExecContext(ctx, `DELETE FROM files_left_as_made WHERE file_id = ?`, item.ID)
	return true, err
}

// openedAgain is what page opening a file's editor does for one left as it
// was made: one waiting to go stays, the openings of the pages that left it
// over, and one that went comes back. It answers the item as it is then.
func (api *API) openedAgain(ctx context.Context, person member, item *file, role, page string) (*file, string, error) {
	db := api.store.DB()
	if over := leftAsMade.opened(item.ID, page); len(over) > 0 {
		pages, err := json.Marshal(over)
		if err != nil {
			return item, role, err
		}
		if _, err := db.ExecContext(ctx, `DELETE FROM editor_tokens WHERE file_id = ? AND page IN (SELECT value FROM json_each(?))`, item.ID, string(pages)); err != nil {
			return item, role, err
		}
	}
	if !item.Trashed {
		return item, role, nil
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return item, role, err
	}
	defer tx.Rollback()
	back, err := api.wantedAgain(ctx, tx, person, item, role)
	if err != nil || !back {
		return item, role, err
	}
	if err := tx.Commit(); err != nil {
		return item, role, err
	}
	return api.find(ctx, db, person, item.ID, "reader")
}
