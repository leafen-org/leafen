package app

import (
	"cmp"
	"encoding/base64"
	"encoding/json"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The order every list of sources to link, search or relate to reads
// (readDatabaseContainerPicker): a search's best found first
// (searchTitleScore), then those the list
// asks first (a block's own, its "추천"), then those whose page the reader
// visited, on this device or another, the latest visit first, then the rest
// by their latest change, then by their database and their place in it.
//
// What this browser alone opened leads none of them: a visit leads at once,
// from whichever device the reader made it on, so a person finds the
// database they just looked at again without searching.
//
// Only a page's own database leads for its page's visits: a full-page
// database's, or a wiki's (databaseContainerPickerLedSQL). One held in a
// page's body leads for neither its page visited nor itself opened alone in
// a search.
//
// Unsearched, a list that asks for them (scope.held: "관계형 대상", every
// "기존 데이터 소스 연결하기", a view's "데이터베이스") puts the databases
// held in the bodies of the pages the reader visited first after those it
// asks first, the latest visited page's first, then by their latest change,
// the visits read, as every visit above, from any device (untitled ones no
// search finds lead too). A search leaves them where they are.
//
// A page reads no further than it lists, not every source to sort them all:
// those asked first and those the reader visited are few (a person keeps the
// newest 200 visits a workspace, page_visits.go), and the rest come in the
// order of their latest change from an index (data_source_recent_index_schema.go).
// A cursor names the last source a page went through, and the next page
// starts right after it. A search still reads every source's title, as only
// the keyword rule tells what it finds, but sorts only those it finds and
// reads the views of no more than a page of them.

// The longest cursor a list hands out: two identifiers and a place.
const databaseContainerPickerMaximumCursor = 2048

type databaseContainerPickerKey struct {
	Score  int `json:"s"`
	Later  int `json:"f"`
	Unheld int `json:"i"`
	// For one held (Unheld 0), its page's latest visit.
	Unvisited int    `json:"n"`
	VisitedAt int64  `json:"v"`
	Updated   int64  `json:"u"`
	ID        string `json:"c"`
	Position  string `json:"p"`
	Source    string `json:"d"`
}

func (key databaseContainerPickerKey) compare(other databaseContainerPickerKey) int {
	return cmp.Or(
		cmp.Compare(key.Score, other.Score),
		cmp.Compare(key.Later, other.Later),
		cmp.Compare(key.Unheld, other.Unheld),
		cmp.Compare(key.Unvisited, other.Unvisited),
		cmp.Compare(other.VisitedAt, key.VisitedAt),
		cmp.Compare(other.Updated, key.Updated),
		strings.Compare(key.ID, other.ID),
		strings.Compare(key.Position, other.Position),
		strings.Compare(key.Source, other.Source),
	)
}

func (key databaseContainerPickerKey) cursor() string {
	encoded, _ := json.Marshal(key)
	return base64.RawURLEncoding.EncodeToString(encoded)
}

func readDatabaseContainerPickerCursor(cursor string) (databaseContainerPickerKey, bool) {
	// A cursor handed out before the held ones led carries no "i": it is past them.
	key := databaseContainerPickerKey{Unheld: 1}
	if len(cursor) > databaseContainerPickerMaximumCursor {
		return key, false
	}
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil || json.Unmarshal(raw, &key) != nil || key.Score < 0 ||
		key.Later < 0 || key.Later > 1 || key.Unheld < 0 || key.Unheld > 1 || key.Unvisited < 0 || key.Unvisited > 1 ||
		key.ID == "" || len(key.ID) > maxGraphBlockIdentifierLength || len(key.Source) > maxGraphBlockIdentifierLength {
		return databaseContainerPickerKey{}, false
	}
	return key, true
}

type databaseContainerPickerCandidate struct {
	ID           string `db:"id"`
	PageID       string `db:"page_id"`
	DataSourceID string `db:"data_source_id"`
	ViewID       string `db:"view_id"`
	Title        string `db:"title"`
	Updated      int64  `db:"updated"`
	Position     string `db:"position"`
	// The reader's latest visit to its page, -1 for none or where its page's visits don't lead it.
	VisitedAt int64 `db:"visited_at"`
	// Whether its page's visits lead it (databaseContainerPickerLedSQL).
	Led bool `db:"led"`
	// For one held in the body of a page the reader visited, where a list
	// without a search leads it, that visit; -1 for any other.
	HeldAt int64 `db:"held_at"`
	key    databaseContainerPickerKey
	// Found by its place, not its name (database_container_picker_place.go).
	byPlace bool
	// The name an untitled one was searched by (database_container_picker_untitled.go).
	listedAs string
}

func (candidate *databaseContainerPickerCandidate) place(scope databaseContainerPickerScope, score int) {
	candidate.key = databaseContainerPickerKey{
		Score: score, Later: 1, Unheld: 1, Unvisited: 1, VisitedAt: -1, Updated: candidate.Updated,
		ID: candidate.ID, Position: candidate.Position, Source: candidate.DataSourceID,
	}
	if scope.firstSet[candidate.DataSourceID] {
		candidate.key.Later = 0
	}
	if candidate.HeldAt >= 0 {
		candidate.key.Unheld, candidate.key.Unvisited, candidate.key.VisitedAt = 0, 0, candidate.HeldAt
	} else if candidate.VisitedAt >= 0 {
		candidate.key.Unvisited, candidate.key.VisitedAt = 0, candidate.VisitedAt
	}
}

// databaseContainerPickerScope reads a workspace's sources for one reader.
type databaseContainerPickerScope struct {
	app      core.App
	params   dbx.Params
	first    []any
	firstSet map[string]bool
	// Whether a list without a search leads with the databases held in the
	// bodies of the pages the reader visited (the order above).
	held bool
	// Whether a search finds only the sources whose own name holds every
	// word of it, none by some of its words nor by its place: what is
	// searched is a new database's name, and "ledger77c" is no name of
	// "Le cœur" for its c.
	byName bool
	// The names an untitled source is listed and searched by, in the
	// reader's language (database_container_picker_untitled.go).
	untitled databaseContainerPickerUntitledWords
	// The reader's closer, by whom a database of several is named.
	closer func() searchMentionCloser
}

func newDatabaseContainerPickerScope(app core.App, owner, workspaceID, reader string, first []any, held bool) databaseContainerPickerScope {
	scope := databaseContainerPickerScope{
		app: app, first: first, firstSet: map[string]bool{}, held: held, closer: readerCloser(app, reader),
		params: dbx.Params{"owner": owner, "workspaceId": workspaceID, "reader": reader},
	}
	for _, id := range first {
		scope.firstSet[id.(string)] = true
	}
	for name, value := range inlineDatabaseInParams("first", first) {
		scope.params[name] = value
	}
	return scope
}

// The view a new linked database copies: the database's first of the
// source's own.
const databaseContainerPickerViewSQL = `COALESCE((
		SELECT [[view_membership]].[[view_id]]
		FROM {{leafen_database_container_views}} AS [[view_membership]]
		JOIN {{leafen_database_views}} AS [[view]]
			ON [[view]].[[id]]=[[view_membership]].[[view_id]]
			AND [[view]].[[data_source_id]]=[[membership]].[[data_source_id]]
		WHERE [[view_membership]].[[container_id]]=[[container]].[[id]]
		ORDER BY [[view_membership]].[[position]], [[view_membership]].[[view_id]] LIMIT 1
	), '') AS [[view_id]]`

// A source in the trash is offered by no list of sources to link, relate to
// or start a database from (one sent to the trash from its database's 데이터
// 소스 관리 comes back to them with it): its database in the trash, or it kept in its
// database in the trash where it stands (database_source_trash_in_place.go).
var databaseContainerPickerNotTrashedSQL = `NOT EXISTS (
		SELECT 1 FROM {{leafen_database_container_trash}} AS [[trash]]
		WHERE [[trash]].[[container_id]]=[[container]].[[id]]
	) AND NOT ` + databaseSourceTrashedInPlaceSQL("[[membership]].[[data_source_id]]")

// databaseContainerPickerLedSQL is true for a source database its page's
// visits lead: its page's own, the page a full-page database or a
// wiki whose database it is — not one held in a page's body.
func databaseContainerPickerLedSQL(container string) string {
	return `EXISTS (SELECT 1 FROM {{leafen_pages}} AS [[led_page]] WHERE [[led_page]].[[id]]=` + container + `.[[page_id]]
		AND ([[led_page]].[[kind]]='` + pageKindDatabase + `' OR [[led_page]].[[is_wiki]]=1 AND ` + wikiDatabaseContainerSQL(container) + `))`
}

// databaseContainerPickerVisitSQL joins the reader's visit to the page of
// [[container]] where it leads it.
var databaseContainerPickerVisitSQL = `LEFT JOIN {{leafen_page_visits}} AS [[visit]]
		ON [[visit]].[[owner_id]]={:reader} AND [[visit]].[[page_id]]=[[container]].[[page_id]]
			AND ` + databaseContainerPickerLedSQL("[[container]]")

// databaseContainerPickerRecentSQL reads the workspace's own sources, the
// latest changed first, each in its database, with the reader's visit to the
// database's page where it leads it.
var databaseContainerPickerRecentSQL = `
	FROM {{leafen_data_sources}} AS [[source]] INDEXED BY [[` + dataSourceRecentIndex + `]]
	CROSS JOIN {{leafen_database_container_sources}} AS [[membership]]
	CROSS JOIN {{leafen_database_containers}} AS [[container]]
	` + databaseContainerPickerVisitSQL + `
	WHERE [[source]].[[owner]]={:owner} AND [[source]].[[workspace_id]]={:workspaceId}
		AND [[membership]].[[owner]]=[[source]].[[owner]] AND [[membership]].[[workspace_id]]=[[source]].[[workspace_id]]
		AND [[membership]].[[data_source_id]]=[[source]].[[id]] AND [[membership]].[[source_container_id]]=''
		AND [[container]].[[id]]=[[membership]].[[container_id]] AND [[container]].[[owner]]=[[source]].[[owner]]
		AND [[container]].[[workspace_id]]=[[source]].[[workspace_id]] AND [[container]].[[kind]]='source'
		AND ` + databaseContainerPickerNotTrashedSQL

var databaseContainerPickerColumnsSQL = `[[container]].[[id]], [[container]].[[page_id]],
		[[membership]].[[data_source_id]], [[source]].[[title]], [[source]].[[updated]], [[membership]].[[position]],
		` + databaseContainerPickerLedSQL("[[container]]") + ` AS [[led]]`

// heldVisitSQL joins, for a list that leads with them, the reader's visit
// to the page holding [[container]] in its body, and reads it as held_at.
func (scope databaseContainerPickerScope) heldVisitSQL() (string, string) {
	if !scope.held {
		return "", "-1"
	}
	return `LEFT JOIN {{leafen_page_visits}} AS [[held_visit]]
			ON [[held_visit]].[[owner_id]]={:reader} AND [[held_visit]].[[page_id]]=[[container]].[[page_id]]
				AND NOT ` + databaseContainerPickerLedSQL("[[container]]"), `COALESCE([[held_visit]].[[visited_at]], -1)`
}

// list reads, after `after`, up to `want` sources in the order without a
// search: those asked first, those held in the pages the reader visited
// (where the list leads with them) and those the reader visited, then the
// rest from the index, from where the cursor left off.
func (scope databaseContainerPickerScope) list(after *databaseContainerPickerKey, want int) ([]databaseContainerPickerCandidate, error) {
	found := []databaseContainerPickerCandidate{}
	if after == nil || after.Later == 0 || after.Unheld == 0 || after.Unvisited == 0 {
		firstSQL := ""
		if len(scope.first) > 0 {
			firstSQL = `SELECT [[asked]].[[container_id]] AS [[id]] FROM {{leafen_database_container_sources}} AS [[asked]]
				WHERE [[asked]].[[owner]]={:owner} AND [[asked]].[[workspace_id]]={:workspaceId}
					AND [[asked]].[[data_source_id]] IN (` + inlineDatabaseInList("first", scope.first) + `)
				UNION `
		}
		// Each of these databases is read once, from their few ids: joined in
		// the planner's own order it looked every one of them up again for
		// each source of them.
		// Those a page the reader visited holds lead too where the list
		// leads with them, not only its own.
		visitedLed := ` AND ` + databaseContainerPickerLedSQL("[[visited]]")
		if scope.held {
			visitedLed = ""
		}
		heldJoin, heldAt := scope.heldVisitSQL()
		lead := []databaseContainerPickerCandidate{}
		if err := scope.app.DB().NewQuery(`
			SELECT ` + databaseContainerPickerColumnsSQL + `,
				COALESCE([[visit]].[[visited_at]], -1) AS [[visited_at]], ` + heldAt + ` AS [[held_at]], ` + databaseContainerPickerViewSQL + `
			FROM (` + firstSQL + `
				SELECT [[visited]].[[id]] FROM {{leafen_page_visits}} AS [[opened]]
				JOIN {{leafen_database_containers}} AS [[visited]]
					ON [[visited]].[[page_id]]=[[opened]].[[page_id]] AND [[visited]].[[kind]]='source'` + visitedLed + `
				WHERE [[opened]].[[owner_id]]={:reader}
			) AS [[lead]]
			CROSS JOIN {{leafen_database_containers}} AS [[container]]
			CROSS JOIN {{leafen_database_container_sources}} AS [[membership]]
			CROSS JOIN {{leafen_data_sources}} AS [[source]]
			` + databaseContainerPickerVisitSQL + `
			` + heldJoin + `
			WHERE [[container]].[[id]]=[[lead]].[[id]]
				AND [[container]].[[owner]]={:owner} AND [[container]].[[workspace_id]]={:workspaceId}
				AND [[container]].[[kind]]='source'
				AND [[membership]].[[container_id]]=[[container]].[[id]] AND [[membership]].[[source_container_id]]=''
				AND [[source]].[[id]]=[[membership]].[[data_source_id]]
				AND [[source]].[[owner]]=[[container]].[[owner]]
				AND [[source]].[[workspace_id]]=[[container]].[[workspace_id]]
				AND ` + databaseContainerPickerNotTrashedSQL + `
				AND NOT ` + databaseViewBlockSQL("[[container]]") + `
		`).Bind(scope.params).All(&lead); err != nil {
			return nil, err
		}
		for _, candidate := range lead {
			candidate.place(scope, 0)
			if (candidate.key.Later == 0 || candidate.key.Unheld == 0 || candidate.key.Unvisited == 0) &&
				(after == nil || candidate.key.compare(*after) > 0) {
				found = append(found, candidate)
			}
		}
		slices.SortFunc(found, func(left, right databaseContainerPickerCandidate) int { return left.key.compare(right.key) })
		if len(found) >= want {
			return found[:want], nil
		}
		after = nil
	}
	params := dbx.Params{"limit": want - len(found)}
	for name, value := range scope.params {
		params[name] = value
	}
	window := ""
	if after != nil {
		window = `AND [[source]].[[updated]]<={:updated} AND ([[source]].[[updated]]<{:updated} OR
			([[container]].[[id]], [[membership]].[[position]], [[membership]].[[data_source_id]]) > ({:id}, {:position}, {:source}))`
		params["updated"], params["id"], params["position"], params["source"] = after.Updated, after.ID, after.Position, after.Source
	}
	asked := ""
	if len(scope.first) > 0 {
		asked = `AND [[membership]].[[data_source_id]] NOT IN (` + inlineDatabaseInList("first", scope.first) + `)`
	}
	if scope.held {
		asked += ` AND NOT EXISTS (SELECT 1 FROM {{leafen_page_visits}} AS [[held_visit]]
			WHERE [[held_visit]].[[owner_id]]={:reader} AND [[held_visit]].[[page_id]]=[[container]].[[page_id]])`
	}
	rest := []databaseContainerPickerCandidate{}
	if err := scope.app.DB().NewQuery(`
		SELECT ` + databaseContainerPickerColumnsSQL + `, -1 AS [[visited_at]], -1 AS [[held_at]], ` + databaseContainerPickerViewSQL + `
		` + databaseContainerPickerRecentSQL + `
			AND [[visit]].[[page_id]] IS NULL ` + asked + `
			AND NOT ` + databaseViewBlockSQL("[[container]]") + `
			` + window + `
		ORDER BY [[source]].[[updated]] DESC, [[container]].[[id]], [[membership]].[[position]], [[membership]].[[data_source_id]]
		LIMIT {:limit}
	`).Bind(params).All(&rest); err != nil {
		return nil, err
	}
	for _, candidate := range rest {
		candidate.place(scope, 0)
		found = append(found, candidate)
	}
	return found, nil
}

// search reads every source's title — an untitled one's the name it is
// listed by (database_container_picker_untitled.go) — and keeps, after
// `after`, up to `want` of those a search's keywords find, by the one rule
// every search judges a title by (workspace_search_keywords.go): those holding every word first,
// then those holding some (a list of sources to link finds "W411 …" by
// "w409원천"), ranked as every search ranks titles;
// after them, those found by their place (database_container_picker_place.go);
// by name alone, the first of these alone (byName).
func (scope databaseContainerPickerScope) search(query string, after *databaseContainerPickerKey, want int) ([]databaseContainerPickerCandidate, error) {
	read := []databaseContainerPickerCandidate{}
	if err := scope.app.DB().NewQuery(`
		SELECT ` + databaseContainerPickerColumnsSQL + `, COALESCE([[visit]].[[visited_at]], -1) AS [[visited_at]], -1 AS [[held_at]]
		` + databaseContainerPickerRecentSQL + `
	`).Bind(scope.params).All(&read); err != nil {
		return nil, err
	}
	// By the names the reader reads: none is found by the words of a mention closed to them.
	names := newListedNames()
	for index := range read {
		names.source(read[index].DataSourceID, &read[index].Title)
	}
	names.asRead(scope.app, scope.params["reader"].(string))
	places, err := scope.places()
	if err != nil {
		return nil, err
	}
	untitled, err := scope.untitledShownNames(read)
	if err != nil {
		return nil, err
	}
	folded := foldSearchText(query)
	keywords := readWorkspaceSearchKeywords(folded)
	kept := []databaseContainerPickerCandidate{}
	for _, candidate := range read {
		// An untitled one by the name it is listed by.
		title := candidate.Title
		if name, ok := untitled[candidate.ID]; ok && strings.TrimSpace(title) == "" {
			title, candidate.listedAs = name, name
		}
		all, some := keywords.match(title)
		if scope.byName && !all {
			continue
		}
		score := searchTitleScore(folded, foldSearchText(title), all)
		if !some {
			if score, some = databaseContainerPickerPlaceMatch(keywords, title,
				databaseContainerPickerPlaceTitles(places, candidate.PageID)); !some {
				continue
			}
			candidate.byPlace = true
		}
		candidate.place(scope, score)
		if after == nil || candidate.key.compare(*after) > 0 {
			kept = append(kept, candidate)
		}
	}
	slices.SortFunc(kept, func(left, right databaseContainerPickerCandidate) int { return left.key.compare(right.key) })
	return scope.shown(kept, want)
}

// shown keeps, in order, up to `want` of the found sources that are no view
// block (database_view_block.go), each with its view to copy.
func (scope databaseContainerPickerScope) shown(found []databaseContainerPickerCandidate, want int) ([]databaseContainerPickerCandidate, error) {
	kept := []databaseContainerPickerCandidate{}
	for len(found) > 0 && len(kept) < want {
		batch := found[:min(len(found), want-len(kept))]
		found = found[len(batch):]
		ids := []any{}
		for _, candidate := range batch {
			ids = append(ids, candidate.ID)
		}
		views := []struct {
			ID           string `db:"id"`
			DataSourceID string `db:"data_source_id"`
			ViewID       string `db:"view_id"`
		}{}
		if err := scope.app.DB().NewQuery(`
			SELECT [[container]].[[id]], [[membership]].[[data_source_id]], ` + databaseContainerPickerViewSQL + `
			FROM {{leafen_database_containers}} AS [[container]]
			CROSS JOIN {{leafen_database_container_sources}} AS [[membership]]
			WHERE [[container]].[[id]] IN (` + inlineDatabaseInList("container", ids) + `)
				AND [[membership]].[[container_id]]=[[container]].[[id]]
				AND NOT ` + databaseViewBlockSQL("[[container]]") + `
		`).Bind(inlineDatabaseInParams("container", ids)).All(&views); err != nil {
			return nil, err
		}
		viewOf := map[[2]string]string{}
		for _, view := range views {
			viewOf[[2]string{view.ID, view.DataSourceID}] = view.ViewID
		}
		for _, candidate := range batch {
			if view, ok := viewOf[[2]string{candidate.ID, candidate.DataSourceID}]; ok {
				candidate.ViewID = view
				kept = append(kept, candidate)
			}
		}
	}
	return kept, nil
}
