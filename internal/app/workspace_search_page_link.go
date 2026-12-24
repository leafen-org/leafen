package app

import (
	"net/url"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A link to a page put in the search window finds that page alone, whatever
// words its address is made of: "http", a port and the digits of an ID found
// pages of their own (page=<ID>, which the window reads out of the link by
// the server's addresses it knows, searchPageLink.ts). The page goes through
// everything a search's matches go through — it is live, the filters hold
// it, its reader opens it — so that a link to a page they may not see
// answers what a link to no page does.

// searchedPageID is the page a search's link names: its address's last part
// as every link's (pageLinkPartID), a database of its own by the page it
// opens at.
func searchedPageID(app core.App, part string) (string, error) {
	id, err := pageLinkPartID(app, part)
	if err != nil {
		return "", err
	}
	return nativeDatabasePage(app, id, false), nil
}

// searchedPageOf reads the page a search is for, "" for one by its words.
func searchedPageOf(values url.Values) (string, error) {
	part := strings.TrimSpace(values.Get("page"))
	if len(part) > maxWorkspacePermissionIdentifierLength {
		return "", refuse(errWorkspaceSearchFilterInvalid, "page is an ID over %d characters", maxWorkspacePermissionIdentifierLength)
	}
	return part, nil
}

// workspaceSearchPageAlone gives a search its one match, once.
func workspaceSearchPageAlone(pageID string) func(workspaceSearchCandidate, int) ([]workspaceSearchCandidate, workspaceSearchCandidate, bool, error) {
	return func(after workspaceSearchCandidate, _ int) ([]workspaceSearchCandidate, workspaceSearchCandidate, bool, error) {
		if after.PageID == pageID {
			return nil, after, false, nil
		}
		found := workspaceSearchCandidate{PageID: pageID}
		return []workspaceSearchCandidate{found}, found, true, nil
	}
}
