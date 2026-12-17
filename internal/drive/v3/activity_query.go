package v3

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

type activityQuery struct {
	ItemName     string `json:"itemName"`
	AncestorName string `json:"ancestorName"`
	Filter       string `json:"filter"`
	PageSize     int    `json:"pageSize"`
	PageToken    string `json:"pageToken"`
	// Everywhere is Leafen's: everything the person may see — their My
	// Drive, the shared drives they are in and what others share with them —
	// where Google's query asks one item or one folder at a time.
	Everywhere bool `json:"leafenEverywhere"`
}

// stamp is an action where a history is read from: when it was done, its
// number, and the drive's history it was found in.
type stamp struct {
	time  string
	id    int64
	place string
}

// after says whether the stamp comes after another in a history read newest
// first.
func (at stamp) after(other stamp) bool {
	return at.time < other.time || at.time == other.time && at.id < other.id
}

// A page token is where the page ended: the time of the last action read,
// in milliseconds since 1970, and its number.
func (at stamp) token() string {
	when, _ := time.Parse(timeLayout, at.time)
	return strconv.FormatInt(when.UnixMilli(), 10) + "." + strconv.FormatInt(at.id, 10)
}

func stampOf(token string) (stamp, bool) {
	millis, number, found := strings.Cut(token, ".")
	when, err := strconv.ParseInt(millis, 10, 64)
	id, errID := strconv.ParseInt(number, 10, 64)
	return stamp{time: time.UnixMilli(when).UTC().Format(timeLayout), id: id}, found && err == nil && errID == nil
}

// history is what a query reads, newest first: one item's actions; those on
// some items and in them (inside); and whole drives' histories (places). A
// folder's is read through what is in it when that is little, or else
// through its drive's, each action asked whether it was done in the folder.
type history struct {
	item   string
	inside []string
	places []string
	folder string
	// For one item, as Google's: the folders its sharing comes from and
	// since when it has been in them, their sharing's changes told as its own.
	ancestors []string
	entered   string
}

// insideMost is how many items a history is read through themselves: past
// it, their drives' are read and each action asked whether it is one.
const insideMost = 2000

// activityWindow is how many actions are read at a time, and activityMost
// how many one request reads: a page they couldn't fill goes on with its
// nextPageToken, so no request reads a whole server's history.
const (
	activityWindow = 500
	activityMost   = 20000
)

// historyOf is the history a query asks: an item's, a folder's, or with
// neither named My Drive's, Google's default.
func (api *API) historyOf(ctx context.Context, person member, wanted activityQuery, folder string) (history, error) {
	db := api.store.DB()
	if wanted.Everywhere {
		return api.everywhere(ctx, person)
	}
	if wanted.ItemName != "" {
		ancestors, entered, err := inheritedFrom(ctx, db, folder)
		return history{item: folder, ancestors: ancestors, entered: entered}, err
	}
	top, err := topOf(ctx, db, folder)
	if err != nil || top == folder {
		return history{places: []string{folder}}, err
	}
	inside, err := idsOf(ctx, db, `WITH RECURSIVE inside(id) AS (SELECT ?
		UNION SELECT f.id FROM inside JOIN files f ON f.parent_id = inside.id) SELECT id FROM inside LIMIT ?`, folder, insideMost+1)
	if err != nil || len(inside) <= insideMost {
		return history{inside: inside}, err
	}
	return history{places: []string{top}, folder: folder}, nil
}

// inheritedFrom is where an item's sharing comes from above: its folders up
// to the first that keeps its own (limited access), none for an item that
// keeps its own — and since when it has been in them: its last move, or its
// making.
func inheritedFrom(ctx context.Context, q querier, id string) ([]string, string, error) {
	ancestors, err := idsOf(ctx, q, `WITH RECURSIVE up(id, parent, cut, depth) AS (
		SELECT id, parent_id, inherited_permissions_disabled, 0 FROM files WHERE id = ?
		UNION ALL SELECT f.id, f.parent_id, f.inherited_permissions_disabled, up.depth + 1 FROM up JOIN files f ON f.id = up.parent
		WHERE up.cut = 0 AND up.depth < ?)
		SELECT id FROM up WHERE depth > 0`, id, maxDepth)
	if err != nil || len(ancestors) == 0 {
		return nil, "", err
	}
	var entered sql.NullString
	err = q.QueryRowContext(ctx, `SELECT MAX(t) FROM (SELECT created_time AS t FROM files WHERE id = ?
		UNION ALL SELECT time FROM activities WHERE file_id = ? AND action = 'move')`, id, id).Scan(&entered)
	return ancestors, entered.String, err
}

