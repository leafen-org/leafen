import type { TFunction } from "i18next";
import type { AdministratorAuditEvent } from "../../administratorWire.generated";
import { personDistinction } from "@/lib/peopleDirectory";
import { authAuditMethodText, authAuditOutcomeText, authAuditPhaseText, authAuditReasonText, authAuditSignInText } from "@/lib/authAuditText";
import { shownAddress } from "@/lib/shownAddress";

/** A catalog key and its value for one line of an audit event's details. */
export type AdministratorAuditDetail = readonly [key: string, value: string];

const accountActions: Record<string, string> = {
  setup: "auditInstanceMasterBootstrap",
  create: "auditInstanceUserCreate",
  "sessions-revoke": "auditInstanceUserSessionsRevoke",
  "session-revoke": "auditInstanceUserSessionRevoke",
  "password-reset": "auditInstanceUserPasswordReset",
  "password-reset-command": "auditInstanceUserPasswordResetCommand",
  "two-step-off": "auditInstanceUserTwoStepOff",
  "device-code": "auditInstanceUserDeviceCode",
  "device-code-command": "auditInstanceUserDeviceCodeCommand",
  "device-code-owner": "auditInstanceUserDeviceCodeOwner",
  // Put in the log at a login page's ask; its login line beside it names the address that asked.
  "device-code-server-log": "auditInstanceUserDeviceCodeServerLog",
  "device-code-own-window": "auditInstanceUserDeviceCodeOwnWindow",
  "delete-start": "auditInstanceUserDelete",
  "administrator-grant": "auditInstanceAdminGrant",
  "administrator-revoke": "auditInstanceAdminRevoke",
  // The server's ownership handed to the target by its owner, or set from the server's command line (administrator_account_role.go).
  "owner-handover": "auditInstanceOwnerHandover",
  "owner-command": "auditInstanceOwnerCommand",
};

const settingsFields: Record<string, string> = {
  signup_policy: "auditInstanceSignupPolicyUpdate",
  signup_contact: "auditSignupContactUpdate",
  server_name: "auditServerNameUpdate",
  member_add_policy: "auditInstanceMemberAddPolicyUpdate",
  request_log_retention_days: "auditRequestLogRetentionUpdate",
  request_log_successful: "auditRequestLogSuccessfulUpdate",
  read_log: "auditReadLogUpdate",
  outward_connections: "auditOutwardConnectionsUpdate",
  push_relay: "auditPushRelayUpdate",
  // A service turned on or off for the whole server, from and to the services off (administrator_service_switches.go).
  services: "auditServicesUpdate",
  google_return_address: "auditSignInReturnUpdate",
  oidc_return_address: "auditSignInReturnUpdate",
  git_install: "auditGitInstall",
  // A backup schedule's save: its place by kind, its password by whether there is one (server_audit_backup_settings.go).
  backups: "auditBackupsUpdate",
  backup_place: "auditBackupPlaceUpdate",
  backup_schedule: "auditBackupScheduleUpdate",
  backup_password: "auditBackupPasswordUpdate",
  switcher_lists: "auditSwitcherListsUpdate",
  // A standby that took over, and an agent a server administrator connected (server_audit_administrator_changes.go).
  standby_takeover: "auditStandbyTakeover",
  administrator_agent_connection: "auditAdministratorAgentConnection",
  // A restore and its undoing, kept in the data they brought back; one of a service's data alone names the service (server_audit_restore.go).
  restore: "auditChangeRestore",
  restore_undo: "auditRestoreUndo",
  // The commercial license file put in, replaced or taken out (numbers), and its number found revoked or not (commercial_license_store.go).
  commercial_license: "auditCommercialLicenseUpdate",
  commercial_license_revoked: "auditCommercialLicenseRevokedUpdate",
  // The rest of the server settings' saves (server_audit.go recordServerSettingsAudit), each by its name.
  require_email_verification: "auditRequireEmailVerificationUpdate",
  smtp: "auditSMTPUpdate",
  google: "auditGoogleSignInUpdate",
  oidc: "auditOIDCSignInUpdate",
  place_search: "auditPlaceSearchUpdate",
  map: "auditMapUpdate",
  update_check: "auditUpdateCheckUpdate",
  sponsor_credit: "auditSponsorCreditUpdate",
  // An administrator's change in a workspace: from its name, to the page's or file's (administrator_workspace_content.go).
  workspace_trash_page: "auditWorkspaceTrashPage",
  workspace_delete_page: "auditWorkspaceDeletePage",
  workspace_take_over_page: "auditWorkspaceTakeOverPage",
  workspace_delete_file: "auditWorkspaceDeleteFile",
  workspace_disable_public: "auditWorkspaceDisablePublic",
};

