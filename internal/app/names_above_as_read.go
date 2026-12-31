package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Someone may be shared a page, a database item or a database whose pages
// above are closed to them. What they read of it still tells where its
// sharing comes from — "〈page〉에 초대된 사람", the page it is linked to or
// left, whose page gives a person their role — and what stands above is
// named there only to who may open it, as the path over a page stops at the
// first piece closed to its reader (page_path_route.go). One closed to them is
// one closed mark in its name's place, which the screen says as a page out of
// their sight (closedMentions.ts): empty, it would read as one with no title.
// Its ID stays: its sharing is linked again, and its people read on, by it,
// and the page under it says the same ID as its parent's.

// closedNameAbove stands for the name of a page, a database or a teamspace
// above a page that is closed to whoever reads it.
const closedNameAbove = string(closedMentionMark)

// nameClosedAbove puts the closed mark for the titles, by page, of the pages
// that don't open to readerID, as a search judges the titles over what it
// finds (wordsReader.opensAbove). A key held to chosen pages reads none of
// these answers, so whom they are for is a person, or a key with all of theirs.
func nameClosedAbove(app core.App, readerID string, titles map[string]string) error {
	ids := make([]string, 0, len(titles))
	for id := range titles {
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil
	}
	open, err := personReader(readerID).opensAbove(app, ids)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if !open[id] {
			titles[id] = closedNameAbove
		}
	}
	return nil
}

// databaseNamedTo says whether readerID is told the name of the database a
// data source is of: they open the page holding it, or it is shared with them
// on its own. One deleted from its page stands by the page its sources are in.
func databaseNamedTo(app core.App, readerID, dataSourceID string) (bool, error) {
	database, err := dataSourceOwnDatabase(app, dataSourceID)
	if err != nil {
		return false, err
	}
	holder := database.PageID
	if holder == "" {
		if _, err := queryRow(app.DB().NewQuery(`SELECT [[page_id]] FROM {{leafen_data_sources}} WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"id": dataSourceID}), &holder); err != nil || holder == "" {
			return false, err
		}
	}
	open, err := personReader(readerID).opensAbove(app, []string{holder})
	if err != nil || open[holder] || database.ContainerID == "" {
		return open[holder], err
	}
	return databaseHasShares(app, database.ContainerID) && databaseReadAlone(app, readerID, holder, database.ContainerID), nil
}

// teamspaceNamedTo says whether readerID is told a teamspace's name: who sees
// it in the workspace, and who saw it once it is archived. Someone shared
// one of its pages, from outside a private one or as the workspace's guest,
// isn't.
func teamspaceNamedTo(app core.App, readerID, workspaceID, teamspaceID string) (bool, error) {
	authority, teamspace, decision, err := authorizeTeamspaceInvited(app, readerID, workspaceID, teamspaceID, false, true)
	if errors.Is(err, errTeamspaceNotFound) || isPermissionDenied(err) {
		return false, nil
	}
	return err == nil && (decision.Visible || decision.Joined || authority.Workspace.Role == workspaceRoleOwner ||
		teamspace.ArchivedAt != 0 && archivedTeamspaceStaysOpen(teamspace, authority)), err
}
