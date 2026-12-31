package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strconv"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Notion keeps the rows a data source query found under the name its
// next_cursor carries (seen 2026-11-29 on Notion, synthetic databases, at
// 2022-06-28's database query, 2025-09-03 and 2026-03-11). Asked again by the
// same query — the same source, and the filter and sorts as written, whatever
// its page size or version — a cursor of that name goes on through the rows
// that answer found, from the row it names: a row put in the trash since is
// left out, the page filled from the rows after it (so a cursor naming such a
// row goes on after its place); a row whose values changed since keeps its
// place, one the filter now leaves out too; a row made since isn't among them.
// A row that answer didn't find — one made since, another source's row, a
// page — is refused. A name is the query's that first asked by it: another
// query asked with it runs afresh, keeps nothing under it and carries it on;
// a name Notion never gave, or keeps no more, is the query's that asks with
// it. Notion kept a name's rows five minutes at least.
//
// Here a name keeps its rows for its connection a quarter of an hour after
// its last use, within a bound on what all names hold together (the least
// lately used let go first), and a row gone for good since is left out as one
// in the trash is. A server started again keeps none: a cursor of a name it
// had goes on as a name it never gave.

const (
	notionQuerySnapshotLifetime = 15 * time.Minute
	notionQuerySnapshotRows     = 500_000
	notionQuerySnapshotWindow   = 256
)

type notionQuerySnapshot struct {
	server core.App
	query  string
	rows   []string
	// named is the row each cursor of the name named, by its public ID, so
	// one gone for good since is still found in its place.
	named      map[string]string
	incomplete bool
	used       time.Time
}

var notionQuerySnapshots = struct {
	sync.Mutex
	held map[string]*notionQuerySnapshot
	rows int
}{held: map[string]*notionQuerySnapshot{}}

// notionQuerySnapshotStanding is how a cursor's name stands to the query
// asking with it.
type notionQuerySnapshotStanding int

const (
	notionQuerySnapshotUnknown notionQuerySnapshotStanding = iota // no rows kept under it
	notionQuerySnapshotOwn                                        // its rows kept for this query
	notionQuerySnapshotOther                                      // its rows kept for another query
)

// notionQuerySnapshotQuery names what a query asks, as a kept name matches
// it: whose connection, which source, and its filter, sorts, archive
// partition and result type as written.
func notionQuerySnapshotQuery(identity notionOAuthBearerIdentity, dataSourceID string, input notionDataSourceQueryRequest) string {
	resultType := "page"
	if input.ResultType != nil {
		resultType = *input.ResultType
	}
	archived := input.IsArchived != nil && *input.IsArchived
	digest := sha256.New()
	for _, part := range []string{
		identity.WorkspaceID, identity.PrincipalID, notionAsyncConnectionID(identity), strconv.Itoa(identity.GrantGeneration),
		dataSourceID, notionQuerySnapshotTerm(input.Filter), notionQuerySnapshotTerm(input.Sorts),
		strconv.FormatBool(archived), resultType,
	} {
		digest.Write([]byte(part))
		digest.Write([]byte{0})
	}
	return hex.EncodeToString(digest.Sum(nil))
}

// notionQuerySnapshotTerm is a filter or sorts as written, its spacing and
// its keys' order aside.
func notionQuerySnapshotTerm(raw json.RawMessage) string {
	var value any
	if len(raw) == 0 || json.Unmarshal(raw, &value) != nil || value == nil {
		return ""
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return string(raw)
	}
	return string(encoded)
}

// heldNotionQuerySnapshot is how a name stands to a query and, kept for it,
// the rows it holds, whether they stopped short, and the row a cursor of it
// named by row's public ID ("" if none did).
func heldNotionQuerySnapshot(app core.App, name, query, row string) (notionQuerySnapshotStanding, []string, bool, string) {
	if name == "" {
		return notionQuerySnapshotUnknown, nil, false, ""
	}
	now := time.Now()
	notionQuerySnapshots.Lock()
	defer notionQuerySnapshots.Unlock()
	kept, found := notionQuerySnapshots.held[name]
	if !found || kept.server != serverAppOf(app) || now.Sub(kept.used) > notionQuerySnapshotLifetime {
		return notionQuerySnapshotUnknown, nil, false, ""
	}
	if kept.query != query {
		return notionQuerySnapshotOther, nil, false, ""
	}
	kept.used = now
	return notionQuerySnapshotOwn, kept.rows, kept.incomplete, kept.named[row]
}

