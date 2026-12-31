//go:build !leafen_noapps

package app

import (
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What an app did for a person, and undoing it (docs/app-platform.md 10):
// the person's runs of the app's actions in an organization, newest first
// and a window at a time to the first — from its screen, an agent or an
// automation — each with the pages the run changed (the versions it made,
// appRunVersionScope) to revert one by one in their history and the
// comments it left, both read on through the run, an undo action when the
// action declares one (app_platform_run_undo_given.go), and a mark for what
// reached outside Leafen and can't be undone here.

const (
	// A window of the person's runs, and of one run's pages and comments;
	// each list reads on from its cursor ("더 보기" on the screen).
	appRunHistoryPerWindow = 30
	appRunHistoryPages     = 20
	appRunHistoryComments  = 20
	// A window of a run's pages looks at this many of them at most to fill
	// itself, past the rows' pages it leaves out.
	appRunHistoryPagesRead = 200
	// A database page names this many of the rows a run changed, and counts all.
	appRunHistoryRowNames = 20
	appRunPageGraceMillis = 2000
)

// appRunConnection is the connection a run's changes come through: the
// person's own for a run as them, else the app account's in the organization.
func appRunConnection(app core.App, install storedAppInstall, run appRun) (string, error) {
	if run.Person != nil {
		return run.Person.ConnectionID, nil
	}
	var connection string
	_, err := queryRow(app.DB().NewQuery(`SELECT [[account_connection_id]] FROM {{leafen_app_workspaces}} WHERE [[install_id]] = {:install} AND [[tenancy_key]] = {:tenancy}`).
		Bind(dbx.Params{"install": install.ID, "tenancy": run.Tenancy}), &connection)
	return connection, err
}

// storedAppRunHistory is one of the person's runs as their list reads it.
type storedAppRunHistory struct {
	ID         string `db:"id"`
	Trigger    string `db:"trigger"`
	Ref        string `db:"trigger_ref"`
	Status     string `db:"status"`
	Created    int64  `db:"created"`
	Finished   int64  `db:"finished"`
	Connection string `db:"connection_id"`
	UndoInput  string `db:"undo_input"`
	Place      string `db:"place"`
	Effects    string `db:"effects"`
	Writes     int    `db:"writes"`
	// Whether the run recorded the versions it made (page_history_app_runs.go).
	PagesRecorded int `db:"pages_recorded"`
}

const appRunHistoryColumns = `[[id]], [[trigger]], [[trigger_ref]], [[status]], [[created]], [[finished]], [[connection_id]], [[undo_input]],
	[[place]], [[effects]], [[writes]], [[pages_recorded]]`

// The person's runs of the app's actions in a tenancy, newest first.
const appRunHistorySQL = `SELECT ` + appRunHistoryColumns + `
	FROM {{leafen_app_runs}} WHERE [[install_id]] = {:install} AND [[subject]] = {:user} AND [[tenancy]] = {:tenancy}
		AND [[trigger]] IN ('action', 'tool', 'automation')`

// appRunHistoryRequest is who asks for an app's runs and in which tenancy —
// signed in or through their key, never an app's token.
func appRunHistoryRequest(event *core.RequestEvent) (*core.Record, storedAppInstall, appManifest, string, bool) {
	user, ok := authenticatedUser(event)
	if !ok {
		_ = apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
		return nil, storedAppInstall{}, appManifest{}, "", false
	}
	if appTokenCall(event) {
		_ = apiError(event, http.StatusForbidden, errorCodeAppRelayDenied, "An app can't see what apps did.")
		return nil, storedAppInstall{}, appManifest{}, "", false
	}
	install, err := loadAppInstall(event.App, event.Request.PathValue("installId"))
	if err != nil {
		_ = appPlatformFailure(event, err)
		return nil, storedAppInstall{}, appManifest{}, "", false
	}
	_, manifest, err := loadAppPackage(event.App, install.PackageHash)
	if err != nil {
		_ = appPlatformFailure(event, err)
		return nil, storedAppInstall{}, appManifest{}, "", false
	}
	return user, install, manifest, event.Request.URL.Query().Get("tenancy"), true
}

func registerAppRunHistoryRoutes(event *core.ServeEvent) {
	event.Router.GET(apiRoot+appPlatformRunHistoryPath, listAppRunHistoryRoute)
	event.Router.GET(apiRoot+appPlatformRunChangesPath, listAppRunChangesRoute)
	event.Router.POST(apiRoot+appPlatformRunPageUndoPath, undoAppRunPageRoute)
}

// appRunChangedNothingSQL holds for a run that ended and changed nothing its
// person may look at or take back here: one that only read, or was refused.
// An action that reaches outside Leafen may have done so however it ended.
func appRunChangedNothingSQL(manifest appManifest, params dbx.Params) string {
	outside := []string{}
	for _, action := range manifest.Actions {
		if action.ExternalEffect {
			outside = append(outside, action.Key)
		}
	}
	params["outside"] = string(appJSON(outside))
	return `([[status]] != 'running' AND [[writes]] = 0 AND [[effects]] = '' AND [[pages_recorded]] = 1 AND ([[undo_input]] = '' OR [[status]] != 'ok')
		AND [[trigger_ref]] NOT IN (SELECT [[value]] FROM json_each({:outside}))
		AND NOT EXISTS (SELECT 1 FROM {{leafen_app_run_versions}} AS [[made]] WHERE [[made]].[[run_id]] = {{leafen_app_runs}}.[[id]]))`
}

// listAppRunHistoryRoute shows what an app did for the person, a window of
// runs from the cursor on: those that changed something, or, asked for with
// changed=nothing, the others, so that what may be taken back isn't lost
// among what an app only read.
func listAppRunHistoryRoute(event *core.RequestEvent) error {
	user, install, manifest, tenancy, ok := appRunHistoryRequest(event)
	if !ok {
		return nil
	}
	after, err := decodeTimeIDCursor(event.Request.URL.Query().Get("cursor"))
	if err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeAppPlatformInputInvalid, "Give the nextCursor of the last list, or none to start.")
	}
	params := dbx.Params{"install": install.ID, "user": user.Id, "tenancy": tenancy, "afterAt": after.At, "afterId": after.ID,
		"limit": appRunHistoryPerWindow + 1}
	nothing := appRunChangedNothingSQL(manifest, params)
	quiet := event.Request.URL.Query().Get("changed") == "nothing"
	which := " AND NOT " + nothing
	if quiet {
		which = " AND " + nothing
	}
	rows := []storedAppRunHistory{}
	if err := event.App.DB().NewQuery(appRunHistorySQL + which + `
			AND ({:afterId} = '' OR [[created]] < {:afterAt} OR ([[created]] = {:afterAt} AND [[id]] > {:afterId}))
		ORDER BY [[created]] DESC, [[id]] LIMIT {:limit}`).
		Bind(params).All(&rows); err != nil {
		return appPlatformFailure(event, err)
	}
	rows, next := appWindowOf(rows, appRunHistoryPerWindow, func(row storedAppRunHistory) (int64, string) { return row.Created, row.ID })
	history := appRunHistoryList{Runs: []appRunHistoryWire{}, NextCursor: next}
	if !quiet && after.ID == "" {
		if _, err := queryRow(event.App.DB().NewQuery(`SELECT EXISTS (`+appRunHistorySQL+" AND "+nothing+`)`).Bind(params), &history.ChangedNothing); err != nil {
			return appPlatformFailure(event, err)
		}
	}
	// A connection's next run starts where this one's changes end, newest
	// first; the first of a connection's runs in a later window finds its
	// next run in the windows before.
	nextRun := map[string]int64{}
	for _, row := range rows {
		wire := appRunHistoryWire{ID: row.ID, Trigger: row.Trigger, Place: row.Place, Action: row.Ref, ActionName: map[string]string{}, Status: row.Status,
			Created: row.Created, Pages: []appRunPageWire{}, Writes: row.Writes}
		if action, found := appManifestActionByKey(manifest, row.Ref); found {
			wire.ActionName, wire.ExternalEffect = appTextOrEmpty(action.Name), action.ExternalEffect
			// Taken back is taken back, by its app or on a page (app_run_undos.go).
			undone, err := appRunUndoneByApp(event.App, row.ID)
			if err != nil {
				return appPlatformFailure(event, err)
			}
			reverted, err := appRunRevertedAtAll(event.App, row.ID)
			if err != nil {
				return appPlatformFailure(event, err)
			}
			wire.Undone = undone
			if action.Undo != "" && row.UndoInput != "" && row.Status == "ok" && undone == appRunUndoneNot && !reverted {
				var input any
				if json.Unmarshal([]byte(row.UndoInput), &input) == nil {
					wire.UndoAction, wire.UndoInput = action.Undo, input
				}
			}
		}
		newer, known := nextRun[row.Connection]
		if !known && after.ID != "" {
			var err error
			if newer, err = appRunNewerOnConnection(event.App, install.ID, user.Id, tenancy, row); err != nil {
				return appPlatformFailure(event, err)
			}
		}
		nextRun[row.Connection] = row.Created
		changes, err := appRunChanges(event.App, user.Id, row, appRunThrough(row, newer), appRunChangesCursor{})
		if err != nil {
			return appPlatformFailure(event, err)
		}
		wire.Pages, wire.Comments, wire.MoreCursor = changes.Pages, changes.Comments, changes.NextCursor
		history.Runs = append(history.Runs, wire)
	}
	return event.JSON(http.StatusOK, history)
}

