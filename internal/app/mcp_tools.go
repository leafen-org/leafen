package app

import (
	"context"
	"errors"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	errorCodeMCPAuthorityMissing  = "LEAFEN_MCP_AUTHORITY_MISSING"
	errorCodeMCPWorkspaceRequired = "LEAFEN_MCP_WORKSPACE_REQUIRED"
	errorCodeMCPScopeDenied       = "LEAFEN_MCP_SCOPE_DENIED"
	errorCodeMCPToolInvalid       = "LEAFEN_MCP_TOOL_INVALID"
	errorCodeMCPToolFailed        = "LEAFEN_MCP_TOOL_FAILED"
)

var (
	errMCPAuthorityMissing  = errors.New(errorCodeMCPAuthorityMissing)
	errMCPWorkspaceRequired = errors.New(errorCodeMCPWorkspaceRequired)
	errMCPScopeDenied       = errors.New(errorCodeMCPScopeDenied)
	errMCPToolInvalid       = errors.New(errorCodeMCPToolInvalid)
	errMCPToolFailed        = errors.New(errorCodeMCPToolFailed)
)

// mcpCallSeed names one tool call for the IDs its change takes. Every call is
// a change of its own, as Notion's tools are: a progress token restarts with
// each client, and the server keeps no session to tell a resend from a new
// call — but a creating tool given idempotency_key, whose seed comes from the
// key (mcpKeyedCallSeed).
func mcpCallSeed() string {
	return security.RandomString(32)
}

type mcpWorkspaceInput struct {
	WorkspaceID   string
	TeamspaceID   string
	AllowImplicit bool
	// PageChecked says the call's page — or its row, block or database, or
	// the one person it names (mcpPersonAsReader) — is judged as the person
	// in this call: a guest's place the connection reaches then admits it as
	// the guest, as their screen does, where a workspace's own lists (people,
	// groups, teamspaces) stay its members'.
	PageChecked bool
}

type mcpToolSurface uint8

const (
	mcpToolSurfaceStrict mcpToolSurface = iota
	mcpToolSurfaceNative
)

type mcpWorkspaceListInput struct{}

type mcpWorkspaceListOutput struct {
	Workspaces []mcpWorkspaceListItem `json:"workspaces"`
	// The workspaces it was given that its calls don't reach, with why (mcp_client_unapproved.go).
	NotReached []mcpNotReachedWorkspace `json:"not_reached,omitempty" jsonschema:"Workspaces this connection was given that its calls don't reach now, each with why; not in workspaces"`
	// How a call that needs a workspace finds one (mcpWorkspaceNeeded).
	Note string `json:"note"`
}

// mcpWorkspaceListNote is what leafen_list_workspaces says of the list.
const mcpWorkspaceListNote = "An agent connection reaches all of its person's workspaces, an MCP token its one. " +
	"Where the connection reaches several, a call that makes something with no page, database or block to put it in — or " +
	"otherwise names nothing in one workspace — takes workspace_id; a call on a page, database or block works in that one's " +
	"workspace, and a search covers them all. One with page_plugin is that page plugin's own, where its databases are; the others " +
	"are the person's, where what is made with nowhere named goes."

