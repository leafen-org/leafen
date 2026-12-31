package app

import (
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Whom an item can be sent to: the workspace's owner and members, of those
// its sender is shown as a person picker shows them.

// rowSendMembers are a window of the workspace's people — its owner and
// members — whom the sender is shown (workspacePeopleShown), by the name they
// go by (their email when they have none, to a sender shown it), from after on; only, when given, is
// the one person asked for. Someone the sender isn't shown is no one to them,
// here as in the refusals: nothing tells they are there.
func rowSendMembers(app core.App, workspaceID, only string, shown shownPeople, after textIDCursor, limit int) ([]rowSendTargetWire, error) {
	workspace, err := app.FindRecordById(workspacesCollection, workspaceID)
	if err != nil {
		return nil, err
	}
	params := dbx.Params{
		"ownerId": workspacePermissionOwnerID(workspace), "workspaceId": workspaceID, "only": only, "limit": limit,
		// Who is shown everyone is shown their addresses too (readerEmails).
		"addressed": shown.everyone,
	}
	kept, err := shown.keptSQL("[[id]]", params)
	if err != nil {
		return nil, err
	}
	targets := []rowSendTargetWire{}
	for {
		params["afterName"], params["afterId"] = after.At, after.ID
		window, err := readRowSendMembers(app, kept, params)
		if err != nil {
			return nil, err
		}
		for _, target := range window {
			after = textIDCursor{At: target.Name, ID: target.UserID}
			if named, err := shown.names(app, target.UserID); err != nil {
				return nil, err
			} else if named && len(targets) < limit {
				targets = append(targets, target)
			}
		}
		if len(window) < limit || len(targets) == limit {
			return targets, nil
		}
	}
}

func readRowSendMembers(app core.App, kept string, params dbx.Params) ([]rowSendTargetWire, error) {
	people := []struct {
		ID   string `db:"id"`
		Name string `db:"name"`
	}{}
	err := app.DB().NewQuery(`
		SELECT [[id]], [[name]] FROM (
			SELECT [[user]].[[id]], COALESCE(` + accountNameShownSQL("user", "{:addressed}") + `, '') AS [[name]]
			FROM {{users}} [[user]]
			WHERE [[user]].[[id]] = {:ownerId} OR [[user]].[[id]] IN (
				SELECT [[user_id]] FROM {{leafen_workspace_memberships}} WHERE [[workspace_id]] = {:workspaceId}))
		WHERE ({:only} = '' OR [[id]] = {:only})` + kept + `
			AND ({:afterId} = '' OR [[name]] > {:afterName} OR ([[name]] = {:afterName} AND [[id]] > {:afterId}))
		ORDER BY [[name]], [[id]] LIMIT {:limit}
	`).Bind(params).All(&people)
	targets := make([]rowSendTargetWire, 0, len(people))
	for _, person := range people {
		targets = append(targets, rowSendTargetWire{UserID: person.ID, Name: person.Name})
	}
	return targets, err
}

// readRowSendTargets answers whom an item can be sent to, to whoever may
// send it: the list names the workspace's people, which someone who only
// reads the item, a guest among them, isn't told by it.
func readRowSendTargets(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	item, err := authorizeDatabaseRowPage(event.App, user.Id, strings.TrimSpace(event.Request.PathValue("rowId")), permissionWorkspaceWrite)
	if err != nil {
		return rowSendError(event, err, "item")
	}
	properties, err := rowSendProperties(event.App, user.Id, item.DataSourceID)
	if err != nil {
		return rowSendError(event, err, "properties")
	}
	after, err := decodeTextIDCursor(event.Request.URL.Query().Get("cursor"))
	if err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeRowSendInvalid, "Give the nextCursor of the last list, or none to start.")
	}
	shown, err := workspacePeopleShown(event.App, user.Id, item.WorkspaceID)
	if err != nil {
		return rowSendError(event, err, "shown")
	}
	targets, err := rowSendMembers(event.App, item.WorkspaceID, "", shown, after, rowSendTargetsWindow+1)
	if err != nil {
		return rowSendError(event, err, "members")
	}
	next := ""
	if len(targets) > rowSendTargetsWindow {
		targets = targets[:rowSendTargetsWindow]
		next = encodeTextIDCursor(targets[len(targets)-1].Name, targets[len(targets)-1].UserID)
	}
	role, err := databaseRowPageAccessRole(event.App, user.Id, item)
	if err != nil {
		return rowSendError(event, err, "role")
	}
	// A key's send shares nothing (sendRow).
	_, keyed := userKeyOf(event)
	giving, err := readRowSendGiving(event.App, item, role >= pageAccessRoleFullAccess && !keyed)
	if err != nil {
		return rowSendError(event, err, "giving")
	}
	for index := range targets {
		reach, err := databaseRowPageAccessRole(event.App, targets[index].UserID, item)
		if err != nil {
			return rowSendError(event, err, "reach")
		}
		targets[index].CanSee = reach >= pageAccessRoleView
		if err := giving.tell(event.App, item.RowID, properties, reach, &targets[index]); err != nil {
			return rowSendError(event, err, "opens")
		}
	}
	return event.JSON(http.StatusOK, rowSendTargetsResponse{
		Properties: properties, Targets: targets, CanShare: role >= pageAccessRoleFullAccess, NextCursor: next,
	})
}