// listAppRunChangesRoute reads on through one of the person's runs: the next
// window of the pages it changed and the comments it left.
func listAppRunChangesRoute(event *core.RequestEvent) error {
	user, install, _, tenancy, ok := appRunHistoryRequest(event)
	if !ok {
		return nil
	}
	cursor, err := decodeAppRunChangesCursor(event.Request.URL.Query().Get("cursor"))
	if err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeAppPlatformInputInvalid, "Give the run's moreCursor or the last nextCursor.")
	}
	row, handled, failure := appRunOfPerson(event, install.ID, user.Id, tenancy)
	if handled {
		return failure
	}
	newer, err := appRunNewerOnConnection(event.App, install.ID, user.Id, tenancy, row)
	if err != nil {
		return appPlatformFailure(event, err)
	}
	through := appRunThrough(row, newer)
	changes, err := appRunChanges(event.App, user.Id, row, through, cursor)
	if err != nil {
		return appPlatformFailure(event, err)
	}
	return event.JSON(http.StatusOK, changes)
}

// appRunOfPerson is the run a request names, one of the person's; another's
// is answered as none, and handled says it was.
func appRunOfPerson(event *core.RequestEvent, installID, userID, tenancy string) (row storedAppRunHistory, handled bool, failure error) {
	err := event.App.DB().NewQuery(appRunHistorySQL + ` AND [[id]] = {:run}`).
		Bind(dbx.Params{"install": installID, "user": userID, "tenancy": tenancy, "run": event.Request.PathValue("runId")}).One(&row)
	if errors.Is(err, sql.ErrNoRows) {
		return row, true, apiError(event, http.StatusNotFound, errorCodeAppPlatformInputInvalid, "This run isn't one of yours.")
	}
	if err != nil {
		return row, true, appPlatformFailure(event, err)
	}
	return row, false, nil
}

