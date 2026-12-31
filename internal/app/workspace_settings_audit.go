package app

import (
	"slices"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// workspaceSettingsAuditChanges are the settings a save of a workspace's
// changed, for its audit line: its name and address before and after, the
// page it opens on by its title, and that its icon changed.
func workspaceSettingsAuditChanges(app core.App, was map[string]string, workspace *core.Record) []map[string]any {
	changes := []map[string]any{}
	for _, field := range []string{"name", "domain"} {
		if is := workspace.GetString(field); is != was[field] {
			changes = append(changes, map[string]any{"setting": field, "from": was[field], "to": is})
		}
	}
	if is := workspace.GetString(workspaceLandingPageField); is != was[workspaceLandingPageField] {
		title := func(id string) string {
			if id == "" {
				return ""
			}
			return readLogPlaceName(app, "page:"+id)
		}
		changes = append(changes, map[string]any{"setting": "landingPage", "from": title(was[workspaceLandingPageField]), "to": title(is)})
	}
	if workspace.GetString("icon") != was["icon"] {
		changes = append(changes, map[string]any{"setting": "icon"})
	}
	return changes
}

// workspaceConnectionPolicyAuditChanges are the policies a save changed,
// before and after; the groups that may make tokens by name.
func workspaceConnectionPolicyAuditChanges(app core.App, workspaceID string, from, to workspaceConnectionPolicies) ([]map[string]any, error) {
	changes := []map[string]any{}
	add := func(setting string, was, is any, changed bool) {
		if changed {
			changes = append(changes, map[string]any{"setting": setting, "from": was, "to": is})
		}
	}
	add("personalAccessTokens", from.PersonalAccessTokens, to.PersonalAccessTokens, from.PersonalAccessTokens != to.PersonalAccessTokens)
	if !slices.Equal(from.PersonalAccessTokenGroups, to.PersonalAccessTokenGroups) {
		names := func(ids []string) ([]string, error) {
			named := make([]string, 0, len(ids))
			for _, id := range ids {
				name, err := teamspacePrincipalAuditName(app, workspaceID, "group", id)
				if err != nil {
					return nil, err
				}
				named = append(named, name)
			}
			return named, nil
		}
		was, err := names(from.PersonalAccessTokenGroups)
		if err != nil {
			return nil, err
		}
		is, err := names(to.PersonalAccessTokenGroups)
		if err != nil {
			return nil, err
		}
		add("personalAccessTokenGroups", was, is, true)
	}
	add("automationWebhooks", from.AutomationWebhooks, to.AutomationWebhooks, from.AutomationWebhooks != to.AutomationWebhooks)
	add("customEmojiOwnersOnly", from.CustomEmojiOwnersOnly, to.CustomEmojiOwnersOnly, from.CustomEmojiOwnersOnly != to.CustomEmojiOwnersOnly)
	add("siteBanner", from.SiteBanner, to.SiteBanner, from.SiteBanner != to.SiteBanner)
	add("customMcpServers", from.CustomMCPServers, to.CustomMCPServers, from.CustomMCPServers != to.CustomMCPServers)
	add("customMcpAllowlist", from.CustomMCPAllowlist, to.CustomMCPAllowlist, !slices.Equal(from.CustomMCPAllowlist, to.CustomMCPAllowlist))
	return changes, nil
}
