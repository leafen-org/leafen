package app

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A person connecting an agent may keep it to pages they choose, in the
// window that connects it: a connection text's code, a key made by hand and
// another computer's agent allowed by its code each take the pages, and
// what is made of them reaches those pages and the ones under them from its
// first moment. Narrowed only once it was made, a key read every page its
// person does until they found its page and turned them off.
//
// One kept so is an MCP token, not an agent connection, which nothing
// narrows (connection_person_rights.go): its page shows the pages and
// changes them, or turns all of them on.
//
// Between a person's choice and the trade that makes the connection, the
// pages stay with what the code, or the request allowed, gives: its row's
// workspace_ids, a list of workspace IDs, ends for one kept to pages with
// {"pages": [...]}. What can't be read as either gives nothing.

// keptToPagesRequestPrefix starts the request a connection kept to chosen
// pages is made with, before the code's or the device's own, so nothing
// reads it as an agent connection's (agentConnectionRequest).
const keptToPagesRequestPrefix = "pages:"

// reservedConnectionRequest says whether a request ID starts with a word the
// server keeps for the connections it makes itself.
func reservedConnectionRequest(requestID string) bool {
	return agentConnectionRequest(requestID) || strings.HasPrefix(requestID, keptToPagesRequestPrefix)
}

// connectionGiven is what a code or an allowed request gives: an agent
// connection's workspaces (PageIDs nil), or the one workspace and the pages
// an MCP token is kept to.
type connectionGiven struct {
	WorkspaceIDs []string
	PageIDs      []string
}

func (given connectionGiven) keptToPages() bool { return given.PageIDs != nil }

var errConnectionGivenUnread = errors.New("what the connection was given can't be read")

// stored is given as its row keeps it.
func (given connectionGiven) stored() (string, error) {
	parts := make([]any, 0, len(given.WorkspaceIDs)+1)
	for _, workspaceID := range given.WorkspaceIDs {
		parts = append(parts, workspaceID)
	}
	if given.keptToPages() {
		if len(given.WorkspaceIDs) != 1 || len(given.PageIDs) == 0 {
			return "", errConnectionGivenUnread
		}
		parts = append(parts, map[string][]string{"pages": given.PageIDs})
	}
	encoded, err := json.Marshal(parts)
	return string(encoded), err
}

// connectionGivenOf reads what a row keeps.
func connectionGivenOf(stored string) (connectionGiven, error) {
	parts, given := []json.RawMessage{}, connectionGiven{WorkspaceIDs: []string{}}
	if err := json.Unmarshal([]byte(stored), &parts); err != nil {
		return connectionGiven{}, err
	}
	for _, part := range parts {
		workspaceID := ""
		if json.Unmarshal(part, &workspaceID) == nil && workspaceID != "" {
			given.WorkspaceIDs = append(given.WorkspaceIDs, workspaceID)
			continue
		}
		kept := struct {
			Pages []string `json:"pages"`
		}{}
		if err := json.Unmarshal(part, &kept); err != nil || len(kept.Pages) == 0 || given.keptToPages() {
			return connectionGiven{}, errConnectionGivenUnread
		}
		given.PageIDs = kept.Pages
	}
	if given.keptToPages() && len(given.WorkspaceIDs) != 1 {
		return connectionGiven{}, errConnectionGivenUnread
	}
	return given, nil
}

// connection is what the trade of it makes a connection with: an agent
// connection, whose workspaces are its person's as it is made, or a token
// kept to its pages.
func (given connectionGiven) connection(requestID, clientName, lifetime string) mcpConnectionInput {
	input := mcpConnectionInput{RequestID: requestID, ClientName: clientName, ExpiresIn: lifetime}
	if given.keptToPages() {
		input.RequestID, input.WorkspaceIDs, input.PageIDs = keptToPagesRequestPrefix+requestID, given.WorkspaceIDs, given.PageIDs
	}
	return input
}

// connectionKeptToPages is what a person's choice of pages gives: the pages,
// each one they open, and their one workspace — workspaceID, or with "" the
// first page's.
func connectionKeptToPages(app core.App, ownerID, workspaceID string, chosen []string) (connectionGiven, error) {
	pageIDs := uniqueNonemptyStrings(chosen)
	switch {
	case len(pageIDs) == 0:
		return connectionGiven{}, refusedFor(http.StatusBadRequest, errorCodeMCPTokenInvalid,
			"pageIds names no page: choose the pages this connection is kept to, or leave pageIds out for every page its person reads.",
			apiErrorField{Name: "pageIds", Problem: "it names no page"})
	case len(pageIDs) > mcpTokenMostPages:
		return connectionGiven{}, refusedFor(http.StatusBadRequest, errorCodeMCPTokenInvalid,
			mcpTokenTooManyPages(len(pageIDs))+", or leave pageIds out for every page its person reads.",
			apiErrorField{Name: "pageIds", Problem: "more pages than a key is kept to"})
	}
	if workspaceID == "" {
		page, err := authorizePage(app, ownerID, pageIDs[0], permissionWorkspaceRead)
		if err != nil && !isPermissionDenied(err) {
			return connectionGiven{}, err
		}
		if err == nil {
			workspaceID = page.Workspace.WorkspaceID
		}
	}
	if err := mcpTokenPagesOpen(app, ownerID, pageIDs, []string{workspaceID}); err != nil {
		return connectionGiven{}, err
	}
	return connectionGiven{WorkspaceIDs: []string{workspaceID}, PageIDs: pageIDs}, nil
}

// connectionReachesAsGiven says whether a connection already reaches what a
// code or an allowed request gives and, for one kept to pages, nothing more:
// a connection reaching every page doesn't stand in for one its person kept
// to some, nor one kept to some for the whole.
func connectionReachesAsGiven(key userKeyAuthority, reached []string, given connectionGiven) bool {
	if key.PagesNarrowed != given.keptToPages() {
		return false
	}
	for _, workspaceID := range given.WorkspaceIDs {
		if !slices.Contains(reached, workspaceID) {
			return false
		}
	}
	return !given.keptToPages() || !key.AllWorkspaces && samePages(key.PageIDs, given.PageIDs)
}

// samePages says whether two choices name the same pages, in any order.
func samePages(one, other []string) bool {
	return slices.Equal(slices.Sorted(slices.Values(one)), slices.Sorted(slices.Values(other)))
}
