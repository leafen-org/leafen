package app

import (
	"encoding/json"
	"fmt"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a teamspace keeps from being published keeps its links, so whoever has
// one reads it the moment the teamspace's switch goes off
// (public_content_kept.go), or it is moved to where nothing keeps it. Both
// publish it as surely as publishing it would, so an agent's person is asked
// here too: by the question of what a change opens (pageOpening.Again), and,
// whichever way a page goes, where its place changes (refuseOpeningAgain).

var (
	outsideSaysOpensAgain = mcpWords{
		"웹에 게시하지 못하게 막아 둔 것을 다시 엽니다. 링크를 아는 사람은 누구나 봅니다: ‘%s’ — 페이지와 폼 %d개",
		"Opens again what was kept from being published to the web, where anyone with its link sees it: “%s” — %d in all, pages and forms"}
)

// opensAgain is that many of what is named opening again: a yes is to as many.
func opensAgain(kind, id, name string, opened int) []outsideGoing {
	if opened == 0 {
		return nil
	}
	ko, en := cmp0(saidWhole(name), outsideSaysUntitled[0]), cmp0(saidWhole(name), outsideSaysUntitled[1])
	return []outsideGoing{{Kind: outsideWeb, Tool: "opens-again", Places: []string{fmt.Sprintf("%s:%s:%d", kind, id, opened)},
		Says: mcpWords{fmt.Sprintf(outsideSaysOpensAgain[0], ko, opened), fmt.Sprintf(outsideSaysOpensAgain[1], en, opened)}}}
}

// againKey binds a yes to what opens again, "" for nothing.
func (opening pageOpening) againKey() string {
	key := ""
	for _, going := range opening.Again {
		key += ":again-" + going.Places[0]
	}
	return key
}

// teamspaceOpensAgain is what turning a teamspace's own switch off opens.
func teamspaceOpensAgain(row storedTeamspace, opened *int) []outsideGoing {
	if opened == nil {
		return nil
	}
	return opensAgain("teamspace", row.ID, row.Name, *opened)
}

// teamspaceMutationOpening is what a teamspace's change opens again; nothing
// for one its maker may not make, which its own checks answer for.
func teamspaceMutationOpening(app core.App, actorID, workspaceID string, input teamspaceMutationInput) (pageOpening, error) {
	normalizeTeamspaceMutation(&input)
	if input.Action != teamspaceActionUpdate || input.DisablePublishing == nil || *input.DisablePublishing {
		return pageOpening{}, nil
	}
	authority, row, _, err := authorizeTeamspace(app, actorID, workspaceID, input.TeamspaceID, true)
	if err != nil || !row.DisablePublishing {
		return pageOpening{}, refusedUnlessStorage(nil, err)
	}
	opened, err := publicContentKeptBy(app, publicBanTeamspace, authority.Workspace.Organization.OrganizationID, row.ID)
	return pageOpening{Workspace: workspaceID, Again: teamspaceOpensAgain(row, opened)}, err
}

// pageOpensAgain is what a page and the pages it takes along, but for those
// kept where they are, open by leaving from for place.
func pageOpensAgain(app core.App, ownerID, workspaceID, pageID string, kept []string, from, place pagePlace) ([]outsideGoing, error) {
	if from.TeamspaceID == "" || from.TeamspaceID == place.TeamspaceID {
		return nil, nil
	}
	leaves, err := teamspaceKeepsPublishingOff(app, from.TeamspaceID)
	if err != nil || !leaves {
		return nil, err
	}
	if enters, err := teamspaceKeepsPublishingOff(app, place.TeamspaceID); err != nil || enters {
		return nil, err
	}
	params, err := pageTreeParams(ownerID, workspaceID, []string{pageID}, kept)
	if err != nil {
		return nil, err
	}
	pages, title := []string{}, ""
	if err := app.DB().NewQuery(pageTreeSQL + ` SELECT [[id]] FROM [[tree]]`).Bind(params).Column(&pages); err != nil {
		return nil, err
	}
	organizationID, err := workspaceOrganizationOf(app, workspaceID)
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(pages)
	if err != nil {
		return nil, err
	}
	opened, err := publicContentKeptIn(app, publicBanTeamspace, keptPublicPlace{Organization: organizationID, Pages: string(encoded)})
	if err != nil || *opened == 0 {
		return nil, err
	}
	err = app.DB().NewQuery(`SELECT [[title]] FROM {{leafen_pages}} WHERE [[id]] = {:id}`).Bind(dbx.Params{"id": pageID}).Row(&title)
	return opensAgain("page", pageID, title, *opened), err
}

// teamspaceKeepsPublishingOff is whether a teamspace, "" for none, does.
func teamspaceKeepsPublishingOff(app core.App, teamspaceID string) (bool, error) {
	kept := 0
	err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_teamspaces}} WHERE [[id]] = {:id} AND [[disable_publishing]] = 1`).
		Bind(dbx.Params{"id": teamspaceID}).Row(&kept)
	return kept > 0, err
}

// pageMoveOpensAgain is pageOpensAgain of a page still where it was.
func pageMoveOpensAgain(app core.App, workspaceID, pageID string, place pagePlace) ([]outsideGoing, error) {
	page := struct {
		Owner          string `db:"owner"`
		TeamspaceID    string `db:"teamspace_id"`
		PrivateOwnerID string `db:"private_owner_id"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[owner]], [[teamspace_id]], [[private_owner_id]] FROM {{leafen_pages}}
		WHERE [[id]] = {:id} AND [[workspace]] = {:workspace}`).Bind(dbx.Params{"id": pageID, "workspace": workspaceID}).One(&page); err != nil {
		// Not one of the workspace's: the move's own checks answer for it.
		return nil, refusedUnlessStorage(nil, err)
	}
	from := pagePlace{TeamspaceID: page.TeamspaceID, PrivateOwnerID: page.PrivateOwnerID}
	if from.TeamspaceID == "" || from.TeamspaceID == place.TeamspaceID {
		return nil, nil
	}
	kept, err := pagesWithOwnAccess(app, page.Owner, page.Owner, workspaceID, pageID, from)
	if err != nil {
		return nil, err
	}
	return pageOpensAgain(app, page.Owner, workspaceID, pageID, kept, from, place)
}

// refuseOpeningAgain is an agent's move that opens again what it takes along,
// at the one place where a page's place changes.
func refuseOpeningAgain(app core.App, ownerID, workspaceID, pageID string, kept []string, from, place pagePlace) error {
	if holds, err := readsOutsideHeld(app); err != nil || !holds {
		return err
	}
	goings, err := pageOpensAgain(app, ownerID, workspaceID, pageID, kept, from, place)
	if err != nil {
		return err
	}
	return goesOutside(app, goings...)
}
