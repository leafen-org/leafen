package app

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
)

// The agents that reach a page, as its share window's "고급" names them:
// the workspace's apps with access to it, the connections given it or a page
// above it, and the reader's own agents, tokens and apps, each with whether
// it reaches everything it may or only chosen pages. The window counted the
// apps shared with the page itself alone, and told people keeping a page to
// themselves that no agent could reach what three of them read and changed.
//
// Whose agents the others who read the page use is theirs: the window says
// that they read it too, and names none. An app is told to whoever reads
// the page's people, among whom it is, and a connection to whoever edits the
// page, as its "연결" menu tells it (authorizePageAppConnections); for anyone
// else connectedHidden says they aren't named.

const (
	pageAgentKindApp        = "app"
	pageAgentKindConnection = "connection"
	pageAgentKindMine       = "mine"

	pageAgentReachesAll    = "all"
	pageAgentReachesChosen = "chosen"
)

func readPageAgents(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	pageID := strings.TrimSpace(event.Request.PathValue("pageId"))
	authorization, err := authorizePublicMutationReader(event.App, user.Id, pageID)
	if authorization, err = sharingToRead(event.App, user.Id, pageID, pageAccessRoleView, authorization, err); err != nil {
		return publicMutationRouteError(event, err, "page-agents-authorization")
	}
	response, err := loadPageAgents(event.Request.Context(), event.App, authorization)
	if err != nil {
		return publicMutationRouteError(event, err, "page-agents-read")
	}
	return event.JSON(http.StatusOK, response)
}

func loadPageAgents(ctx context.Context, app core.App, authorization pageAuthorization) (publicMutationPageAgents, error) {
	readerID, page := authorization.Workspace.PrincipalID, authorization.Page
	response := publicMutationPageAgents{Agents: []publicMutationPageAgent{}}
	_, _, err := authorizePageAppConnections(app, readerID, page.Id)
	_, err = sharingToRead(app, readerID, page.Id, pageAccessRoleEdit, authorization, err)
	edits := err == nil
	if storageFailure(err) {
		return response, err
	}
	seesPeople, _, err := publicMutationReaderSeesPeople(app, authorization)
	if err != nil {
		return response, err
	}
	if edits || seesPeople {
		if response.Agents, err = pageAppAgents(app, authorization); err != nil {
			return response, err
		}
	}
	if edits {
		connections, err := loadPageNotionConnections(app, readerID, authorization.Workspace.WorkspaceID, page)
		if err != nil {
			return response, err
		}
		for _, connection := range connections {
			if connection.Reach != "none" {
				response.Agents = append(response.Agents, publicMutationPageAgent{ID: connection.GrantID, Name: connection.Name,
					Kind: pageAgentKindConnection, Reaches: pageAgentReachesChosen, FromAbove: connection.Reach == "parent",
					CreatorName: connection.CreatorName})
			}
		}
	} else {
		response.ConnectedHidden = true
	}
	mine, err := readersAgentsOnPage(ctx, app, authorization)
	response.Agents = append(response.Agents, mine...)
	return response, err
}

// pageAppAgents are the workspace's installed apps, each an account of its
// own, that open the page: by a share of it or of a page above, or, for one
// that is a member, as the workspace's members do.
func pageAppAgents(app core.App, authorization pageAuthorization) ([]publicMutationPageAgent, error) {
	accounts := []struct {
		AppID  string `db:"app_id"`
		UserID string `db:"user_id"`
		Role   string `db:"role"`
		Name   string `db:"name"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[account]].[[app_id]], [[account]].[[user_id]], [[account]].[[role]], [[user]].[[name]]
		FROM {{leafen_integration_accounts}} [[account]] JOIN {{users}} [[user]] ON [[user]].[[id]]=[[account]].[[user_id]]
		WHERE [[account]].[[workspace_id]]={:workspaceId} AND [[account]].[[removed_at]]=0
		ORDER BY [[account]].[[created]],[[account]].[[user_id]]
	`).Bind(dbx.Params{"workspaceId": authorization.Workspace.WorkspaceID}).All(&accounts); err != nil {
		return nil, err
	}
	agents := make([]publicMutationPageAgent, 0, len(accounts))
	if len(accounts) == 0 {
		return agents, nil
	}
	connected, err := loadPageAppConnections(app, authorization.Workspace.WorkspaceID, authorization.Page.Id)
	if err != nil {
		return nil, err
	}
	for _, each := range accounts {
		role, err := pageAccessRoleOf(app, each.UserID, authorization.Page.Id)
		if err != nil {
			return nil, err
		}
		if role == pageAccessRoleNone {
			continue
		}
		agent := publicMutationPageAgent{ID: each.AppID, Name: each.Name, Kind: pageAgentKindApp, UserID: each.UserID,
			Role: publicMutationRoleFor(role), Reaches: pageAgentReachesAll}
		if each.Role == integrationRoleGuest {
			agent.Reaches = pageAgentReachesChosen
			agent.FromAbove = !slices.ContainsFunc(connected, func(share publicMutationAppConnection) bool {
				return share.PrincipalID == each.UserID
			})
		}
		agents = append(agents, agent)
	}
	return agents, nil
}