// appRunNewerOnConnection is when the person's next run on the same
// connection started, as their list orders runs, or 0 when none did.
func appRunNewerOnConnection(app core.App, installID, userID, tenancy string, row storedAppRunHistory) (int64, error) {
	if row.Connection == "" {
		return 0, nil
	}
	var newer int64
	_, err := queryRow(app.DB().NewQuery(`SELECT [[created]] FROM {{leafen_app_runs}} WHERE [[install_id]] = {:install} AND [[subject]] = {:user} AND [[tenancy]] = {:tenancy}
			AND [[trigger]] IN ('action', 'tool', 'automation') AND [[connection_id]] = {:connection}
			AND ([[created]] > {:at} OR ([[created]] = {:at} AND [[id]] < {:id}))
		ORDER BY [[created]], [[id]] DESC LIMIT 1`).
		Bind(dbx.Params{"install": installID, "user": userID, "tenancy": tenancy, "connection": row.Connection, "at": row.Created, "id": row.ID}),
		&newer)
	return newer, err
}

// appRunThrough is when a run's changes end: when it finished (or now, while
// it runs) and a moment more, but before the connection's next run started.
func appRunThrough(row storedAppRunHistory, newer int64) int64 {
	finished := row.Finished
	if finished == 0 {
		finished = time.Now().UnixMilli()
	}
	through := finished + appRunPageGraceMillis
	// A run that recorded its versions has its own, whenever another began.
	if newer > 0 && newer-1 < through && row.PagesRecorded == 0 {
		through = newer - 1
	}
	return through
}

