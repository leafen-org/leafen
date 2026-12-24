package v3

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	"leafen.org/leafen/internal/drive/guarded"
	"leafen.org/leafen/internal/drive/store"
	"leafen.org/leafen/internal/searchengine"
)

// The drive's search: each item's name, description and the text of its
// current version in the shared search engine's index in drive.db, which
// fullText contains asks. The index follows the drive's change log — what
// changed since it last read is read again after the change, beside the
// request, and before a search as far as a moment goes — so no write waits
// for it. Where an item may be seen from is kept with it (entriesOf), so a
// search reads what the person may see, whatever else the server holds; who
// may see what it finds is still the drive's to decide, item by item, as
// every list does.

type searching struct {
	mutex sync.Mutex // one pass over the change log at a time
	index searchengine.Index
	soon  sync.Mutex
	busy  bool
	again bool // a change came while a turn ran: another follows it
	later bool // a turn is to come by itself (indexIn)
}

// splitIndex is the index whose searches read beside its writing.
type splitIndex struct {
	searchengine.Index
	reads searchengine.Index
}

func (index splitIndex) Find(ctx context.Context, query searchengine.Query) ([]searchengine.Hit, error) {
	return index.reads.Find(ctx, query)
}

func (api *API) searchIndex() searchengine.Index {
	api.search.mutex.Lock()
	defer api.search.mutex.Unlock()
	if api.search.index == nil {
		writes, err := searchengine.NewFTS5(api.store.DB().Writes(), store.SearchTable)
		if err != nil {
			return nil
		}
		reads, err := searchengine.NewFTS5(api.store.DB().Reads(), store.SearchTable)
		if err != nil {
			return nil
		}
		api.search.index = splitIndex{Index: writes, reads: reads}
	}
	return api.search.index
}

// Where an item may be seen from, as its entry in the index says it: its
// scope is the shared drive or the folder it is in, and its labels its owner
// and its folder. A person's search asks for what they own, and for what is
// in the shared drives, the folders and the items they see of others'
// (sight). Sharing a folder changes no entry of what it holds — the folder
// is one more the people it was given to see into — so whatever it holds,
// only its own is written again; a move writes the item's own, and one
// across drives that of all it holds, which changes hands.
func ownerLabel(userID string) string  { return "owner:" + userID }
func kindLabel(mimeType string) string { return "type:" + mimeType }
func foundLabel(domain string) string  { return "found:" + domain }
func folderLabel(id string) string     { return "in:" + id }
func driveScope(id string) string      { return "drive:" + id }
func folderScope(id string) string     { return "in:" + id }
func itemScope(id string) string       { return "item:" + id }

// aloneID is the ID of the second entry of an item shared on its own, whose
// scope is the item itself: people given the item and not its folder find
// it there.
const alonePrefix = "alone:"

func aloneID(id string) string { return alonePrefix + id }

// reindexTurn is how many items' entries are written in one write,
// catchUpMost how many changes a turn of the index's own reads, and
// catchUpWait how long a search waits for the index to come up to date: past
// it the search asks the index as it is, and says it is incomplete.
const (
	reindexTurn = 50
	// reindexBytes is the most of the items' words one write holds, but for
	// one item with more by itself: fifty long documents renamed at once were
	// hundreds of megabytes together, held twice.
	reindexBytes = 8 << 20
	catchUpMost  = 5000
	catchUpWait  = 200 * time.Millisecond
)