/** A server audit line's value in words: on and off as the organization's log says them, a policy by its name. */
const settingsValueWords: Record<string, string> = {
  true: "auditSettingOn", false: "auditSettingOff", enabled: "auditSettingOn", disabled: "auditSettingOff",
};
const settingsPolicyWords: Record<string, Record<string, string>> = {
  signup_policy: { public: "auditSignupPublic", closed: "auditSignupInvited" },
};

function settingsValue(field: string, value: string, t: TFunction) {
  const key = settingsPolicyWords[field]?.[value] ?? settingsValueWords[value];
  return key ? t(key) : value;
}

// An administrator's change the route kept by itself, named by its route
// ("PUT /admin/tunnel"): each in words, any other as a server change, its
// route not shown (2026-12-09: "대상: POST /admin/reports" said nothing a
// person reads). A workspace's content changed before its change kept a line
// of its own names what it did there.
const administratorChanges: ReadonlyArray<readonly [route: RegExp, key: string]> = [
  [/^(PUT|POST|DELETE) \/admin\/tunnel\b/u, "auditChangeOutsideAccess"],
  [/^\S+ \/admin\/apps\b/u, "auditChangeApps"],
  [/^\S+ \/admin\/backups\/replication\b/u, "auditChangeReplication"],
  [/^POST \/admin\/backups\/standby\/code$/u, "auditChangeStandbyCode"],
  [/^PUT \/admin\/backups\/standby\/join$/u, "auditChangeStandbyPaired"],
  [/^DELETE \/admin\/backups\/standby(\/join)?$/u, "auditChangeStandbyUnpaired"],
  [/^PUT \/admin\/backups\/standby\/auto$/u, "auditChangeStandbyAuto"],
  [/^POST \/admin\/backups\/standby\/takeover$/u, "auditChangeStandbyTakeoverByHand"],
  [/^POST \/admin\/backups(\/schedule\/run)?$/u, "auditChangeBackupRun"],
  [/^\S+ \/admin\/backups\/protection\b/u, "auditChangeBackupProtection"],
  [/^\S+ \/admin\/backups\/(replica|schedule)\/restore\b/u, "auditChangeRestore"],
  [/^POST \/admin\/backups\/[^/]+\/(cancel|retry)$/u, "auditChangeBackupJob"],
  [/^POST \/admin\/settings\/smtp-test$/u, "auditChangeSMTPTest"],
  [/^\S+ \/admin\/server-move\b/u, "auditChangeServerMove"],
  [/^POST \/admin\/product-exports$/u, "auditChangeProductExport"],
  [/^POST \/admin\/workspaces\/[^/]+\/pages\/[^/]+\/trash$/u, "auditWorkspaceTrashPage"],
  [/^POST \/admin\/workspaces\/[^/]+\/pages\/[^/]+\/delete-permanently$/u, "auditWorkspaceDeletePage"],
  [/^POST \/admin\/workspaces\/[^/]+\/pages\/[^/]+\/take-over$/u, "auditWorkspaceTakeOverPage"],
  [/^POST \/admin\/workspaces\/[^/]+\/files\/[^/]+\/delete$/u, "auditWorkspaceDeleteFile"],
  [/^POST \/admin\/workspaces\/[^/]+\/public\/[^/]+\/[^/]+\/disable$/u, "auditWorkspaceDisablePublic"],
  [/^\S+ \/admin\/workspaces\//u, "auditChangeWorkspaceContent"],
  [/^\S+ \/admin\/sso\b/u, "auditChangeSSO"],
];

function administratorChangeKey(route: string) {
  return administratorChanges.find(([pattern]) => pattern.test(route))?.[1];
}

// What a settings change's values are shown as.
const settingsValueKeys: Record<string, string> = {
  signup_policy: "auditSignupPolicyRef",
  signup_contact: "auditDetailChange",
  server_name: "auditDetailChange",
  request_log_retention_days: "auditDetailChange",
  request_log_successful: "auditDetailChange",
  google_return_address: "auditDetailChange",
  oidc_return_address: "auditDetailChange",
  git_install: "auditDetailChange",
  backup_place: "auditDetailChange",
  backup_schedule: "auditDetailChange",
  commercial_license: "auditDetailChange",
  commercial_license_revoked: "auditDetailRevoked",
};

// What a line of an SSO connection says was done (organization/enterprise_scim_*.go, company_groups.go, internal/app/company_group_changes.go).
const ssoChanges: Record<string, string> = {
  "scim.user.created": "auditDirectoryPersonSent",
  "scim.user.updated": "auditDirectoryPersonChanged",
  "account_email.scim": "auditDirectoryPersonChanged",
  "scim.user.updated.deactivated": "auditDirectoryPersonOff",
  "scim.user.updated.active": "auditDirectoryPersonOn",
  "scim.group.updated": "auditCompanyGroupByDirectory",
  "scim.group.deleted": "auditCompanyGroupByDirectory",
  "claim.groups": "auditCompanyGroupByLogin",
  "claim.groups.expired": "auditCompanyGroupExpired",
  "company_group.made": "auditCompanyGroupMade",
  "company_group.renamed": "auditCompanyGroupChanged",
  "company_group.members": "auditCompanyGroupChanged",
  "company_group.deleted": "auditCompanyGroupDeleted",
  "scim.configuration.updated": "auditScimSettings",
  "scim.token.created": "auditScimSettings",
  "scim.token.revoked": "auditScimSettings",
  "claim.configuration.updated": "auditGroupsClaimSettings",
};

/** Whom or which group such a line is of, and how many came on the group and went: "company_group:<id> <name> (+3 -1)". */
function ssoChangeDetails(event: AdministratorAuditEvent, target: string, t: TFunction): AdministratorAuditDetail[] {
  const group = /^company_group:\S+ (.*?)(?: \(\+\d+ -\d+\))?$/u.exec(event.toValue)?.[1];
  const counts = / \(\+(\d+) -(\d+)\)$/u.exec(event.toValue);
  const named = target || group || (ssoChanges[event.action.slice("sso.".length)] ? "" : event.action.slice("sso.".length));
  return [
    ...(named ? [["auditDetailTarget", named] as AdministratorAuditDetail] : []),
    ...(counts ? [["auditDetailChange", t("auditCompanyGroupCounts", { came: counts[1], went: counts[2] })] as AdministratorAuditDetail] : []),
  ];
}

/** The catalog key that names what an audit event records. */
export function administratorAuditLabelKey(event: AdministratorAuditEvent): string {
  if (event.kind === "sign_in") return "auditLoginAttempt";
  if (event.kind === "settings" && event.action === "administrator_change") return administratorChangeKey(event.toValue) ?? "auditAdministratorChange";
  // What was done in an SSO connection or to its people, by its directory, its logins or its administrators (sso_connections.go).
  if (event.kind === "settings" && event.action.startsWith("sso.")) return ssoChanges[event.action.slice("sso.".length)] ?? "auditChangeSSO";
  if (event.kind === "settings") return settingsFields[event.action] ?? "auditSettingsUpdate";
  if (event.action === "state") {
    return event.toValue === "disabled" ? "auditInstanceUserDisable" : "auditInstanceUserRestore";
  }
  return accountActions[event.action] ?? "auditSettingsUpdate";
}

function person(name: string, email: string, id: string, t: TFunction) {
  if (name && email) return `${name} · ${email}`;
  // No email: another of the same name is told apart as the people lists do.
  const distinction = name && id ? personDistinction(id) : null;
  if (distinction) return `${name} · ${distinction}`;
  return name || email || (id ? t("auditUnknownPerson") : "");
}

/** The detail lines an audit event shows under its label (a sign-in's way,
 * step, result and reason in words, as the sign-in history says them). */
export function administratorAuditDetails(event: AdministratorAuditEvent, t: TFunction): AdministratorAuditDetail[] {
  const details: AdministratorAuditDetail[] = [];
  const actor = person(event.actorName, event.actorEmail, event.actorId, t);
  const target = person(event.targetName, event.targetEmail, event.targetId, t);
  if (event.kind === "sign_in") {
    if (target) details.push(["auditDetailTarget", target]);
    // An account's right first step that 2-step verification asked on from says so, as its history does;
    // a sign-in provider's start, before any account, stays a step's success.
    const continued = event.outcome === "success" && event.phase === "request" && event.targetId;
    details.push(["auditDetailMethod", authAuditMethodText(t, event.method)], ["auditDetailPhase", authAuditPhaseText(t, event.phase)],
      ["auditDetailOutcome", continued ? authAuditSignInText(t, event.outcome, event.phase, event.reasonCode) : authAuditOutcomeText(t, event.outcome)]);
    if (event.reasonCode) details.push(["accountHistory.reason", authAuditReasonText(t, event.method, event.reasonCode, event.reasonStatus)]);
    if (event.ip) details.push(["auditDetailPrincipal", shownAddress(t, event.ip, event.addressHidden)]);
    return details;
  }
  // A connection's directory did it, not a person.
  if (event.actorId === "scim") details.push(["auditDetailActor", t("ssoDirectory.byScim")]);
  else if (actor) details.push(["auditDetailActor", actor]);
  if (event.kind === "settings" && event.action === "administrator_change") return details;
  if (event.kind === "settings" && event.action.startsWith("workspace_") && settingsFields[event.action]) {
    if (event.fromValue) details.push(["auditDetailWorkspace", event.fromValue]);
    if (event.toValue) details.push(["auditDetailTarget", event.toValue]);
    return details;
  }
  if (event.kind === "settings" && event.action.startsWith("sso.")) {
    details.push(...ssoChangeDetails(event, target, t));
    return details;
  }
  if (event.kind === "settings" && event.action === "administrator_agent_connection") {
    if (event.toValue) details.push(["auditDetailTarget", event.toValue]);
    return details;
  }
  if (event.kind === "settings" && (event.action === "restore" || event.action === "restore_undo")) {
    if (event.fromValue) details.push(["auditDetailService", event.fromValue]);
    if (event.toValue) details.push(["auditDetailBackup", event.toValue]);
    return details;
  }
  if (event.kind === "settings") {
    // Every setting the server keeps a line of has its name; one added later without one shows its field.
    if (!settingsFields[event.action]) details.push(["auditDetailTarget", event.action]);
    if (event.fromValue !== event.toValue) {
      const from = settingsValue(event.action, event.fromValue, t), to = settingsValue(event.action, event.toValue, t);
      // A setting turned on or off says so as the organization's log does: "바뀜: 끔 → 켬".
      const words = from !== event.fromValue || to !== event.toValue;
      details.push([words ? "auditDetailChange" : settingsValueKeys[event.action] ?? "auditDetailEnabled", `${from} → ${to}`]);
    }
    return details;
  }
  if (target && event.targetId !== event.actorId) details.push(["auditDetailTarget", target]);
  return details;
}
