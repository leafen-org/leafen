package app

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"
	"leafen.org/leafen/internal/bringin"
)

// An HTML file runs as a small app of its own (app_platform_html.go), so one
// that came in with an import is shut until someone here opens it. The file
// and its block stand as they were: it is known by its bytes, wherever they
// are — uploaded again, copied to another page or workspace —, and drawn in a
// workspace where someone opened it. One that never came in shut to this
// server is nobody's to ask about, nor is one a workspace had on its pages
// before that (heldHTMLStood): what is brought in elsewhere, or beside it,
// turns off nothing that stood already.

// heldHTMLState is what a workspace has of an HTML file that came in shut to
// this server, a file of the workspace; found is false for any other.
func heldHTMLState(app core.App, workspaceID, fileID, sha256Hex string) (thing heldThing, found bool, err error) {
	if sha256Hex == "" {
		return heldThing{}, false, nil
	}
	rows, err := heldThingRows(app, `[[what]] = 'frame' AND [[field]] = 'html' AND [[digest]] = {:digest}`, dbx.Params{"digest": heldHTMLDigest(sha256Hex)}, nil)
	if err != nil || len(rows) == 0 {
		return heldThing{}, false, err
	}
	own := heldThing{}
	for _, row := range rows {
		if row.WorkspaceID != workspaceID {
			continue
		}
		if row.State == bringin.HeldOpen {
			return row, true, nil
		}
		if own.ID == "" {
			own = row
		}
	}
	if stood, err := heldHTMLStood(app, workspaceID, fileID, sha256Hex, rows); err != nil || stood {
		return heldThing{}, false, err
	}
	if own.ID != "" {
		return own, true, nil
	}
	// It came in to another workspace, and is this one's to open for itself.
	own = rows[0]
	own.ID, own.WorkspaceID, own.State, own.PageID, own.BlockID = heldStandInID(own.ID, workspaceID), workspaceID, bringin.HeldShut, "", ""
	return own, true, nil
}

// heldHTMLStood is whether an HTML file is none that came in shut: it is on
// this workspace's pages since before the first of `came`, all that did with
// its bytes. Where nothing came in here, any file of these bytes standing since
// then says so, of whatever is made of it; where something did, a file says so
// of itself alone, beside the ones that came. Where one of `came` doesn't say
// when it came, none has stood.
func heldHTMLStood(app core.App, workspaceID, fileID, sha256Hex string, came []heldThing) (bool, error) {
	ids := []string{}
	for _, thing := range came {
		bringIn, _, _ := strings.Cut(thing.BringIn, ":")
		ids = append(ids, bringIn)
	}
	slices.Sort(ids)
	ids = slices.Compact(ids)
	named, err := json.Marshal(ids)
	if err != nil {
		return false, err
	}
	var known int
	var first int64
	if err := app.DB().NewQuery(`SELECT COUNT(*), COALESCE(MIN([[created]]), 0) FROM {{leafen_bring_ins}} WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids}))`).
		Bind(dbx.Params{"ids": string(named)}).Row(&known, &first); err != nil || known < len(ids) {
		return false, err
	}
	which := `[[file]].[[workspace]] = {:workspace}`
	if slices.ContainsFunc(came, func(thing heldThing) bool { return thing.WorkspaceID == workspaceID }) {
		which = `[[file]].[[id]] = {:file} AND ` + which
	}
	stood := false
	err = app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_files}} [[file]] WHERE ` + which + ` AND [[file]].[[created]] < {:first}
		AND [[file]].[[sha256]] = {:sha256} AND EXISTS (SELECT 1 FROM {{leafen_file_references}} [[on]] WHERE [[on]].[[file_id]] = [[file]].[[id]]))`).
		Bind(dbx.Params{"workspace": workspaceID, "sha256": strings.ToLower(sha256Hex), "file": fileID, "first": time.UnixMilli(first).UTC().Format(types.DefaultDateLayout)}).Row(&stood)
	return stood, err
}

// heldHTMLRefused answers a screen that asks to draw an HTML file that is
// shut here, and says whether it did.
func heldHTMLRefused(event *core.RequestEvent, workspaceID, fileID, sha256Hex string) (bool, error) {
	thing, found, err := heldHTMLState(event.App, workspaceID, fileID, sha256Hex)
	if err != nil {
		return true, err
	}
	if !found || thing.State == bringin.HeldOpen {
		return false, nil
	}
	return true, apiError(event, http.StatusForbidden, errorCodeHeldShut, "This HTML came in turned off.")
}

// pageHeldHTML are the HTML files a page's blocks show that came in shut.
func pageHeldHTML(app core.App, workspaceID, pageID string) ([]heldPlace, error) {
	var came int
	if err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_held_things}} WHERE [[what]] = 'frame' AND [[field]] = 'html')`).Row(&came); err != nil || came == 0 {
		return nil, err
	}
	files := []struct {
		Block string `db:"block"`
		File  string `db:"file"`
		Name  string `db:"name"`
		Bytes string `db:"sha256"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[block]].[[id]] AS [[block]], [[file]].[[id]] AS [[file]], [[file]].[[original_name]] AS [[name]], [[file]].[[sha256]]
		FROM {{leafen_blocks}} [[block]] JOIN {{leafen_files}} [[file]] ON [[file]].[[id]] = json_extract([[block]].[[content]], '$.fileId')
		WHERE [[block]].[[page_id]] = {:page} AND [[block]].[[type]] = 'embed' AND [[file]].[[content_type]] LIKE 'text/html%'
		ORDER BY [[block]].[[position]], [[block]].[[id]]`).Bind(dbx.Params{"page": pageID}).All(&files); err != nil {
		return nil, err
	}
	places := []heldPlace{}
	for _, file := range files {
		thing, found, err := heldHTMLState(app, workspaceID, file.File, file.Bytes)
		if err != nil {
			return nil, err
		}
		if found {
			places = append(places, heldPlace{Named: thing.ID, Thing: thing, PageID: pageID, At: heldAtBlock, AtID: file.Block, Name: file.Name})
		}
	}
	return places, nil
}
