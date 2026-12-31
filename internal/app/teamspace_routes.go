package app

import (
	"errors"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func registerTeamspaceRoutes(event *core.ServeEvent, roomInvalidator workspaceRoomInvalidator) {
	event.Router.GET(apiRoot+teamspaceSnapshotPath, readTeamspaceSnapshot)
	event.Router.GET(apiRoot+teamspaceManagementPath, readTeamspaceManagement)
	event.Router.GET(apiRoot+teamspaceJoinRequestsPath, readTeamspaceJoinRequestStates)
	event.Router.POST(apiRoot+teamspaceMutationPath, func(request *core.RequestEvent) error {
		return mutateTeamspace(request, roomInvalidator)
	}).Bind(requestBodyLimit(teamspaceMutationMaxBodyBytes))
	event.Router.POST(apiRoot+teamspacePageConversionPath, func(request *core.RequestEvent) error {
		return convertPageToTeamspace(request, roomInvalidator)
	}).Bind(requestBodyLimit(teamspaceMutationMaxBodyBytes))
}

func readTeamspaceSnapshot(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	workspaceID := strings.TrimSpace(event.Request.PathValue("workspaceId"))
	query := event.Request.URL.Query()
	read := readTeamspaceSnapshotState
	if strings.TrimSpace(query.Get("archived")) == "true" {
		read = readArchivedTeamspaceSnapshotState
	} else if strings.TrimSpace(query.Get("table")) == "true" {
		read = readTeamspaceTableSnapshotState
	}
	response, err := read(event.Request.Context(), event.App, user.Id, workspaceID,
		strings.TrimSpace(query.Get("cursor")))
	if err != nil {
		return teamspaceRouteError(event, err, "snapshot", "")
	}
	return event.JSON(http.StatusOK, response)
}

func readTeamspaceManagement(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	query := event.Request.URL.Query()
	workspaceID := strings.TrimSpace(event.Request.PathValue("workspaceId"))
	teamspaceID := strings.TrimSpace(event.Request.PathValue("teamspaceId"))
	if words := strings.TrimSpace(query.Get("principalQuery")); words != "" {
		response, err := readTeamspacePrincipalsNamed(event.Request.Context(), event.App, user.Id, workspaceID, teamspaceID, words)
		if err != nil {
			return teamspaceRouteError(event, err, "management", "")
		}
		return event.JSON(http.StatusOK, response)
	}
	response, err := readTeamspaceManagementState(
		event.Request.Context(), event.App, user.Id, workspaceID, teamspaceID,
		strings.TrimSpace(query.Get("memberCursor")), strings.TrimSpace(query.Get("requestCursor")),
		strings.TrimSpace(query.Get("principalCursor")),
	)
	if err != nil {
		return teamspaceRouteError(event, err, "management", "")
	}
	return event.JSON(http.StatusOK, response)
}

func mutateTeamspace(event *core.RequestEvent, roomInvalidator workspaceRoomInvalidator) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	input := teamspaceMutationInput{}
	if err := event.BindBody(&input); err != nil {
		return teamspaceRouteError(event, bodyRefusal(errTeamspaceInvalid, "teamspace change", err), "mutation-input", "")
	}
	workspaceID := strings.TrimSpace(event.Request.PathValue("workspaceId"))
	// An agent's change that opens again what was kept from being published asks its person (agent_page_opening_ask.go).
	if asked, err := askBeforeOpening(event, func() (pageOpening, error) {
		return teamspaceMutationOpening(event.App, user.Id, workspaceID, input)
	}); asked {
		return err
	}
	response, fresh, err := executeTeamspaceMutationAsked(event.Request.Context(), event.App, roomInvalidator, user.Id, workspaceID, input, askAsMade(event))
	if errors.Is(err, errUserKeyAsked) {
		return nil
	}
	// A change refused to one who sees the teamspace says why (teamspace_member_change_refusal.go).
	if refusal := teamspaceChangeRefusal(event.App, user.Id, workspaceID, input, err); refusal.code != "" {
		if refusal.field != "" {
			apiErrorAboutOnly(event, nil, apiErrorField{Name: refusal.field, Problem: refusal.problem})
		}
		return apiError(event, refusal.status, refusal.code, refusal.message)
	}
	if err != nil {
		return teamspaceRouteError(event, err, "mutation", input.Action)
	}
	status := http.StatusOK
	if response.PublicationPending {
		status = http.StatusAccepted
	} else if fresh && response.Action == teamspaceActionCreate {
		status = http.StatusCreated
	}
	return event.JSON(status, response)
}

// teamspaceRouteError answers a refused teamspace read or change; a change
// names its action, which says where its revision is read again.
func teamspaceRouteError(event *core.RequestEvent, err error, stage, action string) error {
	switch {
	case errors.Is(err, errTeamspaceInvalid):
		// Each field at fault with why, as the share window's are.
		if fields := refusalFields(err); len(fields) > 0 {
			apiErrorAbout(event, nil, fields...)
		}
		return apiError(event, http.StatusBadRequest, errorCodeTeamspaceInvalid, refusalMessage("Check the teamspace request.", refusalReason(err)))
	case errors.Is(err, errTeamspaceNotFound), isPermissionDenied(err):
		return apiError(event, http.StatusNotFound, errorCodeTeamspaceNotFound, "Teamspace not found.")
	case errors.Is(err, errTeamspaceRequestIDReused):
		return apiError(event, http.StatusConflict, errorCodeTeamspaceRequestIDReused, "This request was already used for a different change.")
	case errors.Is(err, errTeamspacePrivateDefault):
		return apiError(event, http.StatusConflict, errorCodeTeamspacePrivateDefault,
			"An invite-only teamspace can't be the default teamspace, which holds every member.")
	case errors.Is(err, errTeamspaceDefaultMember):
		return apiError(event, http.StatusConflict, errorCodeTeamspaceDefaultMember, teamspaceDefaultMemberMessage)
	case errors.Is(err, errTeamspaceDefaultRequired) && strings.TrimSpace(action) == teamspaceActionRestore:
		// The way back said with the refusal: an archived teamspace comes back once another is a default.
		return apiError(event, http.StatusConflict, errorCodeTeamspaceDefaultRequired,
			"Restoring this teamspace needs a default teamspace that isn't archived: make another teamspace a default first, then restore it.")
	case errors.Is(err, errTeamspaceDefaultRequired):
		return apiError(event, http.StatusConflict, errorCodeTeamspaceDefaultRequired,
			"A workspace keeps at least one default teamspace.")
	case errors.Is(err, errTeamspaceLastOwner):
		return apiError(event, http.StatusConflict, errorCodeTeamspaceLastOwner, "A teamspace keeps at least one owner.")
	case errors.Is(err, errTeamspaceConflict):
		return apiError(event, http.StatusConflict, errorCodeTeamspaceConflict, teamspaceConflictMessage(err, strings.TrimSpace(action)))
	case errors.Is(err, errOrganizationSharingSecurityBlocked):
		return writeSharingSecurityBlockedError(event)
	case isSQLiteBusyError(err):
		return apiErrorWithCause(event, http.StatusServiceUnavailable, errorCodeTeamspaceDatabaseBusy,
			"The teamspace store is busy. Try again.", "teamspace", stage, errorCodeTeamspaceDatabaseBusy, err)
	default:
		return apiErrorWithCause(event, http.StatusServiceUnavailable, errorCodeTeamspaceStorageUnavailable,
			"The teamspace store is unavailable.", "teamspace", stage, errorCodeTeamspaceStorageUnavailable, err)
	}
}