// appRunChangesCursor is where a run's lists go on: its pages' cursor ("" once
// read to the last) and the place in its effects its comments go on from (0
// once read to the last). The first window comes with the run, from the zero
// cursor; one the run gave says it started.
type appRunChangesCursor struct {
	Pages    string `json:"pages,omitempty"`
	Comments int    `json:"comments,omitempty"`
	Started  bool   `json:"started,omitzero"`
}

func decodeAppRunChangesCursor(raw string) (appRunChangesCursor, error) {
	cursor := appRunChangesCursor{}
	decoded, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(raw))
	if err != nil || json.Unmarshal(decoded, &cursor) != nil || !cursor.Started || cursor.Comments < 0 {
		return appRunChangesCursor{}, errListWindowCursor
	}
	if _, err := decodeTimeIDCursor(cursor.Pages); err != nil {
		return appRunChangesCursor{}, err
	}
	return cursor, nil
}

// appRunChanges is a window of what a run changed in Leafen: the pages it
// changed through its connection, to revert, and the comments it left, from
// the cursor on (the first window from the zero cursor); the next cursor is
// "" once both are read to the last.
func appRunChanges(app core.App, userID string, row storedAppRunHistory, through int64, cursor appRunChangesCursor) (appRunChangesWindow, error) {
	changes := appRunChangesWindow{Pages: []appRunPageWire{}, Comments: []appRunCommentWire{}}
	next := appRunChangesCursor{Started: true}
	if appRunScopeOf(row, through).reaches() && (!cursor.Started || cursor.Pages != "") {
		after, err := decodeTimeIDCursor(cursor.Pages)
		if err != nil {
			return changes, err
		}
		if changes.Pages, next.Pages, err = appRunPagesWindow(app, userID, row, through, after); err != nil {
			return changes, err
		}
	}
	if !cursor.Started || cursor.Comments > 0 {
		changes.Comments, next.Comments = appRunComments(app, userID, row.Effects, cursor.Comments)
	}
	if next.Pages != "" || next.Comments > 0 {
		encoded, _ := json.Marshal(next)
		changes.NextCursor = base64.RawURLEncoding.EncodeToString(encoded)
	}
	return changes, nil
}