func registerMCPTools(server *mcp.Server, app core.App, surface mcpToolSurface) {
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true}
	if surface == mcpToolSurfaceNative {
		mcp.AddTool(server, &mcp.Tool{
			Name: "leafen_list_workspaces", Title: "List Leafen workspaces",
			Description: "List the workspaces this MCP connection reaches, with when each was made (workspaces of the same name differ by it and by id); " +
				"note says when a call takes workspace_id.",
			Annotations: readOnly,
		}, func(ctx context.Context, _ *mcp.CallToolRequest, _ mcpWorkspaceListInput) (*mcp.CallToolResult, mcpWorkspaceListOutput, error) {
			authority, err := mcpAuthorityFromContext(ctx)
			if err != nil {
				return nil, mcpWorkspaceListOutput{}, err
			}
			// None listed because none lets its client in says so (mcp_client_unapproved.go).
			if authority.heldEverywhereByClientApproval() {
				return nil, mcpWorkspaceListOutput{}, errMCPClientNotApproved
			}
			workspaces, err := listMCPWorkspaces(app, authority)
			if err != nil {
				return nil, mcpWorkspaceListOutput{}, failedBecause(errMCPToolFailed, err)
			}
			return nil, mcpWorkspaceListOutput{Workspaces: workspaces, NotReached: authority.notReachedWorkspaces(), Note: mcpWorkspaceListNote}, nil
		})
	}

	if surface == mcpToolSurfaceNative {
		registerMCPOperationTools(server, app, readOnly)
		registerMCPAppTools(server, app)
		// The services' own tools, beside Leafen's (service_agent_tools.go).
		server.AddReceivingMiddleware(serviceAgentToolsMiddleware(app))
		registerMCPWorkdayTool(server, app, readOnly)
		registerMCPServiceTools(server, app, readOnly)
		registerMCPRemoteAccessTool(server, app)
		registerMCPServerMoveTool(server, app)
		registerMCPWorkspaceMoveTool(server, app)
		registerMCPStandbyTool(server, app)
		registerMCPServerVersionTool(server, app, readOnly)
		registerMCPBugReportTool(server, app)
		registerMCPCommercialLicenseTool(server, app, readOnly)
		registerMCPCatalogTool(server, app, readOnly)
		registerMCPConnectionRequestsTool(server, app)
		registerMCPSignInRequestsTool(server, app)
	}
	registerMCPToolAccess(server, app, readOnly)
	registerMCPSearchTools(server, app, readOnly, surface)
	registerMCPPageMarkdownSpec(server)
	registerMCPPageTools(server, app, readOnly, surface)
	registerMCPPageCreateTool(server, app, surface)
	registerMCPPageMoveTool(server, app, surface)
	registerMCPDatabaseCreateTool(server, app)
	registerMCPDataSourceUpdateTool(server, app)
	registerMCPViewTools(server, app)
	if surface == mcpToolSurfaceNative {
		registerMCPViewDeleteTool(server, app)
		registerMCPDatabasePageLayoutTool(server, app)
	}
	registerMCPDataSourceQueryTool(server, app, readOnly)
	registerMCPDataSourceQueryMultipleTool(server, app, readOnly)
	registerMCPDirectoryTools(server, app, readOnly)
	registerMCPPeopleTools(server, app, readOnly)
	registerMCPPageListTools(server, app, readOnly)
	registerMCPSidebarListTools(server, app, readOnly)
	registerMCPSidebarTabTools(server, app, readOnly)
	registerMCPVersionTools(server, app, readOnly)
	registerMCPSuggestedEditTools(server, app, readOnly)
	registerMCPCommentTools(server, app, readOnly)
	registerMCPCommentEditTools(server, app)
	registerMCPFileTools(server, app, readOnly)
	registerMCPFileDownloadURLsTool(server, app, readOnly)
	registerMCPFileContentTool(server, app, readOnly)
	if surface == mcpToolSurfaceNative {
		registerMCPFileVersionTools(server, app, readOnly)
		registerMCPNotionMigrationTools(server, app, readOnly)
		registerMCPNotionMigrationRunTools(server, app, readOnly)
		registerMCPNotionMigrationFormatsTool(server, app)
		registerMCPNotionMigrationVerifyTool(server, app)
		registerMCPNotionMigrationGuide(server, app, readOnly)
		registerMCPInboxTools(server, app, readOnly)
		registerMCPSendTool(server, app)
	}
	registerMCPAsyncTaskTool(server, app, readOnly)
	registerMCPSetupGuideTools(server, app, readOnly, surface)
	registerMCPNotionTrashTools(server, app)
	registerApprovedUnsupportedNotionMCPTools(server, app, surface)
	registerUnsupportedNotionMeetingNotesMCPTool(server)
	if surface == mcpToolSurfaceStrict {
		// Leafen's own tools called here say where they are (mcp_strict_entrance.go).
		server.AddReceivingMiddleware(mcpStrictEntranceTools())
	}
}

func mcpAuthorityFromContext(ctx context.Context) (mcpAuthority, error) {
	authority, ok := ctx.Value(mcpAuthorityContextKey{}).(mcpAuthority)
	// An agent's of a person in no workspace reaches the services beside the
	// pages alone (agentReachesWithoutWorkspace): any other reaches one.
	if !ok || authority.ConnectionID == "" || authority.Resource == "" || authority.PrincipalID == "" || authority.ClientID == "" ||
		(len(authority.ScopedWorkspaces) == 0 && !(authority.Agent && authority.AllWorkspaces)) {
		return mcpAuthority{}, errMCPAuthorityMissing
	}
	return authority, nil
}

