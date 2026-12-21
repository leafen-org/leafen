package v3

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// A file made new in an editor's kind — the New menu's blank file under its
// untitled name — and left as it was made goes when its editor is closed, as
// the original's untitled files do: nothing written in it, nothing done to it
// since it was made, and open nowhere else. Its editor says so as its page
// goes, with the version the file was made at and the page's own openings.
//
// A page that goes isn't always one its person closed: it is read again, it
// waits in the browser's history, the app puts its tab to rest, the server is
// slow to hear of it again. So the file goes a little after, and into the
// trash rather than for good; and opened again by who left it, however much
// later, it is out of the trash by itself, as if it had never gone.

// untouchedGrace is how long a file left as it was made waits before it goes,
// for a page read again to open it once more.
var untouchedGrace = 15 * time.Second

// mostOpenings bounds the openings of its own a page names.
const mostOpenings = 100

// untouchedLeaving is a file waiting to go, with the openings of the page
// that left it (their tickets' hashes).
type untouchedLeaving struct {
	timer    *time.Timer
	openings []string
}

// untouchedDrops are the files left as they were made, each waiting to go.
type untouchedDrops struct {
	mu      sync.Mutex
	pending map[string]*untouchedLeaving
}

var leftAsMade = &untouchedDrops{pending: map[string]*untouchedLeaving{}}

// cancel keeps a file that was to go, held or opened again, and answers the
// openings of the page that had left it.
func (drops *untouchedDrops) cancel(fileID string) []string {
	drops.mu.Lock()
	defer drops.mu.Unlock()
	leaving := drops.pending[fileID]
	if leaving == nil {
		return nil
	}
	leaving.timer.Stop()
	delete(drops.pending, fileID)
	return leaving.openings
}

// later runs drop once the grace is over, unless the file is opened again first.
func (drops *untouchedDrops) later(fileID string, openings []string, drop func()) {
	drops.mu.Lock()
	defer drops.mu.Unlock()
	if leaving := drops.pending[fileID]; leaving != nil {
		leaving.timer.Stop()
	}
	leaving := &untouchedLeaving{openings: openings}
	leaving.timer = time.AfterFunc(untouchedGrace, func() {
		drops.mu.Lock()
		mine := drops.pending[fileID] == leaving
		if mine {
			delete(drops.pending, fileID)
		}
		drops.mu.Unlock()
		if mine {
			drop()
		}
	})
	drops.pending[fileID] = leaving
}

// leftUntouched answers the editor of a file made new as its page goes, the
// file still as it was made: {"version": the version it was made at,
// "openings": the tickets the page opened it with}. Only one who may put the
// file in the trash has it go; it goes after the grace.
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
	if len(wanted.Openings) > mostOpenings {
		writeInvalid(response, "Give openings: the tickets this page opened the file with, 100 at most.")
		return
	}
	openings := make([]string, 0, len(wanted.Openings))
	for _, ticket := range wanted.Openings {
		openings = append(openings, hashToken(ticket))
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
	leftAsMade.later(id, openings, func() { api.dropUntouched(person, id, version, openings) })
	response.WriteHeader(http.StatusAccepted)
}

// asMade says whether an item is still a file as it was made, at the version
// it was made at: nothing written in it, and neither renamed, moved nor
// shared, each of which raises its version.
func asMade(item *file, version int64) bool {
	return !item.isFolder() && !item.isShortcut() && !item.Trashed && item.Version == version && item.Modified == item.Created
}

// dropUntouched puts a file left as it was made in the trash, once its grace
// is over: only while it is still so and wanted by nothing — no editor holds
// it, it is open nowhere but in the page that left it (openings), and no one
// commented on it, starred it or made a shortcut to it.
func (api *API) dropUntouched(person member, id string, version int64, openings []string) {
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
	if held, err := api.currentLock(ctx, tx, id, ""); err != nil || held != "" {
		return
	}
	own, err := json.Marshal(openings)
	if err != nil {
		return
	}
	var wanted bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM comments WHERE file_id = ?1)
		OR EXISTS (SELECT 1 FROM file_user_state WHERE file_id = ?1 AND starred = 1)
		OR EXISTS (SELECT 1 FROM files WHERE shortcut_target_id = ?1)
		OR EXISTS (SELECT 1 FROM editor_tokens WHERE file_id = ?1 AND expires_time >= ?2
			AND token_hash NOT IN (SELECT value FROM json_each(?3)))`, id, Now(), string(own)).Scan(&wanted); err != nil || wanted {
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

// openedAgain is what opening a file's editor does for one left as it was
// made: one waiting to go stays, the openings of the page that left it over,
// and one that went comes back. It answers the item as it is then.
func (api *API) openedAgain(ctx context.Context, person member, item *file, role string) (*file, string, error) {
	db := api.store.DB()
	if over := leftAsMade.cancel(item.ID); len(over) > 0 {
		hashes, err := json.Marshal(over)
		if err != nil {
			return item, role, err
		}
		if _, err := db.ExecContext(ctx, `DELETE FROM editor_tokens WHERE file_id = ? AND token_hash IN (SELECT value FROM json_each(?))`, item.ID, string(hashes)); err != nil {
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
