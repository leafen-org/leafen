package app

import (
	"maps"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What this connection can run, said beside each operation leafen_operations
// (GET /operations with a key) finds or describes, with the grant it holds
// once in the answer (an agent connected with its administrator's grant
// refused to make an account and told the person to sign up first, where it
// should check what its own grant allows — the agent's grant, not the
// person's rights — and then do it). It is judged as the key's check judges a
// call before its handler
// (user_key_auth.go): the scope the operation needs — by its action, or by
// the structural operations of its body — against the connection's, held to
// what its workspaces' organizations allow keys; whether it needs a key for
// all the person's workspaces; whether a key runs it at all. An /admin/
// operation is this server's administrator's (authorizeAdministratorRequest),
// which the connection's person is or isn't. What a handler then checks of
// one page or workspace — the person's role there — the call answers.

// nativeOperationGrant is the grant of the connection asking.
type nativeOperationGrant struct {
	key  userKeyAuthority
	kind connectionKind
	// own is the connection's scope before its organizations hold it
	// (ownScope). allows is the scope its workspaces' organizations hold
	// keys to, for an operation that acts in a workspace; anywhere, for one
	// that acts in none — its person's own, the server's —, which every
	// workspace of the connection holds whatever one a call's workspace_id
	// held it to: the one rule its call is judged by (userKeyEffectiveScope).
	// What it lacks is said by own, and what they hold it to by them, as the
	// call's refusal says it (userKeyPolicyCapRefusal).
	own, allows, anywhere userKeyScope
	reachesAll            bool
	administrator         bool
	// language is its person's screen's, in which an operation only they do
	// names its place (user_key_person_only_screens.go).
	language string
}

// nativeOperationConnection is the grant as an answer gives it.
type nativeOperationConnection struct {
	// Kind is "agent connection" — its person's, everything they may in all
	// their workspaces —, "MCP token" — one workspace, the tools its page
	// leaves on — or "app": an installed app's, one registered
	// with Leafen or granted the native API (connection_kind_ways.go).
	Kind  string `json:"kind"`
	Scope string `json:"scope"`
	// OrganizationsAllow is the scope its workspaces' organizations hold keys
	// to, where below its own.
	OrganizationsAllow string `json:"organizations_allow,omitempty"`
	AllWorkspaces      bool   `json:"all_workspaces"`
	Workspaces         int    `json:"workspaces"`
	// Administrator is whether it does this server's administrator's
	// operations, every /admin/ one: its person is the administrator and it
	// reaches all their workspaces — an MCP token, in its one, doesn't,
	// whatever its person is (2026-12-02: a token read "administrator: true"
	// beside each /admin/ operation's "lacks all workspaces"). Its scope,
	// said beside it, holds those as it holds any.
	Administrator bool `json:"administrator"`
	// Widen is how it gets more, where it has less than all.
	Widen string `json:"widen,omitempty"`
}

// What this_connection says of an operation.
const (
	nativeOperationCan           = "can"
	nativeOperationNotWithKey    = "not with a key: its person does it logged in on Leafen's screen"
	nativeOperationNotWithApp    = "not with this connection: an app's own"
	nativeOperationNotItsPerson  = "not its person: this server's administrator's"
	nativeOperationLacksAll      = "lacks all workspaces"
	nativeOperationLacksPrefix   = "lacks "
	nativeOperationPartlyPrefix  = "can, but lacks "
	nativeOperationOrganizations = ": its organization allows keys up to "
)

// nativeOperationWiden is how an app's connection granted over OAuth hears
// it comes to do more, as it always has; an agent connection and an MCP
// token hear their own kind's way (connectionWiden).
func nativeOperationWiden() string {
	return "A connection does what its person may, less the tools its token's page turned off and what its " +
		"workspaces' organizations hold keys to. To turn a tool back on: leafen_call PATCH " + apiRoot + "/mcp/connections/{its id}/settings " +
		"with its disabledTools (Leafen asks your person in the conversation); what keys may do in an organization its administrators set. " +
		"An MCP token stays in its one workspace: an agent connection, by a connection code or `" + leafenCommand("connect") + "`, reaches all its person's."
}

// nativeOperationGrantOf reads a key's grant.
func nativeOperationGrantOf(app core.App, key userKeyAuthority) (*nativeOperationGrant, error) {
	grant := &nativeOperationGrant{key: key, own: key.ownScope(), allows: userKeyScopeAdmin, anywhere: userKeyScopeAdmin}
	var err error
	if key.AppInstallID == "" {
		if grant.allows, err = userKeyPolicyCap(app, key.WorkspaceIDs); err != nil {
			return nil, err
		}
		// A call through Leafen's MCP comes held to them already.
		grant.allows = min(grant.allows, key.Scope)
		if grant.anywhere, err = userKeyEffectiveScope(app, key, nil); err != nil {
			return nil, err
		}
	}
	// The connection's, whatever workspace this call was held to (user_key_reach_held_by_call.go).
	if grant.reachesAll, err = userKeyReachesAllWorkspaces(app, userKeyWholeOf(key)); err != nil {
		return nil, err
	}
	if grant.administrator, err = isAdministrator(app, key.OwnerID); err != nil {
		return nil, err
	}
	grant.language = mcpScreenLanguage(app, key.OwnerID)
	grant.kind = connectionKindOf(app, key)
	return grant, nil
}

// connection is the grant as an answer gives it.
func (grant *nativeOperationGrant) connection() *nativeOperationConnection {
	connection := &nativeOperationConnection{Kind: string(grant.kind), Scope: userKeyScopeNames[grant.own], AllWorkspaces: grant.reachesAll,
		Workspaces: len(grant.key.WorkspaceIDs), Administrator: grant.administrator && grant.reachesAll}
	if grant.allows < grant.own {
		connection.OrganizationsAllow = userKeyScopeNames[grant.allows]
	}
	if grant.key.AppInstallID == "" && (min(grant.own, grant.allows) < userKeyScopeAdmin || !grant.reachesAll) {
		connection.Widen = connectionWiden(grant.kind)
	}
	return connection
}

// of says whether the connection can run an operation.
func (grant *nativeOperationGrant) of(operation nativeOperation) string {
	rule := operation.rule
	_, path, _ := strings.Cut(operation.ID, " ")
	switch why := nativeOperationNotCall(operation.ID); {
	case why != "":
		// No call runs it: why, and the way that does it (native_operation_not_calls.go).
		return nativeOperationNotCallPrefix + why
	case rule.scope == userKeyScopeClosed:
		// Its person's own, with where they do it, so the agent leads them
		// there instead of saying it can't be done or asking for more.
		return nativeOperationNotWithKey + userKeyPersonOnlyPlace(grant.language, path)
	case nativeOperationAppOnly(operation.ID) != "" || rule.own && grant.key.AppInstallID != "":
		return nativeOperationNotWithApp
	case strings.HasPrefix(path, "/admin/") && !grant.administrator:
		return nativeOperationNotItsPerson
	case rule.across && !grant.reachesAll:
		return nativeOperationLacksAll
	}
	// An operation that acts in no workspace is held by them all.
	allows := grant.allows
	if rule.place == userKeyPlacePerson || rule.place == userKeyPlacePublic || rule.service {
		allows = min(allows, grant.anywhere)
	}
	least, most, more := rule.scope, rule.scope, "structural operations"
	if rule.byOperations {
		least, most = userKeyScopeContent, userKeyScopeStructure
	}
	if rule.actionScopes != nil {
		needing := []string{}
		for _, action := range slices.Sorted(maps.Keys(rule.actionScopes)) {
			scope := rule.actionScopes[action]
			least, most = min(least, scope), max(most, scope)
			if scope > min(grant.own, allows) {
				needing = append(needing, action)
			}
		}
		// The actions it names none of take the rule's own scope.
		if rule.scope > min(grant.own, allows) {
			needing = append(needing, "any other")
		}
		more = "its actions " + strings.Join(needing, ", ")
	}
	switch {
	case grant.own < least:
		return nativeOperationLacksPrefix + userKeyScopeNames[least]
	case allows < least:
		return nativeOperationLacksPrefix + userKeyScopeNames[least] + nativeOperationOrganizations + userKeyScopeNames[allows]
	case min(grant.own, allows) < most:
		return nativeOperationPartlyPrefix + userKeyScopeNames[most] + " for " + more
	}
	return nativeOperationCan
}

// userKeyScopeRefusal is what a key whose own scope is below a call's
// hears: what it reaches, what the call needs, and how its kind comes to do
// more.
func userKeyScopeRefusal(app core.App, key userKeyAuthority, needs userKeyScope) string {
	return "This key reaches " + userKeyScopeNames[key.ownScope()] + "; this needs " + userKeyScopeNames[needs] + ". " +
		connectionWiden(connectionKindOf(app, key))
}

// userKeyPolicyCapRefusal is what a key whose own scope reaches a call
// hears when its organizations hold keys to less: the policy of the call's
// workspace's organization — or, a call through Leafen's MCP naming none of
// its connection's workspaces being held to the strictest of their
// organizations' (mcp_tool_scope_held.go), that, and the workspace_id that
// holds it to one's alone. As this_connection says it of the operation
// (nativeOperationOrganizations), over the API and Leafen's MCP alike.
func userKeyPolicyCapRefusal(app core.App, key userKeyAuthority, workspaceIDs []string, held, needs userKeyScope) string {
	says := "This workspace’s organization allows keys up to the " + userKeyScopeNames[held] + " scope; this needs " +
		userKeyScopeNames[needs] + "."
	if key.MCP == nil || len(workspaceIDs) == 0 {
		return says
	}
	// dropped read: a refusal's words only; unread, the workspace's organization is said
	if there, err := userKeyPolicyCap(app, workspaceIDs); err != nil || there <= held {
		return says
	}
	return "A call naming none of this connection's workspaces is held to the strictest key policy of their organizations, which " +
		"allows keys up to the " + userKeyScopeNames[held] + " scope; this needs " + userKeyScopeNames[needs] + ". " +
		"With workspace_id, a call is held to that workspace's organization's policy alone."
}
