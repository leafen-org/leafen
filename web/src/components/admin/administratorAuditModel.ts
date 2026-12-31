import type { TFunction } from "i18next";
import type { AdministratorAuditEvent } from "../../administratorWire.generated";
import { personDistinction } from "@/lib/peopleDirectory";
import { authAuditMethodText, authAuditOutcomeText, authAuditPhaseText, authAuditReasonText, authAuditSignInText } from "@/lib/authAuditText";
import { shownAddress } from "@/lib/shownAddress";
import { fromTo } from "../../../../shared-web/src/fromTo";
import { serviceDataName } from "./serviceDataName";
import { appAuditDetails, appAuditLabelKey, appNamed, isAppAudit, type AuditAppDetail } from "./administratorAuditApps";

/** A catalog key and its value for one line of an audit event's details: words, or names someone else chose. */
export type AdministratorAuditDetail = AuditAppDetail;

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
  // Before anything it owned was handed on (administrator_account_cleanup_begin.go).
  "delete-cancel": "auditInstanceUserDeleteCancel",
  // One that had stopped goes on, with who takes over what is left.
  "delete-continue": "auditInstanceUserDeleteContinue",
  "administrator-grant": "auditInstanceAdminGrant",
  "administrator-revoke": "auditInstanceAdminRevoke",
  // The server's ownership handed to the target by its owner, or set from the server's command line (administrator_account_role.go).
  "owner-handover": "auditInstanceOwnerHandover",
  "owner-command": "auditInstanceOwnerCommand",
  // Whether someone is one of the organization's people, chosen by an administrator (account_belongings_choices.go).
  "belongs-company": "auditInstanceUserBelongsCompany",
  "belongs-outside": "auditInstanceUserBelongsOutside",
  "belongs-undecided": "auditInstanceUserBelongsUndecided",
  // An update found only someone from outside had made them a member (company_word_accounts.go).
  "belongs-outside-word": "auditInstanceUserBelongsOutsideWord",
  // An update took them for someone from outside, as they had been made a guest of the organization (guest_words.go).
  "belongs-made-guest": "auditInstanceUserBelongsMadeGuest",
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
  // What someone in no workspace answered an agent, and the agent they connected, as an organization's log words them.
  agent_request_allowed: "auditEvents.agent.connection.request_allowed",
  agent_request_declined: "auditEvents.agent.connection.request_declined",
  agent_connection: "auditEvents.connection.create",
  // What came of such an agent's connection (organization_audit_connection_ended.go).
  agent_connection_ended: "auditEvents.connection.disconnect",
  agent_connection_refreshed: "auditEvents.connection.refresh",
  agent_connection_expired: "auditEvents.connection.expire",
  agent_connection_changed: "auditEvents.connection.change",
  // A restore and its undoing, kept in the data they brought back; one of a service's data alone names the service (server_audit_restore.go).
  restore: "auditChangeRestore",
  restore_undo: "auditRestoreUndo",
  // A reset, in the data it left, with the backup made before it.
  server_reset: "auditServerReset",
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
  // Asked for, called off before the server started again, or started again for: the restore's own line, in the data it
  // brought back, is what says one was made.
  [/^DELETE \/admin\/backups\/schedule\/restore$/u, "auditRestoreCalledOff"],
  [/^POST \/admin\/backups\/schedule\/restore\/undo$/u, "auditRestoreUndoAsked"],
  [/^POST \/admin\/backups\/schedule\/restore\/restart$/u, "auditRestoreRestart"],
  [/^POST \/admin\/(backups\/(replica|schedule)|server-reset\/backup)\/restore\b/u, "auditRestoreAsked"],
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
  // Kept before the deletion's own line said who took over what.
  [/^\S+ \/admin\/accounts\/[^/]+\/cleanup\//u, "auditInstanceUserDeleteContinue"],
  [/^DELETE \/admin\/backups\/schedule\/restore\/kept\//u, "auditChangeKeptDataRemoved"],
  [/^POST \/admin\/backups\/schedule\/suggestion\/dismiss$/u, "auditChangeBackupSuggestion"],
  [/^POST \/admin\/held-undos\//u, "auditChangeHeldUndo"],
  [/^POST \/admin\/services\/restart$/u, "auditChangeRestart"],
  [/^POST \/admin\/server-version\/update$/u, "auditChangeServerUpdate"],
  [/^POST \/admin\/server-reset$/u, "auditChangeServerReset"],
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
  // A login that confirmed it's the person, answered by the company without asking them again (internal/app/person_check_sso.go).
  "login.not_asked_again": "auditCompanyLoginNotAskedAgain",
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

/** What a line of a service's workspace handed on starts with, the service after it (administrator_service_workspaces.go). */
const SERVICE_OWNER = "service_owner.";

/** The catalog key that names what an audit event records. */
export function administratorAuditLabelKey(event: AdministratorAuditEvent): string {
  if (event.kind === "sign_in") return "auditLoginAttempt";
  if (isAppAudit(event)) return appAuditLabelKey(event);
  if (event.kind === "settings" && event.action === "administrator_change") return administratorChangeKey(event.toValue) ?? "auditAdministratorChange";
  // What was done in an SSO connection or to its people, by its directory, its logins or its administrators (sso_connections.go).
  if (event.kind === "settings" && event.action.startsWith("sso.")) return ssoChanges[event.action.slice("sso.".length)] ?? "auditChangeSSO";
  if (event.kind === "settings" && event.action.startsWith(SERVICE_OWNER)) return "auditServiceOwner";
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

const UNSENT = ["mail", "webhook", "slack", "push"] as const;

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
  else if (event.commandLine) details.push(["auditDetailActor", t("auditByCommandLine")]);
  // Before the server had anyone: its first setup's screen, or an agent given the code that screen shows.
  else if (event.firstSetup) details.push(["auditDetailActor", t(event.firstSetup === "agent" ? "auditByFirstSetupAgent" : "auditByFirstSetup")]);
  if (event.through) details.push(["auditDetailAgent", { names: [event.through] }]);
  if (isAppAudit(event)) {
    // An app the server updated or stopped with no one asking.
    if (!event.actorId) details.push(["auditDetailActor", t("auditByServer")]);
    return [...details, ...appAuditDetails(event, t)];
  }
  if (event.kind === "settings" && event.action === "administrator_change") return details;
  if (event.kind === "settings" && event.action.startsWith("workspace_") && settingsFields[event.action]) {
    if (event.fromValue) details.push(["auditDetailWorkspace", event.fromValue]);
    if (event.toValue) details.push(["auditDetailTarget", event.toValue]);
    return details;
  }
  // The server's owner made someone the primary owner of a service's workspace, themselves too.
  if (event.kind === "settings" && event.action.startsWith(SERVICE_OWNER)) {
    details.push(["auditDetailService", serviceDataName(event.action.slice(SERVICE_OWNER.length), t)], ["auditDetailWorkspace", event.fromValue]);
    if (target) details.push(["auditDetailTarget", target]);
    return details;
  }
  if (event.kind === "settings" && event.action.startsWith("sso.")) {
    details.push(...ssoChangeDetails(event, target, t));
    return details;
  }
  if (event.kind === "settings" && /^(administrator_agent_connection|agent_connection(_(ended|refreshed|expired|changed))?|agent_request_(allowed|declined))$/u.test(event.action)) {
    if (event.toValue) details.push(["auditDetailTarget", { names: [event.toValue] }]);
    // Where the agent asked from, on the answer to it.
    if (event.fromValue) details.push(["auditDetailPrincipal", shownAddress(t, event.fromValue, event.addressHidden)]);
    return details;
  }
  if (event.kind === "settings" && ["restore", "restore_undo", "server_reset"].includes(event.action)) {
    if (event.app) details.push(...appNamed(event.app));
    else if (event.fromValue) details.push(["auditDetailService", serviceDataName(event.fromValue, t)]);
    const backup = event.app ? event.app.to : event.toValue;
    if (backup) details.push(["auditDetailBackup", backup]);
    // What waited to go outside in the backup, and stays unsent (internal/app/restored_unsent.go).
    const unsent = UNSENT.flatMap((kind) => event.unsent?.[kind] ? [t(`auditUnsent.${kind}`, { number: event.unsent[kind] })] : []);
    if (unsent.length) details.push(["auditDetailUnsent", unsent.join(" · ")]);
    return details;
  }
  if (event.kind === "settings") {
    // Every setting the server keeps a line of has its name; one added later without one shows its field.
    if (!settingsFields[event.action]) details.push(["auditDetailTarget", event.action]);
    if (event.fromValue !== event.toValue) {
      const from = settingsValue(event.action, event.fromValue, t), to = settingsValue(event.action, event.toValue, t);
      // A setting turned on or off says so as the organization's log does: "바뀜: 끔 → 켬".
      const words = from !== event.fromValue || to !== event.toValue;
      details.push([words ? "auditDetailChange" : settingsValueKeys[event.action] ?? "auditDetailEnabled", fromTo(from, to)]);
    }
    return details;
  }
  if (target && event.targetId !== event.actorId) details.push(["auditDetailTarget", target]);
  // What a deleted account owned, and who took each over.
  if (event.handedOn?.length) {
    details.push(["auditDetailHandedOn", { names: event.handedOn.map(({ name, toName }) => fromTo(name, toName || t("auditUnknownPerson"))) }]);
  }
  return details;
}
