// The scope each event an app may hear needs, as the messenger gives it ("" for
// none): an event picked brings the scope it needs, in the windows and on the
// Event Subscriptions page — the messenger refuses a manifest that subscribes
// to one without it.
export const EVENT_SCOPES: Record<string, string> = {
  app_home_opened: "", app_mention: "app_mentions:read", "message.channels": "channels:history", "message.groups": "groups:history", "message.im": "im:history",
  "message.mpim": "mpim:history", reaction_added: "reactions:read", reaction_removed: "reactions:read", pin_added: "pins:read", pin_removed: "pins:read",
  member_joined_channel: "channels:read", member_left_channel: "channels:read", channel_created: "channels:read", channel_rename: "channels:read",
  channel_archive: "channels:read", channel_unarchive: "channels:read", channel_deleted: "channels:read", channel_shared: "channels:read",
  channel_unshared: "channels:read", group_rename: "groups:read", group_archive: "groups:read", group_unarchive: "groups:read", im_created: "im:read",
  team_join: "users:read", user_change: "users:read", user_status_changed: "users:read", subteam_created: "usergroups:read", subteam_updated: "usergroups:read",
  file_shared: "files:read", file_created: "files:read", file_deleted: "files:read", emoji_changed: "emoji:read", link_shared: "links:read",
  assistant_thread_started: "assistant:write", assistant_thread_context_changed: "assistant:write", app_uninstalled: "", tokens_revoked: "",
  channel_left: "channels:read", group_deleted: "groups:read", channel_history_changed: "channels:history", group_history_changed: "groups:history",
  im_history_changed: "im:history", group_left: "groups:read", im_open: "im:read", im_close: "im:read", group_open: "groups:read", group_close: "groups:read",
  team_rename: "team:read", team_domain_change: "team:read", email_domain_changed: "team:read", user_huddle_changed: "users:read",
  user_guest_status_changed: "users:read", user_profile_changed: "users:read", subteam_members_changed: "usergroups:read", subteam_self_added: "usergroups:read",
  subteam_self_removed: "usergroups:read", message_metadata_posted: "metadata.message:read", message_metadata_updated: "metadata.message:read",
  message_metadata_deleted: "metadata.message:read", file_unshared: "files:read", file_change: "files:read", file_public: "files:read", dnd_updated_user: "dnd:read",
  dnd_updated: "dnd:read", "message.session": "channels:history", code_channel_action: "code_channels:manage", shared_channel_invite_accepted: "",
  shared_channel_invite_approved: "", shared_channel_invite_declined: "", shared_channel_invite_received: "", shared_channel_invite_requested: "",
  app_context_changed: "assistant:write", agent_session_stopped: "chat:write", agent_session_title_changed: "chat:write", star_added: "stars:read",
  star_removed: "stars:read",
};

/** Scopes with those the events need added after them, each once. */
export function withEventScopes(scopes: string[], events: string[]): string[] {
  const more = events.map((event) => EVENT_SCOPES[event]).filter((scope): scope is string => Boolean(scope) && !scopes.includes(scope));
  return [...scopes, ...new Set(more)];
}
