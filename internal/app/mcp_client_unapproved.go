package app

import (
	"context"
	"slices"
	"strings"
)

// A connection given a workspace whose administrators haven't approved its
// kind of client there ("승인된 MCP 클라이언트만", mcp_client_policy.go)
// reaches nothing in it, and every tool says why the same way: the
// workspace's administrators haven't approved this kind of connection —
// never that nothing names a workspace, nor that what it names is outside
// the workspaces it was given, which sends an agent to look for another
// workspace or to connect again instead of asking an administrator.
//
// The ways in that meet such a workspace mark the call (blockedByClient):
// selectMCPWorkspace, mcpAuthority.reaches, a workspace_id given to a tool
// that takes none (mcpSharedArguments) — and a call that names no
// workspace on a connection whose every workspace is held so is told it at
// once (mcpWorkspaceNeeded, a search across them, the workspace and team
// lists), as is an operation leafen_call runs there (userKeyOutside). A
// refusal of a call so marked that comes as
// "outside the workspaces this connection was given" or "needs
// workspace_id", whatever the tool's own words, is answered with the
// approval's reason (mcpClientUnapprovedReason).

// mcpClientUnapprovedIDs are the given workspaces the client approval left
// out.
func mcpClientUnapprovedIDs(scoped, approved []mcpGovernanceWorkspace) []string {
	out := []string{}
	for _, workspace := range scoped {
		if !slices.ContainsFunc(approved, func(kept mcpGovernanceWorkspace) bool { return kept.ID == workspace.ID }) {
			out = append(out, workspace.ID)
		}
	}
	return out
}

// heldByClientApproval says whether the connection was given the workspace
// but its client isn't approved there, marking the call when so.
func (authority mcpAuthority) heldByClientApproval(workspaceID string) bool {
	if workspaceID == "" || !slices.Contains(authority.clientUnapproved, workspaceID) {
		return false
	}
	authority.used.blockedByClient()
	return true
}

// heldEverywhereByClientApproval says whether every workspace the
// connection was given holds its client out, marking the call when so.
func (authority mcpAuthority) heldEverywhereByClientApproval() bool {
	if len(authority.ApprovedWorkspaces) > 0 || len(authority.clientUnapproved) == 0 {
		return false
	}
	authority.used.blockedByClient()
	return true
}

// blockedByClient marks the call as having met a workspace its client isn't
// approved in; nil marks nothing.
func (used *mcpWorkspacesUsed) blockedByClient() {
	if used == nil {
		return
	}
	used.mu.Lock()
	defer used.mu.Unlock()
	used.clientHeld = true
}

// mcpClientUnapprovedReason is a refusal's code as the approval's, for a
// call that met a workspace its client isn't approved in and was refused as
// outside the connection's workspaces or as naming none; any other text is
// as it was.
func mcpClientUnapprovedReason(ctx context.Context, text string) string {
	code, _, _ := strings.Cut(strings.TrimSpace(text), ":")
	if code != errorCodeMCPScopeDenied && code != errorCodeMCPWorkspaceRequired {
		return text
	}
	authority, err := mcpAuthorityFromContext(ctx)
	if err != nil || authority.used == nil {
		return text
	}
	authority.used.mu.Lock()
	held := authority.used.clientHeld
	authority.used.mu.Unlock()
	if !held {
		return text
	}
	return errorCodeMCPClientNotApproved
}
