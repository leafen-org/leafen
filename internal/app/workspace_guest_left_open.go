package app

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// maxGuestLeftOpenLinks is how many of the web links that stay open an answer
// lists; webPages counts the pages behind every one.
const maxGuestLeftOpenLinks = 50

// Taking a guest out takes what was shared with them, and not what is open
// some other way: a page of theirs that is also on the web stays open to
// anyone with its link, them among the rest. The window that asks before
// taking them out said every shared page closes to them; it reads here what
// doesn't, to say so and to offer to take it off the web.

// readWorkspaceGuestLeftOpen answers which web links keep pages open to the
// guests named, by their keys as the guests' list gives them, once they are
// taken out (GET .../guests/left-open?guest=…&guest=…), to whoever may take
// them out.
func readWorkspaceGuestLeftOpen(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	workspaceID := strings.TrimSpace(event.Request.PathValue("workspaceId"))
	named := event.Request.URL.Query()["guest"]
	keys, valid := normalizedWorkspaceGuestKeys(named)
	if workspaceID == "" || len(workspaceID) > maxWorkspacePermissionIdentifierLength || !valid {
		return apiError(event, http.StatusBadRequest, errorCodeWorkspaceMemberListInvalid,
			refusalMessage("Check the guest query.", workspaceGuestsProblem(named)))
	}
	failed := func(part string, err error) error {
		return apiErrorWithCause(event, http.StatusInternalServerError, errorCodeWorkspaceGuestListFailed,
			"Couldn't load what stays open to the guests.", "workspace_guest_left_open", part, errorCodeWorkspaceGuestListFailed, err)
	}
	keys, err := workspaceGuestKeysOf(event.App, workspaceID, keys)
	if err != nil {
		return failed("guests", err)
	}
	if _, err := authorizeWorkspaceGuestRemoval(event.App, user.Id, workspaceID, keys); isPermissionDenied(err) {
		return workspaceOwnersOnly(event, user.Id, workspaceID, "Only the workspace's owners see what stays open to a guest taken out.", workspaceNotFound(event))
	} else if err != nil {
		return failed("authorize", err)
	}
	response, err := loadGuestPagesOnWeb(event.App, user.Id, workspaceID, keys, time.Now().UTC())
	if err != nil {
		return failed("web", err)
	}
	event.Response.Header().Set("Cache-Control", "no-store")
	return event.JSON(http.StatusOK, response)
}

// guestWebLink is a web link, a site on it or both, that shows something.
type guestWebLink struct {
	storedPublicShareAuthority
	WebEnabled bool `db:"web_enabled"`
	// Shows are those of the shared pages the link shows besides its own.
	Shows string `db:"shows"`
}

