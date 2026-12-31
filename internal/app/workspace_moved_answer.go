package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A workspace moving or moved to another server says so in one way, wherever
// it is asked: its row in GET /bootstrap carries its standing — on its way, or
// gone and where to — which every open screen reads again as it changes
// (setWorkspaceMove, workspace_look_follow.go), and a change refused for it is
// answered 423 with that standing as its cause, whatever the road and however
// the road words a refusal of its own: a page's road that the page is held
// (page_held_failure_answer.go), any other LEAFEN_WORKSPACE_MOVED or
// LEAFEN_WORKSPACE_MOVING. Before, a
// new page there was "Workspace not found.", a subpage "A page can't be
// created here.", an import no permission; the screen, which had opened the
// page already, took it for deleted, and the words written in it went.

// A change refused because its workspace moved to another server, for good, or
// is on its way there, to be made again if it stays.
const (
	errorCodeWorkspaceMoved  = "LEAFEN_WORKSPACE_MOVED"
	errorCodeWorkspaceMoving = "LEAFEN_WORKSPACE_MOVING"
)

// workspaceMoveShown is a workspace's standing as its row tells it:
// "sending" once it takes no changes for the move, "moved" with its new place,
// "" for any other.
func workspaceMoveShown(app core.App, workspaceID string) (state, to string) {
	to, fenced := workspaceMovedTo(app, workspaceID)
	if !fenced {
		return "", ""
	}
	if readWorkspaceMoveOut(app, workspaceID).State == workspaceMoveSending {
		return workspaceMoveSending, ""
	}
	return workspaceMoveMoved, to
}

// workspaceMoveTold is workspaceMoveShown to someone who has the workspace in
// their list, its people and its guests; "" to anyone else.
func workspaceMoveTold(app core.App, userID, workspaceID string) (string, string) {
	state, to := workspaceMoveShown(app, workspaceID)
	if state == "" {
		return "", ""
	}
	if _, err := authorizeWorkspace(app, userID, workspaceID, permissionWorkspaceRead); err != nil {
		// dropped read: words only; unread, the refusal keeps its own
		if guest, err := hasBootstrapGuestShare(app, userID, workspaceID); err != nil || !guest {
			return "", ""
		}
	}
	return state, to
}

// workspaceMovedMessage says a workspace takes no changes here, and where it
// takes them.
func workspaceMovedMessage(state, to string) string {
	if state == workspaceMoveSending {
		return "This workspace is moving to another server; it takes no changes here meanwhile."
	}
	return "This workspace moved to another server, " + to + "; it takes no changes here. Make them there."
}

// movedWorkspaceFailureAnswer is the answer to a change refused in a workspace
// moving or moved to another server, told to someone who may open the
// workspace; the answer as it was otherwise.
func movedWorkspaceFailureAnswer(event *core.RequestEvent, status int, code, message string) (int, string, string) {
	if event == nil || event.Request == nil || event.Auth == nil || !movedWorkspaceRefusal(status, code) ||
		requestReads(event.Request) || movedWorkspaceTakes(event.Request) {
		return status, code, message
	}
	workspaceID := ""
	for _, id := range failureWorkspaces(event) {
		if _, moved := workspaceMovedTo(event.App, id); moved {
			workspaceID = id
			break
		}
	}
	if workspaceID == "" {
		return status, code, message
	}
	state, to := workspaceMoveTold(event.App, event.Auth.Id, workspaceID)
	if state == "" {
		return status, code, message
	}
	cause := pageBusyWorkspaceMoved
	code = errorCodeWorkspaceMoved
	if state == workspaceMoveSending {
		cause, code = pageBusyWorkspaceSending, errorCodeWorkspaceMoving
	}
	apiErrorAbout(event, &apiErrorTarget{Kind: "workspace", ID: workspaceID})
	apiErrorBecause(event, "", cause)
	return http.StatusLocked, code, workspaceMovedMessage(state, to)
}

// movedWorkspaceRefusal reports whether a failure is one a decision that
// refuses a change makes, in the words of the road that asked: no permission,
// or that what it is made in isn't there.
func movedWorkspaceRefusal(status int, code string) bool {
	switch status {
	case http.StatusForbidden:
		return code == errorCodePermissionDenied
	case http.StatusNotFound:
		return strings.HasSuffix(code, "_NOT_FOUND") && code != errorCodeAPIRouteNotFound
	case http.StatusConflict:
		return code == errorCodePageCreateParentConflict
	}
	return false
}

