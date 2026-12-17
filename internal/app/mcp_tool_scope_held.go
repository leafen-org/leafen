package app

import (
	"encoding/json"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An organization's key policy holds keys in that organization's
// workspaces alone. A connection reaching workspaces of several
// organizations is held to the strictest of their policies in a call that
// names none of them; a call workspace_id holds to one workspace — which then
// refuses anything it names in another (mcpSharedArguments) — is held to
// that workspace's organization's policy alone, for a tool that works in
// that workspace (2026-12-02: an agent of two organizations was refused a
// view in a database of the one with no such policy, for the other's). The
// list offers what the connection may do in any of its workspaces, and a
// call that needs more than its strictest policy lets is told which
// workspace_id lets it (mcpToolScopeRefusal).

// mcpWorkspaceKeyCaps reads what each workspace's organization lets keys
// do, and the strictest of them, as userKeyPolicyCap reads it.
func mcpWorkspaceKeyCaps(app core.App, workspaceIDs []string) (map[string]userKeyScope, userKeyScope, error) {
	policies, err := workspaceKeyPolicies(app, workspaceIDs)
	if err != nil {
		return nil, userKeyScopeClosed, err
	}
	caps := make(map[string]userKeyScope, len(workspaceIDs))
	strictest := userKeyScopeAdmin
	for _, workspaceID := range workspaceIDs {
		limit := userKeyScopeAdmin
		if policy, ok := policies[workspaceID]; ok {
			if parsed, ok := parseUserKeyScope(policy.MaxScope); ok {
				limit = parsed
			}
		}
		caps[workspaceID] = limit
		strictest = min(strictest, limit)
	}
	return caps, strictest, nil
}

// mcpToolHeldInItsWorkspace says whether a tool does its work in the one
// workspace a call's workspace_id holds it to, judged there by that
// workspace's organization's key policy: Notion's tools and Leafen's for
// pages, databases, files, a workspace's sidebar and operations — each
// refuses what the call names in another workspace
// (mcpHeldWorkspaceRefusal), and an operation leafen_call runs is judged by
// where it acts, one that acts in none by the connection's strictest policy
// (userKeyEffectiveScope). The person's and the server's own tools —
// notices, connections and sign-ins, apps, outside services, a Notion move,
// the server's administration — work in no one workspace and stay judged by
// the strictest, held or not.
func mcpToolHeldInItsWorkspace(name string) bool {
	switch name {
	case "leafen_fetch", "leafen_update_page", "leafen_search", "leafen_catalog", "leafen_delete_view",
		"leafen_database_page_layout", "leafen_get_file", "leafen_replace_file", "leafen_send", "leafen_call", "leafen_operations":
		return true
	}
	return strings.HasPrefix(name, "notion-")
}

// heldScope is what the connection may do held to one of its workspaces:
// its own scope, held to that workspace's organization's key policy alone;
// its scope as it is where nothing tells that workspace's policy.
func (authority mcpAuthority) heldScope(workspaceID string) userKeyScope {
	limit, known := authority.workspaceCaps[workspaceID]
	if !known || !slices.Contains(authority.WorkspaceIDs, workspaceID) {
		return authority.Scope
	}
	return max(authority.Scope, min(authority.keyScope, limit))
}

// heldFor is the authority a call of a tool held to one of the
// connection's workspaces works with: as if it reached that one alone
// (within), and, for a tool that works in it, with what that workspace's
// organization lets keys do.
func (authority mcpAuthority) heldFor(name, workspaceID string) mcpAuthority {
	narrowed := authority.within(workspaceID)
	if mcpToolHeldInItsWorkspace(name) {
		narrowed.Scope = authority.heldScope(workspaceID)
	}
	return narrowed
}

// widestScope is the most the connection may do with a tool in any of its
// workspaces, a call held there by workspace_id.
func (authority mcpAuthority) widestScope(name string) userKeyScope {
	widest := authority.Scope
	if !mcpToolHeldInItsWorkspace(name) {
		return widest
	}
	for _, workspaceID := range authority.WorkspaceIDs {
		widest = max(widest, authority.heldScope(workspaceID))
	}
	return widest
}

// mcpCallWorkspaceID is the workspace a call's workspace_id names among the
// connection's several, or "".
func mcpCallWorkspaceID(authority mcpAuthority, arguments json.RawMessage) string {
	given := struct {
		WorkspaceID any `json:"workspace_id"`
	}{}
	if len(authority.WorkspaceIDs) < 2 || json.Unmarshal(arguments, &given) != nil {
		return ""
	}
	named, _ := given.WorkspaceID.(string)
	if named = strings.TrimSpace(named); !slices.Contains(authority.WorkspaceIDs, named) {
		return ""
	}
	return named
}

// mcpCallScope is the authority a call's scope is judged by: held to the
// workspace its workspace_id names, its tool's there (heldFor); the
// connection's, for a tool that works in no one workspace.
func mcpCallScope(authority mcpAuthority, name string, arguments json.RawMessage) mcpAuthority {
	if workspaceID := mcpCallWorkspaceID(authority, arguments); workspaceID != "" && mcpToolHeldInItsWorkspace(name) {
		return authority.heldFor(name, workspaceID)
	}
	return authority
}

// mcpScopeWorkspacesLetting are the connection's workspaces, by ID and
// name, where a call of the tool held to them may do required, for a
// refusal of a call held to none.
func mcpScopeWorkspacesLetting(authority mcpAuthority, name string, required userKeyScope) []string {
	letting := []string{}
	if !mcpToolHeldInItsWorkspace(name) {
		return letting
	}
	for _, workspace := range authority.ApprovedWorkspaces {
		if authority.heldScope(workspace.ID) >= required {
			letting = append(letting, workspace.ID+" “"+appOneLine(workspace.Name, 60)+"”")
		}
	}
	return letting
}
