package appdoc

import (
	"fmt"
	"slices"
	"unicode"
	"unicode/utf8"
)

// EventScopes are the scope each event an app may hear asks for, by its name
// in a manifest ("" for none): the app hears it only with that scope, and a
// manifest that subscribes to it without asking for the scope is refused, as
// Slack's is.
var EventScopes = map[string]string{
	"app_mention": "app_mentions:read", "message.channels": "channels:history", "message.groups": "groups:history", "message.im": "im:history", "message.mpim": "mpim:history",
	"reaction_added": "reactions:read", "reaction_removed": "reactions:read", "pin_added": "pins:read", "pin_removed": "pins:read",
	"member_joined_channel": "channels:read", "member_left_channel": "channels:read", "channel_created": "channels:read", "channel_rename": "channels:read",
	"channel_archive": "channels:read", "channel_unarchive": "channels:read", "channel_deleted": "channels:read", "channel_left": "channels:read", "group_deleted": "groups:read",
	"channel_history_changed": "channels:history", "group_history_changed": "groups:history", "im_history_changed": "im:history",
	"group_rename": "groups:read", "group_archive": "groups:read", "group_unarchive": "groups:read", "group_left": "groups:read", "im_created": "im:read",
	// A person's own direct message put on their list or off it — a group one by
	// Slack's older name for it, a group.
	"im_open": "im:read", "im_close": "im:read", "group_open": "groups:read", "group_close": "groups:read",
	"team_rename": "team:read", "team_domain_change": "team:read", "email_domain_changed": "team:read",
	"team_join": "users:read", "user_change": "users:read", "user_huddle_changed": "users:read", "user_guest_status_changed": "users:read",
	"user_profile_changed": "users:read", "user_status_changed": "users:read",
	"subteam_created": "usergroups:read", "subteam_updated": "usergroups:read", "subteam_members_changed": "usergroups:read",
	"subteam_self_added": "usergroups:read", "subteam_self_removed": "usergroups:read",
	"message_metadata_posted": "metadata.message:read", "message_metadata_updated": "metadata.message:read", "message_metadata_deleted": "metadata.message:read",
	"file_shared": "files:read", "file_unshared": "files:read", "file_created": "files:read", "file_deleted": "files:read", "file_change": "files:read", "file_public": "files:read",
	"emoji_changed": "emoji:read", "dnd_updated_user": "dnd:read", "dnd_updated": "dnd:read",
	"link_shared": "links:read", "assistant_thread_started": "assistant:write", "message.session": "channels:history", "code_channel_action": "code_channels:manage",
	"channel_shared": "channels:read", "channel_unshared": "channels:read",
	// Slack's shared channels' invitations ask no scope.
	"shared_channel_invite_accepted": "", "shared_channel_invite_approved": "", "shared_channel_invite_declined": "", "shared_channel_invite_received": "",
	"shared_channel_invite_requested": "", "app_context_changed": "assistant:write", "agent_session_stopped": "chat:write", "agent_session_title_changed": "chat:write",
	"assistant_thread_context_changed": "assistant:write", "star_added": "stars:read", "star_removed": "stars:read",
}

// checkEventScopes names each event a manifest subscribes to without the
// scope it asks for — its bot's events of the bot's scopes, the others of a
// person's —, and metadata subscribed to of any app and any type at once, as
// Slack's manifest refuses them.
func (manifest Manifest) checkEventScopes(wrong func(pointer, format string, args ...any)) {
	events, scopes := manifest.Settings.Events, manifest.OAuth.Scopes
	for _, side := range []struct {
		events, scopes []string
	}{{events.Bot, append(slices.Clone(scopes.Bot), scopes.BotOptional...)}, {events.User, append(slices.Clone(scopes.User), scopes.UserOptional...)}} {
		for _, event := range side.events {
			if scope := EventScopes[event]; scope != "" && !slices.Contains(side.scopes, scope) {
				wrong("/settings/event_subscriptions", "%s event is missing scope(s): %s", capitalized(event), scope)
			}
		}
	}
	for at, one := range events.Metadata {
		if one.App == "*" && one.Type == "*" {
			wrong(fmt.Sprintf("/settings/event_subscriptions/metadata_subscriptions/%d", at), "App ID and event type cannot both be wildcards")
		}
	}
}

// capitalized is a word with its first letter a capital, as Slack names an
// event in what it says of one.
func capitalized(word string) string {
	first, size := utf8.DecodeRuneInString(word)
	return string(unicode.ToUpper(first)) + word[size:]
}