// loadGuestPagesOnWeb finds the pages the guests open now by a share that
// anyone opens on the web too: a page shared with them that a web link or a
// site shows, by its own or by one of a page above it, and a page of its own
// link under one shared with them. Whether a link really opens a page is
// authorizePublicVisibilityPages' to say, as when it is opened.
func loadGuestPagesOnWeb(app core.App, readerID, workspaceID string, keys []string, now time.Time) (workspaceGuestLeftOpenResponse, error) {
	response := workspaceGuestLeftOpenResponse{WorkspaceID: workspaceID, WebLinks: []workspaceGuestWebLink{}}
	encoded, err := json.Marshal(keys)
	if err != nil {
		return response, err
	}
	shared := []string{}
	if err := app.DB().NewQuery(workspaceGuestSharesSQL + `
		SELECT DISTINCT [[page_id]] FROM [[guest_share]] WHERE [[guest_key]] IN (SELECT [[value]] FROM json_each({:guests}))`).
		Bind(dbx.Params{"workspaceId": workspaceID, "guests": string(encoded)}).Column(&shared); err != nil || len(shared) == 0 {
		return response, err
	}
	if encoded, err = json.Marshal(shared); err != nil {
		return response, err
	}
	links := []guestWebLink{}
	if err := app.DB().NewQuery(`
		SELECT [[link]].[[id]] AS [[link_id]], COALESCE([[site]].[[id]], '') AS [[site_id]], [[link]].[[workspace_id]],
			[[link]].[[root_page_id]], [[link]].[[root_container_id]], [[link]].[[source_revision]], [[link]].[[expires_at]], [[link]].[[web_enabled]],
			(SELECT json_group_array([[shown]].[[page_id]]) FROM {{leafen_public_share_graph_memberships}} [[shown]]
				WHERE [[shown]].[[share_link_id]] = [[link]].[[id]] AND [[shown]].[[source_revision]] = [[link]].[[source_revision]]
					AND [[shown]].[[page_id]] != [[link]].[[root_page_id]]
					AND [[shown]].[[page_id]] IN (SELECT [[value]] FROM json_each({:shared}))) AS [[shows]]
		FROM {{leafen_public_share_links}} [[link]]
		LEFT JOIN {{leafen_public_sites}} [[site]] ON [[site]].[[share_link_id]] = [[link]].[[id]] AND [[site]].[[published]] = 1
			AND [[site]].[[workspace_id]] = [[link]].[[workspace_id]] AND [[site]].[[root_page_id]] = [[link]].[[root_page_id]]
			AND [[site]].[[root_container_id]] = [[link]].[[root_container_id]]
		WHERE [[link]].[[workspace_id]] = {:workspaceId} AND [[link]].[[enabled]] = 1
			AND ([[link]].[[web_enabled]] = 1 OR [[site]].[[id]] IS NOT NULL)
		ORDER BY [[link]].[[id]]`).
		Bind(dbx.Params{"workspaceId": workspaceID, "shared": string(encoded)}).All(&links); err != nil {
		return response, err
	}
	roots := make([]string, 0, len(links))
	for _, link := range links {
		roots = append(roots, link.RootPageID)
	}
	above, err := loadPagesAccessAncestorIDs(app, workspaceID, roots)
	if err != nil {
		return response, err
	}
	isShared := make(map[string]bool, len(shared))
	for _, pageID := range shared {
		isShared[pageID] = true
	}
	open := map[[2]string]bool{}
	for _, link := range links {
		link.WebEnabled = link.WebEnabled && !publicVisibilityExpired(link.ExpiresAt, now)
		if !link.WebEnabled && link.SiteID == "" {
			continue
		}
		pages, err := link.opens(app, slices.ContainsFunc(above[link.RootPageID], func(pageID string) bool { return isShared[pageID] }))
		if err != nil {
			return response, err
		}
		for _, page := range pages {
			open[page] = true
		}
		if len(pages) == 0 || len(response.WebLinks) == maxGuestLeftOpenLinks {
			continue
		}
		view, err := guestWebLinkView(app, readerID, link)
		if err != nil {
			return response, err
		}
		response.WebLinks = append(response.WebLinks, view)
	}
	response.WebPages = len(open)
	return response, nil
}

// opens is what the link opens of the shared pages it shows and, asked for
// its own page too, of that: each page by its ID, a database shown alone by
// its page's and its own.
func (link guestWebLink) opens(app core.App, own bool) ([][2]string, error) {
	shows := []string{}
	if err := json.Unmarshal([]byte(link.Shows), &shows); err != nil {
		return nil, err
	}
	asks := map[[2]string][]string{}
	for _, pageID := range shows {
		asks[[2]string{pageID}] = []string{pageID}
	}
	if own {
		asks[[2]string{link.RootPageID, link.RootContainerID}] = nil
	}
	opened := [][2]string{}
	for page, asked := range asks {
		_, err := authorizePublicVisibilityPages(app, link.storedPublicShareAuthority, asked)
		if err == nil {
			opened = append(opened, page)
		} else if !errors.Is(err, errPublicVisibilityNotFound) {
			return nil, err
		}
	}
	return opened, nil
}

// guestWebLinkView is the link as the window lists it: its page by name where
// the reader may open it, and whether they may take it off the web.
func guestWebLinkView(app core.App, readerID string, link guestWebLink) (workspaceGuestWebLink, error) {
	view := workspaceGuestWebLink{PageID: link.RootPageID, DatabaseID: link.RootContainerID, Link: link.WebEnabled, Site: link.SiteID != ""}
	if _, err := pageAccessDespiteHold(authorizeRequestedPageRole(app, readerID, link.RootPageID, pageAccessRoleView)); storageFailure(err) {
		return view, err
	} else if err != nil {
		view.PageID, view.DatabaseID = "", ""
		return view, nil
	}
	page, err := app.FindRecordById(pagesCollection, link.RootPageID)
	if err != nil {
		return view, err
	}
	view.Title = pageTitleAsRead(app, readerID, page)
	off := false
	_, err = authorizePublicMutationFor(app, readerID, link.RootPageID, publicMutationInput{Action: publicMutationActionSetWebSharing, Enabled: &off})
	if storageFailure(err) {
		return view, err
	}
	view.Closable = err == nil
	return view, nil
}
