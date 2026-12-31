package app

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"hash/fnv"
	"slices"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
)

// What a link gave is given on for a while, and is being given, only while no
// less of it may be had (bringin.Standing.Reach). The workspace's counts tell
// that something changed somewhere in it (pages_bring_in_stands.go), and where
// people work that is all the time: a link cut off at each would never be done
// giving. So once they moved, what goes is looked over again, by what decides it
// as it is packed (pages_bring_in_gather.go) — its pages, items, databases,
// templates, files and what each property shows — and the reach changes when
// something that went doesn't any more. What was added since leaves it as it is.
//
// It is a word of its own each time, and never one made of what goes: what was
// added after it and closed again leaves what goes as it was before, and a file
// made in between, which has it, goes by the same reach. What went last is
// remembered while the server runs. Started again, or forgotten, no file is
// known to have no more than goes now: each link's is made once more, and is
// the same one where nothing was closed.

const (
	// takenReachAgain is how long what goes is taken to be as it was with no
	// count moved: someone's time in a group ends by the clock alone.
	takenReachAgain = 30 * time.Second
	// takenReachesMost is the most IDs remembered, of eight bytes each.
	takenReachesMost = 2 << 20
)

// takenPlaceStages are those of a reading's stages that say what there is:
// the pages, the databases with their properties and templates. The items are
// read by themselves (eachItemPlace).
var takenPlaceStages = []string{"01", "03", "05", "08", "09"}

// takenReached is what went of something someone shares when it was last asked.
type takenReached struct {
	sync.Mutex
	counts string
	at     time.Time
	// alike is what has to be the same, and going what may only grow.
	alike string
	going []uint64
	reach string
}

type takenReaches struct {
	sync.Mutex
	of map[string]*takenReached
}

var takenReachesKept = takenReaches{of: map[string]*takenReached{}}

// takenReachPlaces is how many are looked over at once.
var takenReachPlaces = make(chan struct{}, takenPagesAtOnce)

// reached is what is remembered of something, a new one where nothing is.
func (reaches *takenReaches) reached(by account.Identity, thing bringin.Thing) *takenReached {
	reaches.Lock()
	defer reaches.Unlock()
	key, held := by.UserID+"\x00"+thing.Kind+"\x00"+thing.ID, 0
	for _, one := range reaches.of {
		// One being looked over is counted the next time.
		if one.TryLock() {
			held += len(one.going)
			one.Unlock()
		}
	}
	if held > takenReachesMost {
		clear(reaches.of)
	}
	if reaches.of[key] == nil {
		reaches.of[key] = &takenReached{}
	}
	return reaches.of[key]
}

// takenReachOf is the reach of what someone shares under the counts read a
// moment ago: what goes is read after them, so it is never older.
func takenReachOf(ctx context.Context, server core.App, by account.Identity, thing bringin.Thing, counts string) (string, error) {
	reached := takenReachesKept.reached(by, thing)
	reached.Lock()
	defer reached.Unlock()
	if reached.counts == counts && time.Since(reached.at) < takenReachAgain {
		return reached.reach, nil
	}
	select {
	case takenReachPlaces <- struct{}{}:
		defer func() { <-takenReachPlaces }()
	case <-ctx.Done():
		return "", ctx.Err()
	}
	at, going := time.Now(), &takenGoing{}
	workspaceID, scope, err := takenPagesScope(server, thing)
	if err == nil {
		err = inTakenPagesMoment(ctx, server, func(app core.App) error {
			taken := newTakenPages(ctx, server, app, by, workspaceID, scope)
			if err := taken.allowed(by.UserID); err != nil {
				return err
			}
			return taken.going(going)
		})
	}
	if err != nil {
		return "", err
	}
	slices.Sort(going.ids)
	going.ids = slices.Compact(going.ids)
	if reached.reach == "" || reached.alike != going.alike || !holdsAll(going.ids, reached.going) {
		reached.reach = rand.Text()
	}
	reached.counts, reached.at, reached.alike, reached.going = counts, at, going.alike, going.ids
	return reached.reach, nil
}

