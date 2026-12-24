package appdoc

import (
	"slices"
	"strings"
)

// builtinScopes are the bot scopes a built-in function needs its app to ask
// for, as the Web API's validation of a manifest names them; one that needs
// none has no line.
var builtinScopes = map[string][]string{
	"add_bookmark":               {"bookmarks:write"},
	"add_pin":                    {"pins:write"},
	"add_user_to_usergroup":      {"usergroups:write"},
	"archive_channel":            {"channels:manage", "groups:write"},
	"canvas_copy":                {"canvases:read", "canvases:write"},
	"canvas_create":              {"canvases:read", "canvases:write"},
	"canvas_update_content":      {"canvases:write"},
	"channel_canvas_create":      {"canvases:read", "canvases:write"},
	"create_channel":             {"channels:manage", "groups:write"},
	"invite_user_to_channel":     {"channels:write.invites", "groups:write.invites"},
	"remove_user_from_usergroup": {"usergroups:write"},
	"reply_in_thread":            {"chat:write"},
	"send_dm":                    {"chat:write"},
	"send_ephemeral_message":     {"chat:write"},
	"send_message":               {"chat:write"},
	"share_canvas":               {"chat:write", "im:write", "groups:write", "canvases:write"},
	"share_canvas_in_thread":     {"chat:write", "im:write", "groups:write", "canvases:write"},
	"update_channel_topic":       {"channels:write.topic", "groups:write.topic"},
}

// MissingBuiltinScopes is a problem's code where a step's built-in function
// needs a bot scope its app doesn't ask for.
const MissingBuiltinScopes = "missing_scopes_for_builtin"

// asksFor says whether bot scopes hold one, by itself or within a wider one:
// what may manage channels, or write private ones, may write their topics and
// invitations.
func asksFor(scopes []string, wanted string) bool {
	if slices.Contains(scopes, wanted) {
		return true
	}
	of, part, narrow := strings.Cut(wanted, ":write.")
	return narrow && part != "" && (slices.Contains(scopes, of+":write") || of == "channels" && slices.Contains(scopes, "channels:manage"))
}

// missingBuiltinScopes are the bot scopes a step's function needs that the
// manifest doesn't ask for, "" for none.
func (manifest Manifest) missingBuiltinScopes(function string) string {
	missing := []string{}
	for _, scope := range builtinScopes[function] {
		if !asksFor(manifest.OAuth.Scopes.Bot, scope) {
			missing = append(missing, scope)
		}
	}
	return strings.Join(missing, ",")
}
