// What administrators did, the latest first.
import { fileNameInLine } from "@leafen/shared-web/fileNames";
import { callMethod, list, nextCursor } from "./adminCalls";
import { ReadEnd } from "../ReadEnd";
import { useRead } from "../useRead";
import type { Word } from "../words";
import { AdminHead, type AdminShared } from "./AdminPage";

type Entry = { id: string; date_create: number; action: string; actor: { user?: { name?: string } }; entity: Record<string, { name?: string; id?: string }>; details: Record<string, unknown> };

const SAID: Record<string, Word> = {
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

export default function Logs({ t, language }: AdminShared) {
  const read = useRead<Entry>("logs", async (cursor) => {
    const answer = await callMethod("admin.logs.list", cursor ? { cursor } : {});
    return answer.ok ? { items: list<Entry>(answer, "entries") ?? [], next: nextCursor(answer) } : { why: answer.error };
  });
  const saidOf = (one: Entry) => ((one.entity.type as unknown) === "file" && OF_FILES[one.action]) || SAID[one.action];
  // A file's name goes into its line as a file's name does (fileNameInLine).
  const what = (one: Entry) => {
    const entity = Object.values(one.entity).find((value) => value && typeof value === "object");
    return ((one.entity.type as unknown) === "file" ? fileNameInLine(entity?.name ?? "") : entity?.name) || entity?.id || "";
  };
  return (
    <>
      <AdminHead title={t("adminLogs")} help={t("adminLogsHelp")} />
      <div className="m-admin-table">
        <table>
          <thead><tr><th>{t("logWhen")}</th><th>{t("logWho")}</th><th>{t("logWhat")}</th></tr></thead>
          <tbody>
            {read.items.map((one) => (
              <tr key={one.id}>
                <td>{new Intl.DateTimeFormat(language, { dateStyle: "medium", timeStyle: "short" }).format(new Date(one.date_create * 1000))}</td>
                <td>{one.actor.user?.name || (typeof one.details?.usergroup_name === "string" && t("logByGroup", { group: one.details.usergroup_name }))}</td>
                <td>{saidOf(one) ? t(saidOf(one)!, { name: what(one) }) : `${one.action} ${what(one)}`}</td>
              </tr>
            ))}
          </tbody>
        </table>
        <ReadEnd t={t} read={read} words={t("logsFailed")} />
        {read.known && read.items.length === 0 && <p className="m-empty">{t("logNone")}</p>}
      </div>
    </>
  );
}
