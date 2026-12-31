package app

import (
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The person's answer to an agent's request to connect
// (mcp_device_connections.go): what allowing it gives, checked before they
// are asked, and their answer kept with its record in the audit.

// mcpDevicePlan is what the person allows: an agent connection as whom, in
// all their workspaces (connection_person_rights.go), as they are when asked,
// with the key's life they chose on Leafen's screen ("" for the default;
// one asked in the conversation takes the default) — or, with the pages they
// chose there, a key kept to those (mcp_connection_given_pages.go).
type mcpDevicePlan struct {
	OwnerID      string
	WorkspaceIDs []string
	PageIDs      []string
	Lifetime     string
}

// given is what the plan's connection is given.
func (plan mcpDevicePlan) given() connectionGiven {
	return connectionGiven{WorkspaceIDs: append([]string{}, plan.WorkspaceIDs...), PageIDs: plan.PageIDs}
}

// checkMCPDevicePlan refuses now, where the person hears it, what the
// connection's making would refuse.
func checkMCPDevicePlan(app core.App, request mcpDeviceConnection, plan mcpDevicePlan) error {
	now := time.Now().UnixMilli()
	expiresAt, err := mcpTokenExpiry(app, plan.WorkspaceIDs, now, plan.Lifetime)
	if err != nil {
		return err
	}
	planned := plan.given().connection("device:"+request.ID, request.ClientName, plan.Lifetime)
	planned.WorkspaceIDs = plan.WorkspaceIDs
	if err := authorizeManualMCPCompletion(app, plan.OwnerID, "device:"+request.ID, planned, now, expiresAt); err != nil {
		return err
	}
	connections, err := countActiveMCPConnections(app, plan.OwnerID, now)
	if err != nil {
		return err
	}
	if connections >= maxActiveMCPConnectionsPerOwner {
		return errMCPConnectionCapacity
	}
	return nil
}

// decideMCPDeviceConnection keeps the person's answer to a request: passed
// on from the conversation, or on Leafen's screen; by the connection that
// asked them, if any. Allowed, it waits another ten minutes for its agent's
// poll.
func decideMCPDeviceConnection(app core.App, request mcpDeviceConnection, yes bool, plan mcpDevicePlan, byConnection, in string) error {
	// An agent disconnected as it was on its way allows nothing any more.
	if holds, err := connectionLineageHolds(app, byConnection); err != nil {
		return err
	} else if !holds {
		return errMCPDeviceConnectionMissing
	}
	now := time.Now().UnixMilli()
	status, scope, gives := "declined", "", "[]"
	if yes {
		status, scope = "approved", personConnectionScopeName
		// An empty list for someone in no workspace, whose agent uses the messenger, the drive and the apps: none at
		// all is written as null, which the column refuses.
		stored, err := plan.given().stored()
		if err != nil {
			return err
		}
		gives = stored
	}
	result, err := app.DB().NewQuery(`UPDATE {{leafen_mcp_device_connections}} SET [[status]] = {:status}, [[owner_id]] = {:owner},
		[[workspace_ids]] = {:workspaces}, [[scope]] = {:scope}, [[decided_by_connection]] = {:by}, [[decided_in]] = {:in},
		[[decided_at]] = {:now}, [[expires_at]] = {:until}, [[key_days]] = {:days}
		WHERE [[id]] = {:id} AND [[status]] = 'pending' AND [[expires_at]] > {:now}`).Bind(dbx.Params{
		"id": request.ID, "status": status, "owner": plan.OwnerID, "workspaces": gives, "scope": scope,
		"days": mcpTokenLifetimeDays[plan.Lifetime],
		"by":   byConnection, "in": in, "now": now, "until": now + mcpDeviceConnectionLifetime.Milliseconds(),
	}).Execute()
	if err != nil {
		return err
	}
	if rows, _ := result.RowsAffected(); rows != 1 {
		return errMCPDeviceConnectionMissing
	}
	recordMCPDeviceDecision(app, request, yes, plan, byConnection, in)
	return nil
}

// recordMCPDeviceDecision writes the answer in the audit of the
// organizations of the workspaces it names, or, for someone in none, in the
// server's.
func recordMCPDeviceDecision(app core.App, request mcpDeviceConnection, yes bool, plan mcpDevicePlan, byConnection, in string) {
	organizations := []string{}
	for _, workspaceID := range plan.WorkspaceIDs {
		organization := ""
		// dropped read: names the organizations the decision is recorded for; unread, that workspace's isn't named
		if err := app.DB().NewQuery(`SELECT [[organization]] FROM {{leafen_workspaces}} WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"id": workspaceID}).Row(&organization); err == nil && organization != "" && !slices.Contains(organizations, organization) {
			organizations = append(organizations, organization)
		}
	}
	action, inServer := "agent.connection.request_declined", serverAuditAgentDeclined
	if yes {
		action, inServer = "agent.connection.request_allowed", serverAuditAgentAllowed
	}
	if len(organizations) == 0 {
		if err := insertServerAuditLine(app, plan.OwnerID, inServer, request.RequestIP, appOneLine(request.ClientName, 80)); err != nil {
			app.Logger().Warn("leafen agent connection request audit failed", "request", request.ID, "error", err)
		}
	}
	metadata := map[string]any{"client": appOneLine(request.ClientName, 80), "from": request.RequestIP, "askedAt": request.CreatedAt,
		"workspaces": plan.WorkspaceIDs, "decidedIn": in, "connection": byConnection}
	if yes && plan.given().keptToPages() {
		metadata["pages"] = plan.PageIDs
	}
	for _, organizationID := range organizations {
		if err := insertOrganizationAuditEvent(app, organizationAuditEvent{
			OrganizationID: organizationID, ActorID: plan.OwnerID, Action: action, TargetType: "mcp_connection_request", TargetID: request.ID,
			Metadata: metadata,
		}); err != nil {
			app.Logger().Warn("leafen agent connection request audit failed", "request", request.ID, "error", err)
		}
	}
}