// readersAgentsOnPage are the reader's own that reach the page now: their
// agents and tokens let into its workspace, held to nothing or to pages it
// is among or under, and the apps they let work with their pages. One that
// ended, is to connect again, or is refused in the workspace reaches nothing
// there.
func readersAgentsOnPage(ctx context.Context, app core.App, authorization pageAuthorization) ([]publicMutationPageAgent, error) {
	readerID, workspaceID := authorization.Workspace.PrincipalID, authorization.Workspace.WorkspaceID
	agents, held, apps := []publicMutationPageAgent{}, []any{}, []mcpConnectionListApp{}
	for cursor := ""; ; {
		listed, err := loadMCPConnectionListPage(app, readerID, cursor, mcpConnectionListMaximumPageSize)
		if err != nil {
			return nil, err
		}
		apps = append(apps, listed.Apps...)
		for _, connection := range listed.Connections {
			if connection.Status != "active" || connection.Reconnect ||
				!slices.ContainsFunc(connection.Workspaces, func(workspace mcpConnectionListWorkspace) bool {
					return workspace.ID == workspaceID && !workspace.Blocked && workspace.KeyRefusal == ""
				}) {
				continue
			}
			agent := publicMutationPageAgent{ID: connection.ID, Name: connection.ClientName, Kind: pageAgentKindMine, Reaches: pageAgentReachesAll}
			if connection.Pages != nil {
				agent.Reaches = pageAgentReachesChosen
				held = append(held, connection.ID)
			}
			agents = append(agents, agent)
		}
		if listed.NextCursor == nil {
			break
		}
		cursor = *listed.NextCursor
	}
	outside, err := heldConnectionsOutside(app, held, authorization.Page.Id)
	if err != nil {
		return nil, err
	}
	agents = slices.DeleteFunc(agents, func(agent publicMutationPageAgent) bool { return outside[agent.ID] })
	for _, each := range personAppsNamedIn(ctx, readerID, apps) {
		if slices.ContainsFunc(each.Uses, func(use mcpConnectionListAppUse) bool { return use.Service == account.AppPages }) {
			agents = append(agents, publicMutationPageAgent{ID: each.ID, Name: each.Name, Kind: pageAgentKindMine, Reaches: pageAgentReachesAll})
		}
	}
	return agents, nil
}

// heldConnectionsOutside are, of connections held to chosen pages, those the
// page is neither among nor under.
func heldConnectionsOutside(app core.App, held []any, pageID string) (map[string]bool, error) {
	outside := make(map[string]bool, len(held))
	if len(held) == 0 {
		return outside, nil
	}
	rows := []struct {
		ID      string `db:"id"`
		PageIDs string `db:"page_ids"`
	}{}
	if err := app.DB().Select("id", "page_ids").From("leafen_mcp_connections").Where(dbx.In("id", held...)).All(&rows); err != nil {
		return nil, err
	}
	for _, row := range rows {
		reached, err := mcpAuthorityReachedIDs(app, mcpAuthority{
			connectionNarrowing: connectionNarrowing{PagesNarrowed: true, PageIDs: parseMCPNameList(row.PageIDs)},
		}, []string{pageID})
		if err != nil {
			return nil, err
		}
		outside[row.ID] = !reached[pageID]
	}
	return outside, nil
}
