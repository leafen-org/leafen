package app

import (
	"net/http"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// listAuthSessions answers the browsers and devices the person is logged in
// on, the last used first.
func listAuthSessions(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	rows := []storedAuthSession{}
	err := event.App.DB().NewQuery(`
		SELECT [[id]], [[owner_id]], [[user_agent]], [[ip]], [[expires_at]],
			[[revoked_at]], [[created_at]], ` + authSessionLastUsedSQL + ` AS [[last_used_at]], ` + authSessionSecondFactorSQL + ` AS [[second_factor]],
			[[sign_in_method]]
		FROM {{leafen_auth_sessions}}
		WHERE [[owner_id]] = {:ownerId} AND [[revoked_at]] = 0 AND [[expires_at]] > {:now} AND ` + signInArrivedSQL + `
		ORDER BY ` + authSessionLastUsedSQL + ` DESC, [[id]] DESC
		LIMIT {:limit}
	`).Bind(dbx.Params{
		"ownerId": user.Id, "now": time.Now().UTC().UnixMilli(), "limit": authSessionLimit + 1,
	}).All(&rows)
	if err != nil || len(rows) > authSessionLimit {
		return apiErrorWithCause(
			event, http.StatusInternalServerError, errorCodeAuthSessionListFailed,
			"Couldn't load the login sessions.", diagnosticOperation(event),
			"session-list", "SESSION_AUTHORITY_READ_FAILED", err,
		)
	}
	sortAuthSessionsByUse(rows)
	currentID := currentBrowserSessionID(event)
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	by, err := connectedByAgents(event.App, authSessionsTable, ids, "")
	if err != nil {
		return browserSessionAPIError(event, err)
	}
	result := make([]authSessionResponse, 0, len(rows))
	for _, row := range rows {
		result = append(result, authSessionResponse{
			ID:         row.ID,
			CreatedAt:  time.UnixMilli(row.CreatedAt).UTC().Format(time.RFC3339Nano),
			LastUsedAt: time.UnixMilli(row.LastUsedAt).UTC().Format(time.RFC3339Nano),
			UserAgent:  row.UserAgent,
			IP:         row.IP,
			// A container's gateway: the person's address was hidden (container_gateway_address.go).
			AddressHidden: clientAddressHidden(row.IP),
			Country:       deviceCountry(row.IP),
			Current:       row.ID == currentID,
			SecondFactor:  row.SecondFactor,
			Registered:    row.SignInMethod == authSessionMethodDevice,
			// The agent that allowed it, where one did (mcp_connection_let_in.go).
			ConnectedBy: by[row.ID],
		})
	}
	return event.JSON(http.StatusOK, result)
}
