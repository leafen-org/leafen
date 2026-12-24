package messenger

// analyticsTools are how the messenger is used, and what of its security is
// worth another look, for those who look after it.
func analyticsTools() []apiTool {
	days := func(more map[string]any) map[string]any {
		input := map[string]any{"from": text("The first day counted, as 2026-12-01 (UTC); by default the last 28 or 30 days."), "to": text("The last day counted; yesterday at the latest.")}
		for name, one := range more {
			input[name] = one
		}
		return input
	}
	pages, paged := map[string]any{"limit": count("How many lines to answer, 1 to 1000 (200 by default)."), "cursor": text(aCursor)}, map[string]any{"paged": true}
	return []apiTool{
		{name: "security-advice", title: "Read the security advisor", method: "admin.advisor.list", reads: true,
			about: "Reads what of the workspace's security is worth another look, as the server checked it just now: each card's state, whether it is good, and when it was put away. " +
				"2-step verification is turned on with messenger-set-rules (second_factor); SSO, SCIM and how long a login lasts are the server's SSO connections'. What it can't read has no card."},
		{name: "archive-advice", title: "Put a security card away", method: "admin.advisor.archive", about: "Puts one of messenger-security-advice's cards away for a year; what it is about stays as it is.",
			input: map[string]any{"card": text("The card's id.")}, needs: []string{"card"}},
		{name: "restore-advice", title: "Bring a security card back", method: "admin.advisor.restore", about: "Brings a card put away back.",
			input: map[string]any{"card": text("The card's id.")}, needs: []string{"card"}},
		{name: "analytics-overview", title: "Read a workspace's analytics", method: "analytics.overview", reads: true,
			about: "Reads how a workspace is used, day by day: active and posting members, messages, files, and where messages are written and read.", input: days(nil)},
		{name: "analytics-members", title: "Read members' use", method: "analytics.members", reads: true, always: paged,
			about: "Reads each member's active days, messages, reactions, files and last day here; for administrators, where the workspace has member analytics on. For understanding the whole, not judging a person.", input: days(pages)},
		{name: "analytics-channels", title: "Read public channels' use", method: "analytics.channels", reads: true, always: paged,
			about: "Reads each public channel's members, messages, posters, readers and reactions.", input: days(pages)},
		{name: "organization-overview", title: "Read the organization's analytics", method: "analytics.organization.overview", reads: true,
			about: "messenger-analytics-overview for the whole organization, with the clips recorded; for the organization's administrators, as the rest of these.", input: days(nil)},
		{name: "organization-workspaces", title: "Compare the organization's workspaces", method: "analytics.organization.workspaces", reads: true,
			about: "Reads each workspace's members, apps, public channels, active members and where its messages are written.", input: days(nil)},
		{name: "organization-members", title: "Read members' use across the organization", method: "analytics.organization.members", reads: true, always: paged,
			about: "messenger-analytics-members across the workspaces that have member analytics on, with their workspaces, huddles and workflows started.", input: days(pages)},
		{name: "organization-channels", title: "Read public channels' use across the organization", method: "analytics.organization.channels", reads: true, always: paged,
			about: "messenger-analytics-channels across the workspaces, with each channel's workspaces and huddles.", input: days(pages)},
		{name: "organization-huddles", title: "Read the organization's huddles", method: "analytics.organization.huddles", reads: true,
			about: "Reads how many people joined huddles each day and in an average week, and the huddles by size (2, 3–5, 6–10, 11–25, 26+) and length (under 1, 1–14, 15–29, 30–59, 60+ minutes).", input: days(nil)},
		{name: "organization-workflows", title: "Read the organization's workflows' use", method: "analytics.organization.workflows", reads: true,
			about: "Reads each workflow's status, steps, what starts it, and its runs and the people who started them, of the runs still in the log (runs_kept_days).", input: days(nil)},
		{name: "organization-agents", title: "Read the organization's agents' use", method: "analytics.organization.agents", reads: true,
			about: "Reads the agent apps installed, the messages each wrote by kind of conversation, and how many people write to one in an average week.", input: days(nil)},
	}
}