// went has what was just packed remembered as what went. It was packed a while
// after the reach it is given by was asked, and may hold what was added in
// between: closed again before the reach is asked once more, that would be in
// neither of the two that are compared, and the file that has it would go on
// being given.
func (reaches *takenReaches) went(by account.Identity, thing bringin.Thing, packed *takenGoing) {
	reached := reaches.reached(by, thing)
	reached.Lock()
	defer reached.Unlock()
	slices.Sort(packed.ids)
	packed.ids = slices.Compact(packed.ids)
	if reached.reach == "" || holdsAll(reached.going, packed.ids) {
		return
	}
	reached.going = append(reached.going, packed.ids...)
	slices.Sort(reached.going)
	reached.going, reached.counts = slices.Compact(reached.going), ""
}

// holdsAll is whether a sorted list holds all of another.
func holdsAll(list, of []uint64) bool {
	at := 0
	for _, one := range of {
		for at < len(list) && list[at] < one {
			at++
		}
		if at == len(list) || list[at] != one {
			return false
		}
	}
	return true
}

// takenGoing is what goes, each by a number of its own.
type takenGoing struct {
	ids   []uint64
	alike string
}

func (going *takenGoing) add(parts ...string) {
	sum := fnv.New64a()
	for _, part := range parts {
		_, _ = sum.Write([]byte(part))
		_, _ = sum.Write([]byte{0})
	}
	going.ids = append(going.ids, sum.Sum64())
}

// going is what goes as its sharer reads it and, of a page on the web, as its
// visitor does too: a link may give either.
func (taken *takenPages) going(into *takenGoing) error {
	if err := taken.readsAs(taken.job.Owner, false); err != nil {
		return err
	}
	if err := taken.walk(); err != nil {
		return err
	}
	type window struct {
		kind  string
		lines []takenLine
	}
	windows := []window{}
	if err := taken.eachPlace(func(kind string, lines []takenLine) error {
		windows = append(windows, window{kind, lines})
		return nil
	}); err != nil {
		return err
	}
	read := func(give func(string, []takenLine) error) error {
		for _, one := range windows {
			if err := give(one.kind, one.lines); err != nil {
				return err
			}
		}
		return nil
	}
	if err := taken.goingAsRead(read, into); err != nil {
		return err
	}
	_, shown, err := taken.siteShown()
	if err != nil || !shown {
		return err
	}
	if err := taken.readsAs(taken.job.Owner, true); err != nil {
		return err
	}
	return taken.goingAsRead(read, into)
}

// goingAsRead adds what goes as it is read now.
func (taken *takenPages) goingAsRead(read func(func(string, []takenLine) error) error, into *takenGoing) error {
	held, err := taken.gather(read)
	if err != nil {
		return err
	}
	return taken.goingOf(held, into)
}

// goingOf is what goes of what was gathered.
func (taken *takenPages) goingOf(held *takenHeld, into *takenGoing) error {
	as := taken.site.SourcePublicLinkID
	for kind, ids := range map[string]map[string]bool{"page": held.pages, "row": held.rows, "template": held.templates, "source": held.sources, "database": held.databases, "teamspace": held.teamspaces} {
		for id := range ids {
			into.add(as, kind, id)
		}
	}
	for id, source := range held.of {
		if !held.sources[source] || held.links.leftOut[source][id] {
			continue
		}
		into.add(as, "property", id)
		shown, err := taken.access.settings.values.property(id)
		if err != nil {
			return err
		}
		if shown.Values {
			into.add(as, "values", id)
		}
	}
	return taken.goingFiles(held, as, into)
}

// goingFiles adds the files of what goes that are there. Where who sees a
// property's values goes by the people of each item, any change may close one.
func (taken *takenPages) goingFiles(held *takenHeld, as string, into *takenGoing) error {
	files := []struct {
		PageID  string `db:"page_id"`
		OwnerID string `db:"owner_id"`
		FileID  string `db:"file_id"`
	}{}
	if err := taken.app.DB().NewQuery(`SELECT [[named]].[[page_id]], [[named]].[[owner_id]], [[named]].[[file_id]] FROM {{leafen_file_references}} AS [[named]]
		WHERE [[named]].[[workspace_id]] = {:workspace} AND EXISTS (SELECT 1 FROM {{leafen_files}} WHERE [[id]] = [[named]].[[file_id]])`).
		Bind(dbx.Params{"workspace": taken.workspaceID()}).All(&files); err != nil {
		return err
	}
	for _, file := range files {
		if held.hosts(file.PageID) || held.hosts(file.OwnerID) {
			into.add(as, "file", file.FileID)
		}
	}
	varies := []string{}
	if err := queryColumn(taken.app.DB().NewQuery(`SELECT DISTINCT [[data_source_id]] FROM {{leafen_database_property_access_exceptions}}
		WHERE [[workspace_id]] = {:workspace} AND [[principal_type]] = 'person_property'`).
		Bind(dbx.Params{"workspace": taken.workspaceID()}), &varies); err != nil {
		return err
	}
	if !slices.ContainsFunc(varies, func(source string) bool { return held.sources[source] }) {
		return nil
	}
	return taken.app.DB().NewQuery(`SELECT CAST([[revision]] AS TEXT) FROM {{leafen_workspace_content_revisions}} WHERE [[workspace_id]] = {:workspace}`).
		Bind(dbx.Params{"workspace": taken.workspaceID()}).Row(&into.alike)
}