// catchUpTurn writes the index what changed since it last read the change
// log, and what is to be written again (search_again), a turn's worth or
// until a time, saying whether more is left.
func (api *API) catchUpTurn(ctx context.Context, until time.Time) (bool, error) {
	index := api.searchIndex()
	if index == nil {
		return false, nil
	}
	api.search.mutex.Lock()
	defer api.search.mutex.Unlock()
	db := api.store.DB()
	var turns *pace
	for read := 0; read < catchUpMost; read += reindexTurn {
		if read > 0 {
			if !until.IsZero() && time.Now().After(until) {
				return true, nil
			}
			// The index's own work stands aside for people's; a search's own
			// wait for it doesn't.
			if until.IsZero() {
				if turns == nil {
					turns = newPace(ctx, db, &api.requests, reindexTurn, reindexTurn)
				}
				if err := turns.next(ctx); err != nil {
					return true, err
				}
			}
		}
		var cursor int64
		if err := db.QueryRowContext(ctx, `SELECT cursor FROM search_state WHERE id = 1`).Scan(&cursor); err != nil {
			return false, err
		}
		rows, err := db.QueryContext(ctx, `SELECT change_id, file_id FROM changes WHERE change_type = 'file' AND change_id > ?
			ORDER BY change_id LIMIT ?`, cursor, reindexTurn)
		if err != nil {
			return false, err
		}
		ids, seen, last := []string{}, map[string]bool{}, cursor
		for rows.Next() {
			var id sql.NullString
			if err := rows.Scan(&last, &id); err != nil {
				rows.Close()
				return false, err
			}
			if id.Valid && !seen[id.String] {
				ids, seen[id.String] = append(ids, id.String), true
			}
		}
		rows.Close()
		again := last == cursor
		if again {
			if ids, err = idsOf(ctx, db, `SELECT file_id FROM search_again ORDER BY seq LIMIT ?`, reindexTurn); err != nil {
				return false, err
			}
			if len(ids) == 0 {
				return false, nil
			}
		}
		if err := api.reindexInParts(ctx, index, ids); err != nil {
			return false, err
		}
		if again {
			_, err = db.ExecContext(ctx, `DELETE FROM search_again WHERE file_id IN (SELECT value FROM json_each(?))`, listed(ids))
		} else {
			_, err = db.ExecContext(ctx, `UPDATE search_state SET cursor = ? WHERE id = 1`, last)
		}
		if err != nil {
			return false, err
		}
	}
	return true, nil
}