// keepNotionQuerySnapshot keeps a query's rows under a name.
func keepNotionQuerySnapshot(app core.App, name, query string, rows []string, incomplete bool) {
	now := time.Now()
	notionQuerySnapshots.Lock()
	defer notionQuerySnapshots.Unlock()
	held := notionQuerySnapshots.held
	if earlier, found := held[name]; found {
		notionQuerySnapshots.rows -= len(earlier.rows)
		delete(held, name)
	}
	if len(rows) > notionQuerySnapshotRows {
		return
	}
	for other, kept := range held {
		if now.Sub(kept.used) > notionQuerySnapshotLifetime {
			notionQuerySnapshots.rows -= len(kept.rows)
			delete(held, other)
		}
	}
	for notionQuerySnapshots.rows+len(rows) > notionQuerySnapshotRows && len(held) > 0 {
		oldest := ""
		for other, kept := range held {
			if oldest == "" || kept.used.Before(held[oldest].used) {
				oldest = other
			}
		}
		notionQuerySnapshots.rows -= len(held[oldest].rows)
		delete(held, oldest)
	}
	held[name] = &notionQuerySnapshot{
		server: serverAppOf(app), query: query, rows: rows, named: map[string]string{}, incomplete: incomplete, used: now,
	}
	notionQuerySnapshots.rows += len(rows)
}

// noteNotionQuerySnapshotCursor notes the row a cursor of a kept name names.
func noteNotionQuerySnapshotCursor(app core.App, name, publicID, rowID string) {
	notionQuerySnapshots.Lock()
	defer notionQuerySnapshots.Unlock()
	if kept, found := notionQuerySnapshots.held[name]; found && kept.server == serverAppOf(app) && len(kept.named) <= len(kept.rows) {
		kept.named[publicID] = rowID
	}
}

// notionQuerySnapshotPage is, of the rows a name kept, the page from offset:
// those still in the source, out of the trash, in the archive partition the
// query asks and seen by its reader, up to size, and the row after them ("" if
// none is).
func notionQuerySnapshotPage(
	app core.App, principalID, pageID, dataSourceID, archiveScope string, rows []string, offset, size int,
) ([]string, string, error) {
	hiddenRows, err := databaseQueryHiddenRows(app, principalID, dataSourceID)
	if err != nil {
		return nil, "", err
	}
	hidden, err := json.Marshal(append([]string{}, hiddenRows...))
	if err != nil {
		return nil, "", err
	}
	params := dbx.Params{"pageId": pageID, "dataSourceId": dataSourceID, "hidden": string(hidden)}
	pages, err := databasePartPagesSQL(app, params, "pageId")
	if err != nil {
		return nil, "", err
	}
	page := []string{}
	for start := offset; start < len(rows); start += notionQuerySnapshotWindow {
		window := rows[start:min(start+notionQuerySnapshotWindow, len(rows))]
		ids, err := json.Marshal(window)
		if err != nil {
			return nil, "", err
		}
		params["ids"] = string(ids)
		live := []string{}
		if err := app.DB().NewQuery(`
			SELECT [[row]].[[id]] FROM {{leafen_database_rows}} AS [[row]]
			LEFT JOIN {{leafen_pages}} AS [[row_record]] ON [[row_record]].[[id]] = [[row]].[[id]]
			WHERE [[row]].[[id]] IN (SELECT [[value]] FROM json_each({:ids}))
				AND [[row]].[[page_id]] IN (` + pages + `) AND [[row]].[[data_source_id]] = {:dataSourceId}
				AND ` + databaseRowNotTrashedSQL("[[row]].[[id]]") + databaseRowArchiveScopeSQL(archiveScope, "[[row_record]]") + `
				AND [[row]].[[id]] NOT IN (SELECT [[value]] FROM json_each({:hidden}))
		`).Bind(params).Column(&live); err != nil {
			return nil, "", err
		}
		found := make(map[string]bool, len(live))
		for _, id := range live {
			found[id] = true
		}
		for _, id := range window {
			if !found[id] {
				continue
			}
			if len(page) == size {
				return page, id, nil
			}
			page = append(page, id)
		}
	}
	return page, "", nil
}