func selectMCPWorkspace(
	app core.App,
	authority mcpAuthority,
	input mcpWorkspaceInput,
	requirement permissionRequirement,
) (workspaceAuthorization, error) {
	workspaceID := strings.TrimSpace(input.WorkspaceID)
	teamspaceID, err := mcpTeamspaceWorkspaceID(app, authority, strings.TrimSpace(input.TeamspaceID))
	if err != nil {
		return workspaceAuthorization{}, err
	}
	if workspaceID != "" && teamspaceID != "" && workspaceID != teamspaceID {
		return workspaceAuthorization{}, mcpInvalid("workspace_id and teamspace_id name different workspaces: give one")
	}
	if workspaceID == "" {
		workspaceID = teamspaceID
	}
	// One named nowhere is the connection's one workspace, page plugins'
	// aside; where it reaches several, the call names one
	// (connection_person_rights.go).
	if own := authority.ownWorkspaceIDs(); workspaceID == "" && input.AllowImplicit && len(own) == 1 {
		workspaceID = own[0]
	}
	if workspaceID == "" {
		return workspaceAuthorization{}, mcpWorkspaceNeeded(authority, "")
	}
	var scopedWorkspace *mcpGovernanceWorkspace
	for index := range authority.ScopedWorkspaces {
		if authority.ScopedWorkspaces[index].ID == workspaceID {
			scopedWorkspace = &authority.ScopedWorkspaces[index]
			break
		}
	}
	if scopedWorkspace == nil {
		// One the call's workspace_id held it from (mcp_answer_workspaces.go).
		if authority.whole != nil && slices.Contains(authority.whole.WorkspaceIDs, workspaceID) && len(authority.WorkspaceIDs) == 1 {
			authority.used.miss(workspaceID)
			return workspaceAuthorization{}, mcpInvalid("%s", strings.TrimPrefix(
				mcpHeldWorkspaceText(*authority.whole, authority.WorkspaceIDs[0], workspaceID), errorCodeMCPToolInvalid+": "))
		}
		return workspaceAuthorization{}, mcpDenied("workspace %s isn't one this connection was given: %s", workspaceID, mcpWorkspacesListedOn(authority))
	}
	if !authority.nativeCall {
		err = assertMCPClientApprovedForWorkspaces(app, []mcpGovernanceWorkspace{*scopedWorkspace}, mcpGovernanceContext{
			ActorID: authority.PrincipalID, ClientID: authority.ClientID, ClientName: authority.ClientName,
			ConnectionID: authority.ConnectionID, Stage: "hosted-tool-call",
		})
	}
	if errors.Is(err, errMCPClientNotApproved) {
		authority.used.blockedByClient()
		return workspaceAuthorization{}, errMCPClientNotApproved
	}
	if err != nil {
		return workspaceAuthorization{}, failedBecause(errMCPToolFailed, err)
	}
	if !slices.Contains(authority.WorkspaceIDs, workspaceID) {
		return workspaceAuthorization{}, mcpDenied("workspace %s isn't one this connection was given: %s", workspaceID, mcpWorkspacesListedOn(authority))
	}
	authorization, err := authorizeWorkspace(app, authority.PrincipalID, workspaceID, requirement)
	if isPermissionDenied(err) && input.PageChecked && requirement != permissionWorkspaceOwner {
		authorization, err = authorizePageSetGrantWorkspace(app, authority.PrincipalID, workspaceID)
	}
	if err != nil {
		if isPermissionDenied(err) {
			if moved := mcpWorkspaceMoved(app, authority.PrincipalID, workspaceID); moved != nil {
				return workspaceAuthorization{}, moved
			}
			return workspaceAuthorization{}, mcpDenied("this account doesn't have the access this needs in that workspace")
		}
		return workspaceAuthorization{}, failedBecause(errMCPToolFailed, err)
	}
	authority.used.note(*scopedWorkspace)
	return authorization, nil
}