// movedWorkspaceTakes reports whether a road still does its work in a moved
// workspace, so a refusal of its own stays as it is: the workspace deleted or
// exported, its move, what is public in it turned off, and what a person keeps
// of a page for themselves.
func movedWorkspaceTakes(request *http.Request) bool {
	path := request.URL.Path
	return request.Method == http.MethodDelete && strings.HasPrefix(path, apiRoot+"/workspaces/") && strings.Count(path, "/") == strings.Count(apiRoot, "/")+2 ||
		strings.Contains(path, "/move-out") || strings.Contains(path, "/move-in") || strings.Contains(path, "/exports") ||
		strings.Contains(path, "/public-mutations") || failureRoadRole(request) == pageAccessRoleView
}

// failureWorkspaces are the workspaces a refused change is in: the one its
// address names, those its body does, those of the pages either names, and
// that of the request for access it decides.
func failureWorkspaces(event *core.RequestEvent) []string {
	named := []string{strings.TrimSpace(event.Request.PathValue("workspaceId"))}
	pages := []string{failurePageAddress(event)}
	body := struct {
		WorkspaceID            string `json:"workspaceId"`
		DestinationWorkspaceID string `json:"destinationWorkspaceId"`
		TargetWorkspaceID      string `json:"targetWorkspaceId"`
		ParentID               string `json:"parentId"`
		ParentPageID           string `json:"parentPageId"`
		PageID                 string `json:"pageId"`
		DestinationPageID      string `json:"destinationPageId"`
		TargetPageID           string `json:"targetPageId"`
	}{}
	if raw := failureBody(event); len(raw) > 0 && json.Unmarshal(raw, &body) == nil {
		named = append(named, body.WorkspaceID, body.DestinationWorkspaceID, body.TargetWorkspaceID)
		pages = append(pages, body.ParentID, body.ParentPageID, body.PageID, body.DestinationPageID, body.TargetPageID)
	}
	found := func(query, id string) bool {
		if id = strings.TrimSpace(id); id == "" {
			return true
		}
		workspaceID := ""
		err := event.App.DB().NewQuery(query).Bind(dbx.Params{"id": id}).Row(&workspaceID)
		named = append(named, workspaceID)
		return err == nil || errors.Is(err, sql.ErrNoRows)
	}
	for _, pageID := range pages {
		if !found(`SELECT [[workspace]] FROM {{leafen_pages}} WHERE [[id]] = {:id}`, pageID) {
			return nil
		}
	}
	if !found(`SELECT [[workspace_id]] FROM {{leafen_access_requests}} WHERE [[id]] = {:id}`, event.Request.PathValue("requestId")) {
		return nil
	}
	return slices.DeleteFunc(named, func(id string) bool { return id == "" })
}

// failureBody is a request's JSON body as its road read it whole, nil for any
// other (api_error_form.go keeps it).
func failureBody(event *core.RequestEvent) []byte {
	kept, keeps := event.Get(apiBodyKeptKey).(*apiBodyKept)
	if !keeps || !kept.ended || len(kept.read) > apiErrorBodyBytes || !apiBodySentAsJSON(event.Request) {
		return nil
	}
	return kept.read
}

// notionWorkspaceMovedSaid is the public API's answer to a change refused in
// a connection's workspace that moved to another server, or is on its way
// there: 403 restricted_resource saying where, or 409 conflict_error while it
// may still stay; "" for any other refusal. The connection's token is good and
// still reads there, so it is never said to be invalid, nor the change to go
// through when tried again.
func notionWorkspaceMovedSaid(event *core.RequestEvent, status int, cause error) (int, string, string) {
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusConflict:
	default:
		if busy := pageHeldRefusal(cause); busy != pageBusyWorkspaceMoved && busy != pageBusyWorkspaceSending {
			return 0, "", ""
		}
	}
	if event.Request == nil || requestReads(event.Request) {
		return 0, "", ""
	}
	identity, ok, err := notionPublicAPIBearerFromRequest(event)
	// dropped read: words only; unread, the refusal is told as it was
	if err != nil || !ok {
		return 0, "", ""
	}
	state, to := workspaceMoveShown(event.App, identity.WorkspaceID)
	switch state {
	case "":
		return 0, "", ""
	case workspaceMoveSending:
		return http.StatusConflict, "conflict_error", workspaceMovedMessage(state, to)
	}
	return http.StatusForbidden, notionErrorRestrictedResource, workspaceMovedMessage(state, to)
}
