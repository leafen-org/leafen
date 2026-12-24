// The audit log's records in words: what each action is said as, and by whom.
import { fileNameInLine } from "@leafen/shared-web/fileNames";

import type { Word, Words } from "../words";

export type Entry = { id: string; date_create: number; action: string; actor: { user?: { name?: string } }; entity: Record<string, { name?: string; id?: string }>; details: Record<string, unknown> };

const SAID: Record<string, Word> = {
  owner_transferred: "logOwnerPassed",
  "pref.settings": "logSettings",
  "pref.account_permission": "logAccountTypes",
  "pref.frontline_access": "logFrontlineRules",
  domain_changed: "logDomain",
  workspace_deleted: "logWorkspaceGone",
  user_frontline_changed: "logFrontline",
  user_access_paused: "logPaused",
  user_access_resumed: "logResumed",
  user_channel_join: "logJoined",
  app_deployed: "logAppDeployed",
  app_manager_connected: "logAppManager",
  app_manifest_created: "logAppMade",
  app_manifest_updated: "logAppChanged",
  app_collaborator_added: "logAppGiven",
  app_collaborator_removed: "logAppTaken",
  app_taken_over: "logAppOver",
  app_deleted: "logAppDeleted",
  app_secret_renewed: "logAppSecret",
  app_level_token_created: "logAppToken",
  app_level_token_revoked: "logAppTokenGone",
  app_tokens_revoked: "logAppTokensGone",
  app_added_to_workspaces: "logAppPlaced",
  app_removed_from_workspaces: "logAppUnplaced",
  role_change_to_owner: "logOwner",
  role_change_to_admin: "logAdmin",
  role_change_to_user: "logMember",
  role_change_to_guest: "logGuest",
  guest_expiration_set: "logGuestUntil",
  user_deactivated: "logDeactivated",
  user_reactivated: "logRestored",
  "pref.rules": "logRules",
  workspace_renamed: "logRenamed",
  workspace_customized: "logCustomized",
  workspace_icon_changed: "logIcon",
  app_installed: "logAppInstalled",
  app_uninstalled: "logAppRemoved",
  app_approved: "logAppYes",
  app_restricted: "logAppNo",
  app_resolution_cleared: "logAppCleared",
  manual_export_started: "logExport",
  import_started: "logImport",
  profile_fields_changed: "logFields",
  channel_rename: "logChannelRenamed",
  channel_archive: "logChannelArchived",
  channel_unarchive: "logChannelBack",
  channel_deleted: "logChannelDeleted",
  channel_created: "logChannelMade",
  channel_moved: "logChannelMoved",
  user_added_to_team: "logUserAddedToTeam",
  user_joined_team: "logUserJoinedTeam",
  user_left_team: "logUserLeftTeam",
  user_removed_from_team: "logUserRemovedFromTeam",
  usergroup_workspace_connected: "logGroupConnected",
  usergroup_workspace_disconnected: "logGroupDisconnected",
  usergroup_workspace_required: "logGroupRequired",
  usergroup_workspace_optional: "logGroupOptional",
  usergroup_channels_changed: "logGroupChannels",
  usergroup_mention_on: "logGroupMention",
  usergroup_mention_off: "logGroupNoMention",
  private_channel_converted_to_public: "logChannelPublic",
  channel_retention_changed: "logChannelKeeps",
  channel_posting_pref_changed: "logChannelRules",
  legal_hold_policy_created: "logHold",
  discovery_export_created: "logDiscovery",
  invite_request_approved: "logInviteYes",
  invite_request_denied: "logInviteNo",
  dlp_rule_created: "logDlp",
  dlp_rule_edited: "logDlpChanged",
  dlp_rule_deleted: "logDlpGone",
  dlp_violation_dismiss: "logDlpSeen",
  dlp_violation_restore: "logDlpBack",
  dlp_violation_delete: "logDlpDropped",
  barrier_created: "logBarrier",
  barrier_updated: "logBarrier",
  barrier_deleted: "logBarrierGone",
  workflow_unpublished: "logWorkflowOff",
  workflow_collaborator_added: "logWorkflowHanded",
  workflow_collaborator_removed: "logWorkflowTaken",
  legal_hold_policy_updated: "logHoldChanged",
  legal_hold_policy_released: "logHoldReleased",
  slack_connected: "logSlack",
  file_public_link_created: "logFileLink",
  file_public_link_revoked: "logFileLinkGone",
  slack_disconnected: "logSlackLeft",
  slack_channel_connected: "logSlackChannel",
  slack_channel_disconnected: "logSlackChannelLeft",
};

// What was found in a file or a canvas is settled by its name.
const OF_FILES: Record<string, Word> = { dlp_violation_dismiss: "logDlpFileSeen", dlp_violation_restore: "logDlpFileBack", dlp_violation_delete: "logDlpFileDropped" };

// Where an app is told things from a change on, and whether by a connection of its own.
const toldAt = (one: Entry): string => [...new Set(Object.values((one.details?.new_addresses ?? {}) as Record<string, string>))].join(", ");
const appTold = (one: Entry): Word | undefined =>
  one.action !== "app_manifest_updated" ? undefined : one.details?.socket_mode_enabled === true ? "logAppSocket" : toldAt(one) ? "logAppAddresses" : undefined;

/** The words a record is said in, none for one this screen doesn't know. */
const saidOf = (one: Entry): Word | undefined => ((one.entity.type as unknown) === "file" && OF_FILES[one.action]) || appTold(one)
  // Transferred in the server's own admin pages, by its owner, whoever they are here.
  || (one.action === "owner_transferred" && one.details?.by_server_owner === true ? "logOwnerPassedByServer" : SAID[one.action]);

/** What a record says was done, to what; a file's name as a file's goes into a line (fileNameInLine). */
export function whatWasDone(t: Words, one: Entry): string {
  const entity = Object.values(one.entity).find((value) => value && typeof value === "object");
  const name = ((one.entity.type as unknown) === "file" ? fileNameInLine(entity?.name ?? "") : entity?.name) || entity?.id || "";
  const said = saidOf(one);
  return said ? t(said, { name, to: toldAt(one), who: typeof one.details?.user_name === "string" ? one.details.user_name : "" }) : `${one.action} ${name}`;
}

/** Who did it: a person, or a group whose people come and go by it. */
export const whoDid = (t: Words, one: Entry): string =>
  one.actor.user?.name || (typeof one.details?.usergroup_name === "string" ? t("logByGroup", { group: one.details.usergroup_name }) : "");