// appRunPagesWindow is a window of the pages a run changed, in the order it
// first changed them, from after on, each with the version to revert from. A
// row's page its database's page names isn't one of them, nor one made in a
// page the run made too, so a window looks
// at up to appRunHistoryPagesRead of the run's pages to fill itself, and goes
// on from the last it looked at.
func appRunPagesWindow(app core.App, userID string, row storedAppRunHistory, through int64, after timeIDCursor) ([]appRunPageWire, string, error) {
	pages := []storedAppRunPage{}
	// The first version each page got from the run (appRunVersionScope). A
	// version's ID is random, so the first is the lowest cursor (SQLite
	// takes the bare columns from the row MIN chose); the lowest ID
	// reverted from a version in the middle (2026-10-16).
	scope := appRunScopeOf(row, through)
	params := dbx.Params{"afterAt": after.At, "afterId": after.ID, "limit": appRunHistoryPagesRead + 1}
	if err := app.DB().NewQuery(`SELECT [[version]].[[page_id]], [[version]].[[id]] AS [[version_id]], MIN([[version]].[[version_cursor]]) AS [[cursor]],
			MIN([[version]].[[created_at]]) AS [[first]], COALESCE([[page]].[[title]], '') AS [[title]], COALESCE([[page]].[[parent_id]], '') AS [[parent]]
		FROM {{leafen_page_history_versions}} [[version]] LEFT JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]] = [[version]].[[page_id]]
		WHERE ` + scope.where(params) + `
		GROUP BY [[version]].[[page_id]]
		HAVING {:afterId} = '' OR MIN([[version]].[[created_at]]) > {:afterAt}
			OR (MIN([[version]].[[created_at]]) = {:afterAt} AND [[version]].[[page_id]] > {:afterId})
		ORDER BY MIN([[version]].[[created_at]]), [[version]].[[page_id]] LIMIT {:limit}`).
		Bind(params).All(&pages); err != nil {
		return nil, "", err
	}
	reverted, err := appRunRevertedPages(app, row.ID)
	if err != nil {
		return nil, "", err
	}
	byApp, err := appRunUndoneByApp(app, row.ID)
	if err != nil {
		return nil, "", err
	}
	undone := byApp == appRunUndone || byApp == appRunUndoneGoing
	wires := []appRunPageWire{}
	named := appRunNamedRows{app: app, userID: userID, scope: scope, ids: map[string][]string{}, sets: map[string]map[string]bool{}}
	for index, page := range pages {
		if len(wires) == appRunHistoryPages || index == appRunHistoryPagesRead {
			last := pages[index-1]
			return wires, encodeTimeIDCursor(last.First, last.PageID), nil
		}
		if named.under(page.PageID) {
			if changed, err := named.bodyChanged(page.PageID); err != nil {
				return nil, "", err
			} else if !changed {
				continue
			}
		}
		closed, err := appRunPageClosed(app, userID, page.PageID)
		if err != nil {
			return nil, "", err
		}
		// A page in the trash is still one of those the run changed, to whom may see it there.
		read := authorizePageBody
		if closed == "trash" {
			read = authorizePage
		}
		if _, err := read(app, userID, page.PageID, permissionWorkspaceRead); storageFailure(err) {
			return nil, "", err
		} else if err != nil {
			continue
		}
		made, err := scope.making(app, page.PageID)
		if err != nil {
			return nil, "", err
		}
		// One made inside another the run made goes with that one, which stands for it.
		if above, err := scope.making(app, page.Parent); err != nil {
			return nil, "", err
		} else if made != "" && above != "" {
			continue
		}
		// A database's rows the run changed are named, not only the page
		// that holds the database (2026-10-16): the first few by name, and
		// how many there are.
		ids := named.of(page.PageID)
		rows := appRunChangedRowNames(app, userID, ids)
		wire := appRunPageWire{PageID: page.PageID, Title: rowTitleAsRead(app, userID, page.PageID, page.Title), VersionID: page.Version, Through: through, Rows: rows,
			Reverted: undone || reverted[page.PageID] || pageHistoryVersionRevertedBy(app, userID, page.PageID, page.Version)}
		wire.Made, wire.Closed = made != "", closed
		if count := len(ids); count > len(rows) {
			wire.RowCount = &count
		}
		// Its kind names it while untitled (page_name_kind.go).
		kinds, err := loadPageNameKinds(app, readerCloser(app, userID), []string{page.PageID})
		if err != nil {
			return nil, "", err
		}
		if kind := kinds[page.PageID]; kind.Kind == pageKindDatabase {
			wire.PageKind, wire.ViewBlock, wire.SourceTitles = kind.Kind, kind.ViewBlock, kind.SourceTitles
		}
		wires = append(wires, wire)
	}
	return wires, "", nil
}

// storedAppRunPage is a page a run changed: the first version it made of it.
type storedAppRunPage struct {
	PageID  string `db:"page_id"`
	Version string `db:"version_id"`
	Cursor  int64  `db:"cursor"`
	First   int64  `db:"first"`
	Title   string `db:"title"`
	Parent  string `db:"parent"`
}
