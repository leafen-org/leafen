package appdoc

import "slices"

// Warnings are what Slack's manifest editor warns of without refusing: an
// agent that misses what an agent's Messages tab works by — its bot acting
// as an agent (assistant:write), and hearing its direct messages and its
// App Home being opened. The manifest is saved as it is.
func (manifest Manifest) Warnings() []Problem {
	warnings := []Problem{}
	if manifest.Features.Agent == nil {
		return warnings
	}
	const at = "/features/agent_view"
	if !slices.Contains(manifest.OAuth.Scopes.Bot, "assistant:write") {
		warnings = append(warnings, Problem{Message: "Agent View should include `assistant:write` bot scope", Pointer: at})
	}
	for _, event := range []string{"message.im", "app_home_opened"} {
		if !slices.Contains(manifest.Settings.Events.Bot, event) {
			warnings = append(warnings, Problem{Message: "Agent View should use `" + event + "` bot event subscription", Pointer: at})
		}
	}
	return warnings
}