// eachPlace is eachAhead for what there is alone, not what is in it.
func (taken *takenPages) eachPlace(give func(kind string, lines []takenLine) error) error {
	type load func(cursor string) ([]storedWorkspaceExportInventoryItem, error)
	stages := []load{}
	if taken.payload.Scope.Kind == workspaceExportScopeWorkspace {
		filter := newWorkspaceExportPageFilter(taken.job, taken.payload)
		for _, stage := range workspaceExportInventoryStages {
			if slices.Contains(takenPlaceStages, stage.prefix) {
				stages = append(stages, func(cursor string) ([]storedWorkspaceExportInventoryItem, error) {
					return stage.load(taken.app, taken.scope.Workspace, filter, cursor, takenWindow)
				})
			}
		}
	} else {
		for _, stage := range workspaceExportScopedInventoryStages {
			if slices.Contains(takenPlaceStages, stage.prefix) {
				stages = append(stages, func(cursor string) ([]storedWorkspaceExportInventoryItem, error) {
					return stage.load(taken.app, taken.scope.Workspace, taken.job, taken.payload, cursor, takenWindow)
				})
			}
		}
	}
	sources := [][2]string{}
	for _, stage := range stages {
		if err := taken.eachWindow(func(kind string, lines []takenLine) error {
			if kind == workspaceExportItemDataSource {
				for _, line := range lines {
					sources = append(sources, [2]string{line.ID, line.PageID})
				}
			}
			return give(kind, lines)
		}, func(cursor string) ([]storedWorkspaceExportInventoryItem, bool, error) {
			items, err := stage(cursor)
			return items, len(items) < takenWindow, err
		}); err != nil {
			return err
		}
	}
	return taken.eachItemPlace(sources, give)
}

// eachItemPlace gives the items of databases, as an export finds them
// (loadWorkspaceExportRowWindow) and without what is in them.
func (taken *takenPages) eachItemPlace(sources [][2]string, give func(kind string, lines []takenLine) error) error {
	encoded, err := json.Marshal(sources)
	if err != nil {
		return err
	}
	rows := []struct {
		ID           string `db:"id"`
		DataSourceID string `db:"data_source_id"`
		Trashed      bool   `db:"trashed"`
	}{}
	if err := taken.app.DB().NewQuery(`
		SELECT [[row]].[[id]], [[row]].[[data_source_id]], EXISTS (SELECT 1 FROM {{leafen_database_row_trash}} WHERE [[row_id]] = [[row]].[[id]]) AS [[trashed]]
		FROM json_each({:sources}) AS [[source]] CROSS JOIN {{leafen_database_rows}} AS [[row]]
		WHERE [[row]].[[owner]] = {:owner} AND [[row]].[[workspace_id]] = {:workspace}
			AND [[row]].[[page_id]] = json_extract([[source]].[[value]], '$[1]') AND [[row]].[[data_source_id]] = json_extract([[source]].[[value]], '$[0]')
			AND ` + pageWithoutOwnDeletionFenceSQL("[[row]].[[id]]")).
		Bind(dbx.Params{"sources": string(encoded), "owner": taken.scope.Workspace.OwnerID, "workspace": taken.workspaceID()}).All(&rows); err != nil {
		return err
	}
	for window := range slices.Chunk(rows, takenWindow) {
		lines := make([]takenLine, 0, len(window))
		for _, row := range window {
			lines = append(lines, takenLine{ID: row.ID, DataSourceID: row.DataSourceID, InTrash: row.Trashed})
		}
		if err := give(workspaceExportItemRow, lines); err != nil {
			return err
		}
	}
	return nil
}