// everywhere is the history of what the person may see: their My Drive's,
// those of the shared drives they are in, and that of others' items they
// see — read through the items, or when they are many through the drives
// they are in.
func (api *API) everywhere(ctx context.Context, person member) (history, error) {
	db := api.store.DB()
	seen, err := api.sightOf(ctx, db, person)
	if err != nil {
		return history{}, err
	}
	past := history{places: append([]string{person.rootFolderID}, seen.drives...)}
	given := listed(append(append([]string{}, seen.items...), seen.folders...))
	if past.inside, err = idsOf(ctx, db, `SELECT value FROM json_each(?) UNION SELECT f.id FROM json_each(?) j JOIN files f ON f.parent_id = j.value LIMIT ?`,
		given, listed(seen.folders), insideMost+1); err != nil || len(past.inside) <= insideMost {
		return past, err
	}
	past.inside = nil
	tops, err := idsOf(ctx, db, `WITH RECURSIVE up(id) AS (SELECT value FROM json_each(?)
		UNION SELECT f.parent_id FROM up JOIN files f ON f.id = up.id WHERE f.parent_id IS NOT NULL)
		SELECT f.id FROM up JOIN files f ON f.id = up.id WHERE f.parent_id IS NULL`, given)
	if err != nil {
		return past, err
	}
	known := map[string]bool{}
	for _, place := range past.places {
		known[place] = true
	}
	for _, place := range tops {
		if !known[place] {
			past.places = append(past.places, place)
		}
	}
	return past, nil
}

