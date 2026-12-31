package app

import (
	"encoding/json"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// pageReadersWithin says whether everyone a page opens to opens another page
// of its workspace too: what was said before the readers of the other may
// then be read on the page by no one new. A page that only follows the page
// above it opens to the same people, and one unlinked from it to fewer; one
// shared with someone of its own, on the web by its own link, or in another
// place may open to more.
//
// It is asked of the pages' sharing, not of each of the workspace's people,
// and answers no where the sharing alone doesn't settle it: a group or an
// address shared with the page and not with the other may hold someone new.
func pageReadersWithin(app core.App, pageID, otherID string) (bool, error) {
	app = withAccessMemo(app)
	page, err := app.FindRecordById(pagesCollection, pageID)
	if err != nil {
		return false, err
	}
	other, err := app.FindRecordById(pagesCollection, otherID)
	if err != nil {
		return false, err
	}
	workspaceID := page.GetString("workspace")
	if other.GetString("workspace") != workspaceID {
		return false, nil
	}
	chain, err := loadPageAccessAncestorIDs(app, workspaceID, pageID)
	if err != nil {
		return false, err
	}
	otherChain, err := loadPageAccessAncestorIDs(app, workspaceID, otherID)
	if err != nil {
		return false, err
	}
	opens := func(userID string) (bool, error) {
		_, err := authorizePageAccessRole(app, userID, otherID, pageAccessRoleView)
		if err == nil || isGuestMFARequired(err) || pageAccessHeld(err) != "" {
			return true, nil
		}
		if isPermissionDenied(err) {
			return false, nil
		}
		return false, err
	}
	if place := pagePlaceOf(page); place != pagePlaceOf(other) {
		if place.TeamspaceID != "" || place.PrivateOwnerID == "" {
			return false, nil
		}
		if within, err := opens(place.PrivateOwnerID); err != nil || !within {
			return false, err
		}
	} else if place.TeamspaceID != "" && chain[len(chain)-1] != otherChain[len(otherChain)-1] {
		if within, err := pageTeamspaceReadersWithin(app, workspaceID, place.TeamspaceID, pageID, otherID); err != nil || !within {
			return false, err
		}
	}
	shares, err := pageInheritedShareRoles(app, page, workspaceID, chain)
	if err != nil {
		return false, err
	}
	otherShares, err := pageInheritedShareRoles(app, other, workspaceID, otherChain)
	if err != nil {
		return false, err
	}
	for principal := range shares {
		if _, shared := otherShares[principal]; shared {
			continue
		}
		if principal.Type != publicMutationPrincipalUser {
			return false, nil
		}
		if within, err := opens(principal.ID); err != nil || !within {
			return false, err
		}
	}
	// Its web link, and a link that brings guests in to it.
	if web, err := pageChainOnWeb(app, workspaceID, chain); err != nil {
		return false, err
	} else if web {
		if otherWeb, err := pageChainOnWeb(app, workspaceID, otherChain); err != nil || !otherWeb {
			return false, err
		}
	}
	brought, err := pageGuestLinksBringing(app, workspaceID, chain, otherChain)
	return !brought, err
}

// pageTeamspaceReadersWithin says whether each part of a teamspace's people —
// its owners, its members and the rest of the workspace — that opens a page of
// it opens another too.
func pageTeamspaceReadersWithin(app core.App, workspaceID, teamspaceID, pageID, otherID string) (bool, error) {
	teamspace := storedTeamspace{}
	if err := app.DB().NewQuery(`
		SELECT [[id]], [[workspace_id]], [[access]], [[member_page_role]], [[open_page_role]], [[outside_access]]
		FROM {{leafen_teamspaces}} WHERE [[id]] = {:id} AND [[workspace_id]] = {:workspaceId}
	`).Bind(dbx.Params{"id": teamspaceID, "workspaceId": workspaceID}).One(&teamspace); err != nil {
		return false, ignoreNoRows(err)
	}
	reads := func(pageID string) ([]string, error) {
		owners, members, err := pageTeamspaceGroupRoles(app, workspaceID, teamspace, pageID)
		if err != nil {
			return nil, err
		}
		outside, err := pageTeamspaceOutsideRole(app, workspaceID, teamspace, pageID)
		return []string{owners, members, outside}, err
	}
	roles, err := reads(pageID)
	if err != nil {
		return false, err
	}
	otherRoles, err := reads(otherID)
	if err != nil {
		return false, err
	}
	for part, role := range roles {
		if pageAccessRoleFromTeamspaceRole(role) > pageAccessRoleNone && pageAccessRoleFromTeamspaceRole(otherRoles[part]) == pageAccessRoleNone {
			return false, nil
		}
	}
	return true, nil
}

// pageGuestLinksBringing says whether a guest link that still lets someone in
// names a page of a chain (loadPageAccessAncestorIDs), and none of another.
func pageGuestLinksBringing(app core.App, workspaceID string, chain, otherChain []string) (bool, error) {
	links := []string{}
	if err := app.DB().NewQuery(`
		SELECT [[page_ids]] FROM {{leafen_page_guest_links}} WHERE [[workspace_id]] = {:workspaceId} AND ` + pageGuestLinkUsable).
		Bind(dbx.Params{"workspaceId": workspaceID, "now": time.Now().UnixMilli()}).Column(&links); err != nil {
		return false, err
	}
	for _, link := range links {
		named := []string{}
		if err := json.Unmarshal([]byte(link), &named); err != nil {
			return false, err
		}
		names := func(pages []string) bool {
			return slices.ContainsFunc(named, func(id string) bool { return slices.Contains(pages, id) })
		}
		if names(chain) && !names(otherChain) {
			return true, nil
		}
	}
	return false, nil
}

// pageChainOnWeb says whether a page on the chain (the page first, then the
// pages above it) has its web link on and unexpired, which shows its comments;
// a site shows none.
func pageChainOnWeb(app core.App, workspaceID string, chain []string) (bool, error) {
	ends := []string{}
	if err := app.DB().NewQuery(`SELECT [[expires_at]] FROM {{leafen_public_share_links}} WHERE [[workspace_id]] = {:workspaceId}
			AND [[web_enabled]] = 1 AND [[root_page_id]] IN (SELECT [[value]] FROM json_each({:chain}))`).
		Bind(dbx.Params{"workspaceId": workspaceID, "chain": listedIDs(chain)}).Column(&ends); err != nil {
		return false, err
	}
	now := time.Now().UTC()
	return slices.ContainsFunc(ends, func(at string) bool { return !publicVisibilityExpired(at, now) }), nil
}
