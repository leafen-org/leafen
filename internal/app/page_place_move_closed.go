package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A page that moves to another place takes the pages under it along, but a
// page under it whose access is its own — its sharing set apart from the page
// above it, or its place not the moved page's — keeps it: its place —
// whose private pages it is in, or its teamspace and the roles there — and
// its shares, and so do the pages under it. Whoever opened it still does and
// no one else comes to: a page above it moved to its mover's private pages
// leaves the person whose private page it had been opening it, alone, with
// no page above, and its mover opening it only if it was theirs to open.
// Taken along, it became the mover's — or the new teamspace's — and the
// person who had it lost it, whether or not its mover could open it. A move
// to another workspace takes every page under it, so one closed to its mover
// refuses it (page_workspace_move_closed_pages.go).
//
// The mover has full access to the page they move, so a page under it takes
// its access from that page by the same place and shares unless its sharing
// was set apart from the page above it, or its place is not the page's: only
// such pages keep theirs, judged as they stand before the move: against the
// place the page had before it (from). A move that gives the page a new
// parent — a page, or a database — has already given the page itself its
// new parent's private owner (none under a teamspace's page) by the time the
// pages under it move, so the page's place then is not the one they shared
// with it: judged against that, every one of them stayed behind with the
// person whose private pages they were.

// pageTreeSQL is a recursive table, tree, of the pages the JSON array
// {:roots} names and every page under them in {:workspaceId}, their
// databases' pages and the pages under those included — as a place move
// takes them — stopping at the pages the JSON array {:kept} names, which it
// leaves out with the pages under them. What reads it joins the pages with
// CROSS JOIN, from the tree to each page by its ID: with a workspace named,
// SQLite's own order read every page of the workspace instead, for each page
// or row moved.
const pageTreeSQL = `
	WITH RECURSIVE [[tree]]([[id]]) AS (
		SELECT [[value]] FROM json_each({:roots})
		UNION
		SELECT [[page]].[[id]] FROM [[tree]]
		CROSS JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[workspace]] = {:workspaceId} AND [[page]].[[parent_id]] = [[tree]].[[id]]
		WHERE [[page]].[[id]] NOT IN (SELECT [[value]] FROM json_each({:kept}))
		UNION
		SELECT [[source]].[[id]] FROM [[tree]]
		CROSS JOIN {{leafen_data_sources}} AS [[source]] ON [[source]].[[owner]] = {:ownerId} AND [[source]].[[page_id]] = [[tree]].[[id]]
	)`

// pageTreeParams binds pageTreeSQL.
func pageTreeParams(ownerID, workspaceID string, roots, kept []string) (dbx.Params, error) {
	if kept == nil {
		kept = []string{}
	}
	encodedRoots, err := json.Marshal(roots)
	if err != nil {
		return nil, err
	}
	encodedKept, err := json.Marshal(kept)
	return dbx.Params{"roots": string(encodedRoots), "ownerId": ownerID, "workspaceId": workspaceID, "kept": string(encodedKept)}, err
}

// pagesWithOwnAccess is the pages under the page whose access is their own,
// as they stand: their sharing set apart, or their place not the one the
// page had before the move (from). Each keeps its access when a person
// moves the page, with the pages under it. None for a move made by no
// person (actorID "").
func pagesWithOwnAccess(app core.App, actorID, ownerID, workspaceID, pageID string, from pagePlace) ([]string, error) {
	if actorID == "" {
		return nil, nil
	}
	params, err := pageTreeParams(ownerID, workspaceID, []string{pageID}, nil)
	if err != nil {
		return nil, err
	}
	params["pageId"], params["fromTeamspaceId"], params["fromPrivateOwnerId"] = pageID, from.TeamspaceID, from.PrivateOwnerID
	own := []string{}
	err = app.DB().NewQuery(pageTreeSQL + `
		SELECT [[page]].[[id]] FROM [[tree]]
		CROSS JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[id]] = [[tree]].[[id]] AND [[page]].[[workspace]] = {:workspaceId}
		WHERE [[page]].[[id]] != {:pageId} AND (
			EXISTS (SELECT 1 FROM {{leafen_page_share_unlinks}} AS [[unlink]] WHERE [[unlink]].[[page_id]] = [[page]].[[id]])
			OR [[page]].[[teamspace_id]] != {:fromTeamspaceId}
			OR [[page]].[[private_owner_id]] != {:fromPrivateOwnerId})
	`).Bind(params).Column(&own)
	return own, err
}

// pagePlacesOf reads where the pages stand, before a move changes them: a
// move judges the pages under each by that place (pagesWithOwnAccess).
func pagePlacesOf(app core.App, ids []string) (map[string]pagePlace, error) {
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	rows := []struct {
		ID             string `db:"id"`
		TeamspaceID    string `db:"teamspace_id"`
		PrivateOwnerID string `db:"private_owner_id"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[id]], [[teamspace_id]], [[private_owner_id]] FROM {{leafen_pages}}
		WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids}))
	`).Bind(dbx.Params{"ids": string(encoded)}).All(&rows); err != nil {
		return nil, err
	}
	places := make(map[string]pagePlace, len(rows))
	for _, row := range rows {
		places[row.ID] = pagePlace{TeamspaceID: row.TeamspaceID, PrivateOwnerID: row.PrivateOwnerID}
	}
	return places, nil
}

// pagesClosedToMover is the pages under the page its mover may not open, as
// they stand, before the move changes any: those of the pages whose access
// is their own the mover can't open. None for a move made by no person
// (actorID "").
func pagesClosedToMover(app core.App, actorID, ownerID, workspaceID, pageID string) ([]string, error) {
	places, err := pagePlacesOf(app, []string{pageID})
	from, found := places[pageID]
	if err != nil || !found {
		return nil, err
	}
	asked, err := pagesWithOwnAccess(app, actorID, ownerID, workspaceID, pageID, from)
	if err != nil || len(asked) == 0 {
		return nil, err
	}
	reading, err := pagesAsTheyStand(app, workspaceID, actorID)
	if err != nil {
		return nil, err
	}
	closed := []string{}
	for _, id := range asked {
		_, err := pageAccessDespiteHold(authorizePage(reading, actorID, id, permissionWorkspaceRead))
		if isPermissionDenied(err) {
			closed = append(closed, id)
		} else if err != nil {
			return nil, err
		}
	}
	return closed, nil
}