// reindexInParts writes items as they are now, no more in one write than
// reindexBytes of their words.
func (api *API) reindexInParts(ctx context.Context, index searchengine.Index, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	rows, err := api.store.DB().QueryContext(ctx, `SELECT j.key, COALESCE((SELECT octet_length(t.text) FROM file_texts t WHERE t.file_id = j.value), 0)
		FROM json_each(?) j ORDER BY j.key`, listed(ids))
	if err != nil {
		return err
	}
	parts, held, from := [][]string{}, int64(0), 0
	for rows.Next() {
		var at int
		var size int64
		if err := rows.Scan(&at, &size); err != nil {
			rows.Close()
			return err
		}
		if at > from && held+size > reindexBytes {
			parts, held, from = append(parts, ids[from:at]), 0, at
		}
		held += size
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, part := range append(parts, ids[from:]) {
		if err := api.reindex(ctx, index, part...); err != nil {
			return err
		}
	}
	return nil
}

// reindex writes items as they are now, and lets those go that are gone.
func (api *API) reindex(ctx context.Context, index searchengine.Index, ids ...string) error {
	rows, err := api.store.DB().QueryContext(ctx, `SELECT f.id, f.name, f.description, f.modified_time, f.mime_type, f.parent_id, f.drive_id, f.owner_id,
		COALESCE((SELECT t.text FROM file_texts t WHERE t.file_id = f.id AND t.revision_id = f.head_revision_id), '')
			|| COALESCE((SELECT char(10) || h.text FROM file_hints h WHERE h.file_id = f.id), ''),
		EXISTS (SELECT 1 FROM permissions p WHERE p.file_id = f.id),
		(SELECT json_group_array(p.domain) FROM permissions p WHERE p.file_id = f.id AND p.type = 'domain' AND p.allow_file_discovery = 1),
		EXISTS (SELECT 1 FROM drives d WHERE d.id = f.drive_id AND d.app_id IS NOT NULL)
		FROM json_each(?) j CROSS JOIN files f ON f.id = j.value WHERE f.parent_id IS NOT NULL
		AND NOT EXISTS (SELECT 1 FROM place_files w WHERE w.file_id = f.id AND w.waiting = 1)`, listed(ids))
	if err != nil {
		return err
	}
	var entries []searchengine.Entry
	kept := map[string]bool{}
	for rows.Next() {
		var id, name, description, modified, mimeType, parent, domains string
		var drive, owner, text sql.NullString
		var findable []string
		var shared, app bool
		if err := rows.Scan(&id, &name, &description, &modified, &mimeType, &parent, &drive, &owner, &text, &shared, &domains, &app); err != nil {
			rows.Close()
			return err
		}
		if app {
			// An app's file is found by its name.
			description, text.String = "", ""
		}
		at, _ := time.Parse(timeLayout, modified)
		entry := searchengine.Entry{ID: id, Scope: folderScope(parent), At: at, Name: name, Body: strings.TrimSpace(description + "\n" + text.String),
			Labels: []string{kindLabel(mimeType), folderLabel(parent)}}
		if drive.Valid {
			entry.Scope = driveScope(drive.String)
		} else {
			entry.Labels = append(entry.Labels, ownerLabel(owner.String))
		}
		kept[id] = true
		entries = append(entries, entry)
		if shared {
			entry.ID, entry.Scope, entry.Labels = aloneID(id), itemScope(id), nil
			if err := json.Unmarshal([]byte(domains), &findable); err != nil {
				rows.Close()
				return err
			}
			for _, domain := range findable {
				entry.Labels = append(entry.Labels, foundLabel(domain))
			}
			kept[entry.ID] = true
			entries = append(entries, entry)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	var gone []string
	for _, id := range ids {
		for _, entry := range []string{id, aloneID(id)} {
			if !kept[entry] {
				gone = append(gone, entry)
			}
		}
	}
	if err := index.Remove(ctx, gone...); err != nil {
		return err
	}
	return index.Put(ctx, entries...)
}

// Arrived counts a request of a person or an agent while it runs — the
// API's own, and one outside it such as an editor's through the WOPI host —
// so that a long piece of work stands aside for it (pace). The returned
// function says it has ended.
func (api *API) Arrived() func() {
	api.requests.last.Store(time.Now().UnixNano())
	api.requests.active.Add(1)
	return func() { api.requests.active.Add(-1) }
}

// Changed is told of a request outside the API that may have changed files —
// an editor's save through the WOPI host — so the search index and the
// notices catch up as after the API's own changes.
func (api *API) Changed() {
	api.indexSoon()
}

// indexSoon brings the index up to date beside the request that changed
// something — and the notices to send, and the texts to read — once at a
// time, a failure or a panic in it reaching no one. Work it has left after a
// turn, or a change told while a turn ran, brings the next turn at once,
// until none is left: no later request has to come for it.
func (api *API) indexSoon() {
	api.tellSoon()
	api.tellScreensSoon()
	api.readFilmsSoon()
	api.search.soon.Lock()
	if api.search.busy {
		api.search.again = true
		api.search.soon.Unlock()
		return
	}
	api.search.busy = true
	api.search.soon.Unlock()
	go func() {
		defer func() {
			if guarded.Note("following up the search index", recover()) {
				api.search.soon.Lock()
				api.search.busy = false
				api.search.soon.Unlock()
			}
		}()
		for {
			more := api.followUp()
			api.search.soon.Lock()
			if !more && !api.search.again {
				api.search.busy = false
				api.search.soon.Unlock()
				return
			}
			api.search.again = false
			api.search.soon.Unlock()
		}
	}()
}

// indexIn brings the index up to date after a while, for what a change put
// off, however many changes ask for it meanwhile.
func (api *API) indexIn(after time.Duration) {
	api.search.soon.Lock()
	defer api.search.soon.Unlock()
	if api.search.later {
		return
	}
	api.search.later = true
	time.AfterFunc(after+time.Second, func() {
		api.search.soon.Lock()
		api.search.later = false
		api.search.soon.Unlock()
		api.indexSoon()
	})
}

// followUp is one turn of what follows a change, saying whether work is
// left. Each part has so long for a turn; one its time ran out on isn't done
// and goes on in the next, where one that failed waits for the next change
// or the hour's upkeep.
func (api *API) followUp() bool {
	turn := func(work func(context.Context) (bool, error)) (bool, bool) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		more, err := work(ctx)
		if err != nil {
			return errors.Is(err, context.DeadlineExceeded), false
		}
		return more, true
	}
	notices, _ := turn(api.queueNoticesTurn)
	changes, caughtUp := turn(func(ctx context.Context) (bool, error) { return api.catchUpTurn(ctx, time.Time{}) })
	if !caughtUp {
		return notices || changes
	}
	// The reading keeps its own time, file by file.
	texts, err := api.readTexts(context.Background())
	suggestions, _ := turn(api.readSuggestions)
	// The data protection rules ask what was read.
	protects, _ := turn(api.protectTurn)
	media, _ := turn(api.readMedia)
	return notices || changes || texts && err == nil || suggestions || media || protects || api.protection.raised.Swap(false)
}