// window reads the next actions of a history after a stamp, newest first.
func (past history) window(ctx context.Context, q querier, filter activityFilter, after stamp) ([]stamp, error) {
	bounds, args := "", []any{}
	if filter.from != "" {
		bounds, args = bounds+" AND time >= ?", append(args, filter.from)
	}
	if filter.until != "" {
		bounds, args = bounds+" AND time < ?", append(args, filter.until)
	}
	read := func(place, number, query string, of ...any) ([]stamp, error) {
		within, args := bounds, append(append([]any{}, of...), args...)
		if after.time != "" {
			within, args = within+" AND time <= ? AND (time < ? OR "+number+" < ?)", append(args, after.time, after.time, after.id)
		}
		rows, err := q.QueryContext(ctx, query+within+" ORDER BY time DESC, "+number+" DESC LIMIT "+strconv.Itoa(activityWindow), args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var stamps []stamp
		for rows.Next() {
			at := stamp{place: place}
			if err := rows.Scan(&at.id, &at.time); err != nil {
				return nil, err
			}
			stamps = append(stamps, at)
		}
		return stamps, rows.Err()
	}
	if past.item != "" && len(past.ancestors) > 0 {
		return read("", "id", `SELECT id, time FROM activities WHERE (file_id = ? OR file_id IN (SELECT value FROM json_each(?))
			AND action = 'permissionChange' AND time > ?)`, past.item, listed(past.ancestors), past.entered)
	}
	if past.item != "" {
		return read("", "id", `SELECT id, time FROM activities WHERE file_id = ?`, past.item)
	}
	var all []stamp
	reads := len(past.places)
	for _, place := range past.places {
		stamps, err := read(place, "activity_id", `SELECT activity_id, time FROM activity_places WHERE place_id = ?`, place)
		if err != nil {
			return nil, err
		}
		all = append(all, stamps...)
	}
	if past.inside != nil {
		stamps, err := read("", "id", `WITH inside(id) AS (SELECT value FROM json_each(?)), done(id, time) AS (
			SELECT a.id, a.time FROM inside JOIN activities a ON a.file_id = inside.id
			UNION SELECT a.id, a.time FROM inside JOIN activities a ON a.parent_id = inside.id)
			SELECT id, time FROM done WHERE 1`, listed(past.inside))
		if err != nil {
			return nil, err
		}
		all, reads = append(all, stamps...), reads+1
	}
	if reads > 1 {
		// The newest of each are the newest of all; an action may be in two.
		sort.SliceStable(all, func(i, j int) bool { return all[j].after(all[i]) })
		kept := all[:0]
		for _, at := range all {
			if len(kept) == 0 || kept[len(kept)-1].id != at.id {
				kept = append(kept, at)
			}
		}
		all = kept[:min(len(kept), activityWindow)]
	}
	return all, nil
}

// done is an action as it is answered.
type done struct {
	stamp
	fileID, title, mimeType, action, text string
	actor, parent, parentTitle            sql.NullString
	name, email                           string
}

// actions reads the actions stamped, in their order.
func actions(ctx context.Context, q querier, stamps []stamp) ([]done, error) {
	ids := make([]int64, len(stamps))
	for at, one := range stamps {
		ids[at] = one.id
	}
	listed, _ := json.Marshal(ids)
	rows, err := q.QueryContext(ctx, `SELECT a.actor_id, a.file_id, a.parent_id, a.title, a.mime_type, a.action, a.detail,
		COALESCE(m.display_name, ''), COALESCE(m.email_address, ''), p.name, j.key
		FROM json_each(?) j JOIN activities a ON a.id = j.value LEFT JOIN members m ON m.user_id = a.actor_id
		LEFT JOIN files p ON p.id = a.parent_id ORDER BY j.key`, string(listed))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var all []done
	for rows.Next() {
		var row done
		var at int
		if err := rows.Scan(&row.actor, &row.fileID, &row.parent, &row.title, &row.mimeType, &row.action, &row.text, &row.name, &row.email,
			&row.parentTitle, &at); err != nil {
			return nil, err
		}
		row.stamp = stamps[at]
		all = append(all, row)
	}
	return all, rows.Err()
}

// queryActivity answers activity:query: an item's actions, those on a
// folder and what is in it — My Drive's with no key — or everywhere the
// person may see.
func (api *API) queryActivity(response http.ResponseWriter, request *http.Request, person member) {
	var wanted activityQuery
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	if wanted.ItemName != "" && wanted.AncestorName != "" {
		writeInvalid(response, "Only one of itemName and ancestorName may be set.")
		return
	}
	filter, err := parseActivityFilter(wanted.Filter)
	if err != nil {
		writeInvalid(response, "Invalid filter: "+wanted.Filter)
		return
	}
	var after stamp
	if wanted.PageToken != "" {
		read := false
		if after, read = stampOf(wanted.PageToken); !read {
			writeInvalid(response, "Invalid page token.")
			return
		}
	}
	size := wanted.PageSize
	if size <= 0 || size > 100 {
		size = 50
	}
	scoped := strings.TrimPrefix(wanted.ItemName+wanted.AncestorName, "items/")
	if scoped == "" || scoped == "root" {
		scoped = person.rootFolderID
	}
	ctx := request.Context()
	db := api.store.DB()
	var asked *file
	if !wanted.Everywhere {
		found, _, err := api.find(ctx, db, person, scoped, "reader")
		if !api.answerFind(response, scoped, err) {
			return
		}
		if wanted.ItemName != "" {
			asked = found
		}
	}
	past, err := api.historyOf(ctx, person, wanted, scoped)
	if err != nil {
		writeBackendError(response)
		return
	}
	reader := &activityReader{roles: api.rolesOf(db, person), folder: past.folder, item: asked, inside: map[string]bool{}, names: map[string][2]string{}}
	activities, answer := []any{}, map[string]any{}
	for read := 0; !filter.nothing(); {
		stamps, err := past.window(ctx, db, filter, after)
		if err != nil {
			writeBackendError(response)
			return
		}
		all, err := actions(ctx, db, stamps)
		if err != nil {
			writeBackendError(response)
			return
		}
		full := false
		for _, row := range all {
			if len(activities) == size {
				full = true
				break
			}
			after = row.stamp
			if !filter.takes(row.action) {
				continue
			}
			shown, err := reader.shows(ctx, row)
			if err != nil {
				writeBackendError(response)
				return
			}
			if shown {
				resource, err := reader.resource(ctx, row)
				if err != nil {
					writeBackendError(response)
					return
				}
				if resource != nil {
					activities = append(activities, resource)
				}
			}
		}
		if read += len(stamps); full || len(stamps) == activityWindow && read >= activityMost {
			answer["nextPageToken"] = after.token()
			break
		}
		if len(stamps) < activityWindow {
			break
		}
	}
	answer["activities"] = activities
	writeJSON(response, http.StatusOK, answer)
}
