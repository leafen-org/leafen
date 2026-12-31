package app

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A join request is answered where it is heard of, on its line in the inbox
// (teamspace_join_request_notices.go), as a page's access request is: the
// line reads how its request stands — waiting, with the answer's buttons, or
// answered, by whom and when, there or in the teamspace's settings.

// readTeamspaceJoinRequestStates answers how the join requests named by `ids`
// stand, for those who answer them (managesTeamspace); one that isn't theirs
// to answer, or is no longer there, is left out.
func readTeamspaceJoinRequestStates(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	workspaceID := strings.TrimSpace(event.Request.PathValue("workspaceId"))
	ids := []string{}
	for _, id := range strings.Split(event.Request.URL.Query().Get("ids"), ",") {
		if id = strings.TrimSpace(id); id != "" {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 || len(ids) > teamspaceJoinRequestStatesWindow {
		return teamspaceRouteError(event, teamspaceRefused("ids names 1 to %d join requests, separated by commas", teamspaceJoinRequestStatesWindow), "join-requests", "")
	}
	response := teamspaceJoinRequestStatesResponse{WorkspaceID: workspaceID, Requests: []teamspaceJoinRequestState{}}
	err := runReadSnapshot(event.Request.Context(), event.App, func(app core.App) error {
		var err error
		response.Requests, err = teamspaceJoinRequestStates(event.Request.Context(), app, user.Id, workspaceID, ids)
		return err
	})
	if err != nil {
		return teamspaceRouteError(event, err, "join-requests", "")
	}
	return event.JSON(http.StatusOK, response)
}

func teamspaceJoinRequestStates(ctx context.Context, app core.App, readerID, workspaceID string, ids []string) ([]teamspaceJoinRequestState, error) {
	rows := []struct {
		storedTeamspaceJoinRequest
		DecidedByName     string `db:"decided_by_name"`
		TeamspaceRevision int    `db:"teamspace_revision"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[request]].*, COALESCE([[decider]].[[name]],'') AS [[decided_by_name]], [[teamspace]].[[revision]] AS [[teamspace_revision]]
		FROM (SELECT ` + teamspaceJoinRequestColumns + ` FROM {{leafen_teamspace_join_requests}}
			WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids})) AND [[workspace_id]]={:workspaceId}) [[request]]
		JOIN {{leafen_teamspaces}} [[teamspace]] ON [[teamspace]].[[id]]=[[request]].[[teamspace_id]] AND [[teamspace]].[[deleted_at]]=0
		LEFT JOIN {{users}} [[decider]] ON [[decider]].[[id]]=[[request]].[[decided_by]]
		ORDER BY [[request]].[[id]]
	`).WithContext(ctx).Bind(dbx.Params{"ids": notificationIDList(ids), "workspaceId": workspaceID}).All(&rows); err != nil {
		return nil, err
	}
	states := make([]teamspaceJoinRequestState, 0, len(rows))
	answers := map[string]bool{}
	for _, row := range rows {
		mayAnswer, known := answers[row.TeamspaceID]
		if !known {
			_, _, decision, manages, err := authorizeTeamspacePeople(app, readerID, workspaceID, row.TeamspaceID)
			if err != nil && !isPermissionDenied(err) && !errors.Is(err, errTeamspaceNotFound) {
				return nil, err
			}
			mayAnswer = err == nil && manages && !decision.MembersLocked
			answers[row.TeamspaceID] = mayAnswer
		}
		if !mayAnswer {
			continue
		}
		states = append(states, teamspaceJoinRequestState{
			ID: row.ID, TeamspaceID: row.TeamspaceID, TeamspaceRevision: row.TeamspaceRevision, Status: row.Status,
			DecidedBy: row.DecidedBy, DecidedByName: row.DecidedByName, DecidedAt: row.DecidedAt,
		})
	}
	return states, nil
}
