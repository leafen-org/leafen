package app

import (
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A service — the messenger, the drive, the platform's apps — is its
// person's own, in no one workspace: what it keeps of them may come from the
// work of any organization of theirs. So each organization whose workspace
// a key reaches holds the key there, as its key policy says: the highest
// scope it allows keys, whether it allows them at all and how long they may
// live, by the policy as it is now, also where the key was made before it. A
// key one of them refuses isn't taken in a service, whatever the others
// allow, over Leafen's MCP as over the API, and the refusal names the
// workspace whose organization it is, as the call names none. A documents'
// route that works in a service — a page's file copied into its reader's
// drive — is held the same (inService). What else crosses a person's
// workspaces, their profile say, is held to the highest scope alone
// (userKeyEffectiveScope). An app installed on the server, let act as its
// person (person_apps.go), is held as their key is; a page plugin's token is
// held by its approval instead and reaches no service, and an app password
// is no key (service_key_grade.go).

// inService marks a rule of a service's route, or of a documents' route that
// works in a service, across its person's workspaces as the service is.
func (rule userKeyRule) inService() userKeyRule {
	rule = rule.crossing()
	rule.service = true
	return rule
}

// policed are the workspaces whose organizations' key policies hold a call:
// those it acts in, and in a service every one the key reaches, as none (nil)
// says.
func (rule userKeyRule) policed(workspaceIDs []string) []string {
	if rule.service {
		return nil
	}
	return workspaceIDs
}

// userKeyCrossingRefusal is why a key isn't taken on a route across its
// person's workspaces, with the refusal's code, or "": in a service an
// organization refuses it, or it doesn't reach them all. The policy comes
// first, as Leafen's MCP holds a key out of a workspace whose organization
// refuses it, which is then why it doesn't reach them all.
func userKeyCrossingRefusal(app core.App, key userKeyAuthority, rule userKeyRule) (string, string, error) {
	if rule.service {
		if refusal, err := serviceKeyPolicyRefusal(app, key); err != nil || refusal != "" {
			return errorCodeUserKeyPolicy, refusal, err
		}
	}
	if reachesAll, err := userKeyReachesAllWorkspaces(app, key); err != nil || reachesAll {
		return "", "", err
	}
	code, refusal := userKeyReachesSomeRefusal(app, key)
	return code, refusal, nil
}

// keyPolicyHeldOut is a workspace whose organization's key policy holds a
// connection for all its person's workspaces out of it (mcpKeyPolicyReach),
// or "": the API takes its key on a route across them by its scope alone,
// and Leafen's MCP, which leaves such a workspace out of what it reaches,
// finds it reaching only some of them — for that policy alone. One kept to
// some of them reaches only those, whatever the policies.
func keyPolicyHeldOut(whole userKeyAuthority) string {
	if whole.MCP == nil || !whole.AllWorkspaces {
		return ""
	}
	for _, workspace := range whole.MCP.Authority.ScopedWorkspaces {
		if whole.MCP.Authority.keyPolicyRefused[workspace.ID] != "" {
			return workspace.ID
		}
	}
	return ""
}

// keyPolicyCrossingRefusal is why such a connection can't do something
// across its person's workspaces (doing — "Setting up a standby server",
// "This works across your person's workspaces, so it"): that organization's
// key policy, named as a service names it, not a reason of its kind's; ""
// where no policy holds it out.
func keyPolicyCrossingRefusal(app core.App, whole userKeyAuthority, doing string) string {
	workspaceID := keyPolicyHeldOut(whole)
	if workspaceID == "" {
		return ""
	}
	return doing + " takes a connection reaching all its person's workspaces, and this one is held out of one of them. " +
		serviceKeyRefusalNamed(app, workspaceID, whole.MCP.Authority.keyPolicyRefused[workspaceID])
}

// serviceKeyPolicyRefusal is why the organization of a workspace the key
// reaches refuses the key in a service now, and what that leaves its agent
// to do, or "". One kept to some of its person's workspaces reaches no
// service and hears that instead.
func serviceKeyPolicyRefusal(app core.App, key userKeyAuthority) (string, error) {
	key = userKeyWholeOf(key)
	if key.pagePlugin() || !key.AllWorkspaces {
		return "", nil
	}
	if key.MCP != nil {
		// Judged as the MCP call came in, which left these out of what the key reaches (mcpKeyPolicyReach).
		for _, workspace := range key.MCP.Authority.ScopedWorkspaces {
			if denial := key.MCP.Authority.keyPolicyRefused[workspace.ID]; denial != "" {
				return serviceKeyRefusalNamed(app, workspace.ID, denial), nil
			}
		}
		return "", nil
	}
	madeAt, endsAt, err := userKeyLife(app, key)
	if err != nil {
		return "", err
	}
	denials, err := organizationKeyDenials(app, key.WorkspaceIDs, madeAt, endsAt)
	if err != nil {
		return "", err
	}
	for _, workspaceID := range key.WorkspaceIDs {
		if denial := denials[workspaceID]; denial != "" {
			return serviceKeyRefusalNamed(app, workspaceID, denial), nil
		}
	}
	return "", nil
}

// serviceKeyRefusalNamed is an organization's refusal of a key
// (organizationUserKeyDenial) for a call in no workspace, naming whose it is.
func serviceKeyRefusalNamed(app core.App, workspaceID, denial string) string {
	return keyPolicyOfWorkspaceNamed(app, workspaceID) + strings.TrimPrefix(denial, organizationKeySubject) + " " +
		keyPolicyRefusalNext(denial)
}

// keyPolicyOfWorkspaceNamed names the key policy that holds a workspace, by
// its organization, as a tool's refusal does (mcpToolScopeRefusal), and the
// workspace its person knows it by.
func keyPolicyOfWorkspaceNamed(app core.App, workspaceID string) string {
	named := struct {
		Workspace    string `db:"workspace"`
		Organization string `db:"organization"`
	}{}
	// dropped read: a refusal's words only; unread, it names neither
	if err := app.DB().NewQuery(`SELECT [[workspace]].[[name]] AS [[workspace]], [[organization]].[[name]] AS [[organization]]
		FROM {{leafen_workspaces}} [[workspace]]
		JOIN {{leafen_organizations}} [[organization]] ON [[organization]].[[id]] = [[workspace]].[[organization]]
		WHERE [[workspace]].[[id]] = {:id}`).Bind(dbx.Params{"id": workspaceID}).One(&named); err != nil {
		return "The key policy of an organization of a workspace this key reaches"
	}
	return "The key policy of “" + appOneLine(named.Organization, 60) + "” (workspace “" + appOneLine(named.Workspace, 60) + "”)"
}

// policyCapRefusal is what a key whose own scope reaches a call hears where
// an organization holds keys to less (userKeyPolicyCapRefusal): in a service,
// naming whose key policy it is.
func (rule userKeyRule) policyCapRefusal(app core.App, key userKeyAuthority, workspaceIDs []string, held, needs userKeyScope) string {
	if !rule.service {
		return userKeyPolicyCapRefusal(app, key, workspaceIDs, held, needs)
	}
	holding := ""
	for _, workspaceID := range userKeyWholeOf(key).WorkspaceIDs {
		// dropped read: a refusal's words only; unread, another is named or none
		if there, err := userKeyPolicyCap(app, []string{workspaceID}); err == nil && there <= held {
			holding = workspaceID
			break
		}
	}
	return keyPolicyOfWorkspaceNamed(app, holding) + " allows keys up to the " + userKeyScopeNames[held] + " scope; this needs " +
		userKeyScopeNames[needs] + "."
}
