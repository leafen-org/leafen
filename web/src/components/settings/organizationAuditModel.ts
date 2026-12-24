import type { OrganizationAdminRole, OrganizationRole, OrganizationSettingsAuditEvent } from "@/organizationWire.generated";
import { formatFileSize } from "@/components/database/files";
import { organizationAdminRoleLabel, organizationRoleLabel } from "./organizationSettingsModel";
import { appText } from "@/components/admin/administratorAppsApi";
import { i18next } from "@/i18n";
import { labelled, listed } from "@/lib/sentenceGap";
import {
  GUEST_INVITERS, guestInvitersOf, MEMBER_ADDERS, MEMBERSHIP_ASKERS, RESTRICTED_PAGE_ADDERS, RESTRICTED_TEAMSPACE_ADDERS,
} from "./inviteChoices";
import { fromTo } from "../../../../shared-web/src/fromTo";

type Translate = (key: string, options?: Record<string, unknown>) => string;

// The events whose target the server names: a person, a workspace, a page,
// a teamspace or an invitation. One it can't find any more is gone.
const NAMED_TARGETS = new Set([
  "user", "workspace_member", "workspace_owner", "organization_owner",
  "workspace", "page", "teamspace", "workspace_invitation",
]);

// A person whose account is gone keeps no name on the log's lines but their
// own deletion's: they are "알 수 없는 사용자", as
// the person who did something is. A line about a member keeps their account
// (metadata's userId, a group's memberId); the server takes the name
// it kept off it once that account is gone (organization_audit_gone_people.go).
const PERSON_TARGETS = new Set(["user", "workspace_member", "workspace_owner", "organization_owner"]);

function personTarget(event: OrganizationSettingsAuditEvent) {
  return PERSON_TARGETS.has(event.targetType) || (typeof event.metadata?.userId === "string" && Boolean(event.metadata.userId));
}

/**
 * The member a group or a share took or lost: by the name the line kept — an app's own account as "〈앱〉 (앱)"
 * (targetApp) — or, their account gone, "알 수 없는 사용자".
 */
function auditMember(metadata: Record<string, unknown>, t: Translate, app = "") {
  if (typeof metadata.member === "string") return app && metadata.member ? t("appAccountName", { name: metadata.member }) : metadata.member;
  return typeof metadata.memberId === "string" && metadata.memberId ? t("auditUnknownPerson") : "";
}

// A record's generated id, which says nothing to a person (2026-11-05: a member
// no longer listed showed theirs as what an admin role was given to).
const RECORD_ID = /^[a-z0-9]{15}$/;

/**
 * An audit event's name. A call made with a
 * person's key names the key's connection. An event Leafen doesn't name yet
 * reads as "기타 이벤트", never as its stored action, which only the CSV
 * carries (2026-11-13: a workspace group's lines read
 * "workspace.permission group.update").
 */
export function organizationAuditLabel(event: OrganizationSettingsAuditEvent, t: Translate) {
  if (event.action === "connection.request") {
    // An app's own key carries no connection name: the app names it.
    const connection = String(event.metadata.connection ?? "") || (event as { actorApp?: string }).actorApp || "";
    return connection ? t("auditConnectionRequest", { connection }) : t("auditKeyRequest");
  }
  if (event.action === "user_key_policy.update") return t("auditKeyPolicyUpdate");
  return t(`auditEvents.${event.action}`, { defaultValue: "" }) || t("auditEventOther");
}

/** A kind of event by its name, for the filter: every key's call is one kind. */
export function organizationAuditKindLabel(event: OrganizationSettingsAuditEvent, t: Translate) {
  if (event.action === "connection.request") return t("auditEvents.connection.request");
  return organizationAuditLabel(event, t);
}

/**
 * Every kind of event the log names, as the filter offers them: each one its
 * catalog words (`auditEvents`, nested by the action's dots), and a key's
 * policy change, which has its own words. The filter offers
 * all its kinds, not only those on the page read so far (2026-12-01: a week
 * of content reads left only their kinds in the filter, and an
 * administrator's invites, teamspaces and settings changes couldn't be picked).
 */
export function organizationAuditKinds(catalog: unknown, t: Translate): Array<[action: string, label: string]> {
  const actions: string[] = ["user_key_policy.update"];
  const walk = (node: unknown, path: string) => {
    if (typeof node === "string") actions.push(path);
    else if (node && typeof node === "object") for (const [key, value] of Object.entries(node)) walk(value, path ? `${path}.${key}` : key);
  };
  walk(catalog, "");
  return actions.map((action) => [action, organizationAuditKindLabel({ action, metadata: {} } as unknown as OrganizationSettingsAuditEvent, t)]);
}

// What a key's call reached, by its path's part after the version, in a
// person's words: the method and path are a developer's, and stay in the CSV.
const CALL_TARGETS: Readonly<Record<string, string>> = {
  pages: "page", blocks: "block", databases: "database", data_sources: "database", "data-sources": "database",
  comments: "comment", files: "file", file_uploads: "file", "file-uploads": "file", users: "person",
  search: "search", views: "view", teamspaces: "teamspace",
};

function organizationAuditCallTarget(path: unknown, t: Translate) {
  // The last kind of thing the path names: a teamspace's members are the
  // teamspace's, a page's comments the comments.
  const parts = String(path ?? "").split("/").filter(Boolean);
  const target = [...parts].reverse().map((part) => CALL_TARGETS[part]).find(Boolean);
  return target ? t(`auditCallTarget.${target}`) : "";
}

/**
 * The log as a person reads it: a key's call that also wrote an event of its
 * own — the same person in the same workspace within two seconds — shows once,
 * as that event; the call stays in the CSV.
 */
export function withoutRepeatedKeyCalls<T extends { action: string; actorId?: string; workspaceId?: string; occurredAt: number }>(
  events: readonly T[],
) {
  return events.filter((event) => event.action !== "connection.request" || !events.some((other) => (
    other.action !== "connection.request" && other.actorId === event.actorId
      && (other.workspaceId ?? "") === (event.workspaceId ?? "") && Math.abs(other.occurredAt - event.occurredAt) <= 2000
  )));
}

/** A line where someone acted on themselves: left a workspace, deleted their own account. */
function organizationAuditSelf(event: OrganizationSettingsAuditEvent) {
  return Boolean(event.actorId) && event.actorId === event.targetId;
}

/**
 * Who did it: a person by name, or SCIM for what an identity provider sent,
 * which no person did. Someone who acted on themselves is named once, here,
 * by the name the line keeps for them once their account has none (the email
 * of an account's own deletion line).
 */
export function organizationAuditActor(
  event: OrganizationSettingsAuditEvent,
  t: Translate,
  names: Readonly<Record<string, string>>,
) {
  if (event.actorId === "scim") return "SCIM";
  const self = organizationAuditSelf(event) ? organizationAuditTarget(event, t, names) : "";
  const person = names[event.actorId] || event.actorName || self || (event.actorId ? t("auditUnknownPerson") : "");
  // A change through an agent's or an integration's connection names it beside the person, as the CSV's line does;
  // an app's own account, which works through its app's connection alone, is named once ("〈앱〉 (앱)").
  const through = event.action !== "connection.request" && !event.actorApp && (event.metadata?.via === "mcp" || event.metadata?.via === "api")
    && typeof event.metadata?.client === "string" ? event.metadata.client : "";
  return person && through ? t("auditThrough", { person, connection: through }) : person;
}

/**
 * What a line did, after who did it: a person, workspace, page, teamspace or
 * invitation by its name ("삭제됨" once it is gone), a key's call by what it
 * reached, a setting by the value it took.
 */
export function organizationAuditSubject(
  event: OrganizationSettingsAuditEvent,
  t: Translate,
  names: Readonly<Record<string, string>> = {},
) {
  if (event.action === "connection.request") return organizationAuditCallTarget(event.metadata.path, t);
  const target = organizationAuditSelf(event) ? "" : organizationAuditTarget(event, t, names);
  return [target, organizationAuditChange(event, t)].filter(Boolean).join(" · ");
}

// A group's line, the organization's or a workspace's: its change names the
// group's names before and after as they were, and the member it took or lost.
const GROUP_LINE = /^(organization_settings\.group_|workspace\.permission_group\.|notion_admin\.permission_group\.)/u;

const ORGANIZATION_ROLES = new Set(["owner", "admin", "security_admin", "billing_admin", "member", "guest"]);
const ADMIN_ROLES = new Set(["compliance", "people", "it", "analytics", "billing"]);
const MEMBER_STATUSES: Readonly<Record<string, string>> = { active: "auditStatusActive", deactivated: "statusDeactivated" };

/**
 * What changed on an organization line, in the words its settings use: a
 * role or admin role, whether SCIM turned a person off or on, or a group's
 * name before and after.
 */
function organizationValueWord(action: string, value: unknown, t: Translate) {
  if (typeof value !== "string" || !value) return t("auditRoles.none");
  if (GROUP_LINE.test(action)) return value;
  if (ORGANIZATION_ROLES.has(value)) return organizationRoleLabel(value as OrganizationRole, t);
  if (ADMIN_ROLES.has(value)) return organizationAdminRoleLabel(value as OrganizationAdminRole, t);
  return MEMBER_STATUSES[value] ? t(MEMBER_STATUSES[value]) : value;
}

// The organization settings whose line's target is the value the setting took: who may make workspaces, and how many
// days the update feed and page analytics are kept (0 for good).
const WORKSPACE_MAKERS: Readonly<Record<string, string>> = { owners_admins: "auditWorkspaceMakers.owners", members: "auditWorkspaceMakers.everyone" };
const KEPT_DAYS_ACTIONS = new Set(["organization_settings.feed_retention", "organization_settings.analytics_retention"]);

/** The value such a line's setting took, as its settings say it; "" for any other line. */
function settingTaken(event: OrganizationSettingsAuditEvent, t: Translate) {
  if (event.action === "organization_settings.workspace_creation_policy") {
    return WORKSPACE_MAKERS[event.targetId] ? t(WORKSPACE_MAKERS[event.targetId]) : "";
  }
  return KEPT_DAYS_ACTIONS.has(event.action) ? daysKept(Number(event.targetId), t) : "";
}

/**
 * Who may use an app in the organization, before and after: "끔 → 조직의 모든 멤버", "조직의 모든 멤버 → 사람 2명, 그룹
 * 1개", "켬 → 끔" for an app of the platform; other people or groups of the same number read "사람 2명: 바뀜". A line
 * from before the log kept who says whether it was on or off then.
 */
function appAccessChange(event: OrganizationSettingsAuditEvent, t: Translate) {
  const { from, to, on, others } = event.metadata ?? {};
  const word = (value: unknown) => {
    if (typeof value === "boolean") return t(value ? "auditSettingOn" : "auditSettingOff");
    const { everyone, people, groups } = (value ?? {}) as { everyone?: boolean; people?: number; groups?: number };
    if (everyone) return t("auditAppEveryone");
    const chosen = [people ? t("serverConsole:apps.people.peopleCount", { count: people }) : "",
      groups ? t("serverConsole:apps.people.groupsCount", { count: groups }) : ""].filter(Boolean);
    return chosen.length ? listed(chosen) : t("auditSettingOff");
  };
  if (to === undefined) return typeof on === "boolean" ? word(on) : "";
  const before = word(from), now = word(to);
  if (before !== now) return `${before} → ${now}`;
  return others ? labelled(now, t("auditSettingChanged")) : now;
}

/** A workspace's teamspace settings before and after: its default teamspaces by name, or whether only owners make teamspaces. */
function teamspaceSettingsChange(event: OrganizationSettingsAuditEvent, t: Translate) {
  const { from, to } = event.metadata ?? {};
  if (typeof to === "boolean") return labelled(t("teamspacesOwnersOnly"), t(to ? "auditSettingOn" : "auditSettingOff"));
  const names = (value: unknown) => Array.isArray(value) && value.length ? listed(value.map(String)) : t("auditRoles.none");
  return Array.isArray(to) ? fromTo(names(from), names(to)) : "";
}

/**
 * What a change changed: a page-level rule's property, the
 * member a group took or lost, and the role, level, status or name before and
 * after ("읽기 가능 → 편집 가능"); SAML's settings by what they took.
 */
function organizationAuditChange(event: OrganizationSettingsAuditEvent, t: Translate) {
  if (event.action === "organization_settings.update") return organizationSettingsChange(event, t);
  if (event.action === "organization.dlp.updated") return dlpChange(event, t);
  if (event.action === "database.form.audience_changed") return formAudienceChange(event, t);
  if (event.action === "organization.saml.updated") return samlSettingsChange(event, t);
  if (event.action === "organization.audit_retention.updated") return retentionChange(event, t);
  if (event.action === "organization.app_access.update") return appAccessChange(event, t);
  if (event.action === "teamspace.set_defaults" || event.action === "teamspace.update_settings") return teamspaceSettingsChange(event, t);
  if (SHARE_LINE.test(event.action)) return shareChange(event, t);
  const organizationLine = event.action.startsWith("organization_settings.") || event.action === "organization.scim.user.updated"
    || GROUP_LINE.test(event.action);
  if (!organizationLine && !event.action.startsWith("database.page_rule.")) return "";
  const metadata = event.metadata ?? {};
  const word = (value: unknown) => organizationLine ? organizationValueWord(event.action, value, t)
    : typeof value === "string" && value ? t(`auditRoles.${value}`, { defaultValue: value }) : t("auditRoles.none");
  const parts: string[] = [];
  const member = auditMember(metadata, t, event.targetApp);
  if (member) parts.push(member);
  const property = metadata.creator === true ? t("auditRuleCreator") : typeof metadata.property === "string" ? metadata.property : "";
  if (property) parts.push(property);
  // Someone named where a rule opens pages to them, or left as they were (people_rule_wait_choices.go).
  if (typeof metadata.pages === "number") parts.push(t("auditRulePages", { count: metadata.pages }));
  if ("from" in metadata || "to" in metadata) parts.push(fromTo(word(metadata.from), word(metadata.to)));
  return parts.join(" · ");
}

// A page's share given, changed or taken away (public_mutation_audit_share.go).
const SHARE_LINE = /^public_mutation\.(grant|update|remove)_permission$/u;

/**
 * Whose share and its role before and after, as the share window words them:
 * "guest@example.com · 편집 허용 → 읽기 허용", "〈워크스페이스〉의 모든 사용자 ·
 * 전체 허용 → 댓글 허용"; a share taken away goes to "없음".
 */
function shareChange(event: OrganizationSettingsAuditEvent, t: Translate) {
  const metadata = event.metadata ?? {};
  const role = (value: unknown) => typeof value === "string" && value ? t(`auditRoles.${value}`, { defaultValue: value }) : t("auditRoles.none");
  const parts: string[] = [];
  const member = metadata.principalType === "workspace" ? t("auditShareEveryone", { workspace: String(metadata.member ?? "") })
    : auditMember(metadata, t, event.targetApp);
  if (member) parts.push(member);
  if ("from" in metadata || "to" in metadata) parts.push(fromTo(role(metadata.from), role(metadata.to)));
  return parts.join(" · ");
}

// The DLP settings a change can name, as the DLP settings word them.
const DLP_SETTINGS: Readonly<Record<string, string>> = {
  enabled: "enterpriseEnableDlp", contentScanMode: "enterpriseContentMode", sensitiveTerms: "enterpriseSensitiveTerms",
  blockPublicSharing: "enterprise_blockPublicSharing", blockExternalSharing: "enterprise_blockExternalSharing",
  blockFileDownloads: "enterprise_blockFileDownloads", blockExports: "enterprise_blockExports",
};

/**
 * What a DLP save changed: "데이터 손실 방지 사용: 끔", the sensitive terms by
 * their number only ("민감한 용어: 3 → 2"), never the terms.
 */
function dlpChange(event: OrganizationSettingsAuditEvent, t: Translate) {
  const parts: string[] = [];
  for (const change of Array.isArray(event.metadata?.changes) ? event.metadata.changes : []) {
    const label = typeof change?.setting === "string" ? DLP_SETTINGS[change.setting] : undefined;
    if (!label) continue;
    const value = typeof change.to === "boolean" ? t(change.to ? "auditSettingOn" : "auditSettingOff")
      : change.setting === "contentScanMode" ? t(change.to === "block" ? "enterpriseBlock" : "enterpriseOff")
        : fromTo(String(change.from), String(change.to));
    parts.push(labelled(t(label), value));
  }
  return parts.join(" · ");
}

// A form's audiences as the audit log words them.
const FORM_AUDIENCES: Readonly<Record<string, string>> = {
  none: "auditFormAudience.none", workspace: "auditFormAudience.workspace", web: "auditFormAudience.web",
};

/** Who could fill out a form, before and after: "링크가 있는 웹의 모든 사람 → 닫힘". */
function formAudienceChange(event: OrganizationSettingsAuditEvent, t: Translate) {
  const word = (value: unknown) => t(FORM_AUDIENCES[String(value)] ?? FORM_AUDIENCES.none);
  return fromTo(word(event.metadata?.from), word(event.metadata?.to));
}

/** The audit log's days kept before and after, as its setting words them: "30일 → 삭제하지 않음". */
function retentionChange(event: OrganizationSettingsAuditEvent, t: Translate) {
  const metadata = event.metadata ?? {};
  if (!("from" in metadata) && !("to" in metadata)) return "";
  return fromTo(daysKept(metadata.from, t), daysKept(metadata.to, t));
}

/** How long something is kept: its days, or for good. */
function daysKept(days: unknown, t: Translate) {
  return typeof days === "number" && days > 0 ? t("trashRetentionDays", { count: days }) : t("activityRetention.keep");
}

// The security switches an organization setting change can name, by the
// stored setting, as the security settings word them; a "비활성화" switch is
// on while the setting is off.
const SETTING_SWITCHES: Readonly<Record<string, readonly [label: string, inverted: boolean]>> = {
  PublicWebSharing: ["disablePublicSharing", true],
  CrossWorkspaceCopies: ["disableCrossWorkspaceCopies", true],
  Exports: ["disableExports", true],
  GuestAccess: ["guestAccessRow", false],
  ExternalEmailSharing: ["externalEmailSharingRow", false],
  PageAccessRequests: ["requestControlPageAccess", false],
  PendingGuestPrivatePages: ["pendingGuestPrivatePagesLabel", false],
  RestrictedPrivatePages: ["restrictedPrivatePagesLabel", false],
  ViewLinks: ["viewLinksLabel", false],
  ViewLinkSingleUseOnly: ["viewLinkSingleUseOnlyLabel", false],
  ViewLinkWithoutSecret: ["viewLinkWithoutSecretLabel", false],
  UserHTML: ["userHtmlLabel", false],
};

// The settings chosen from a list, each with its row's name and its choices' words.
const SETTING_CHOICES: Readonly<Record<string, readonly [label: string, choices: Readonly<Record<string, string>>]>> = {
  MemberAdds: ["whoAddsMembersLabel", MEMBER_ADDERS],
  RestrictedTeamspaceAdds: ["restrictedTeamspaceAddsLabel", RESTRICTED_TEAMSPACE_ADDERS],
  RestrictedPageAdds: ["restrictedPageAddsLabel", RESTRICTED_PAGE_ADDERS],
  MembershipRequests: ["whoAsksMembershipLabel", MEMBERSHIP_ASKERS],
};

/** What a setting chosen from a list took, as its row says it; "" for any other. Who invites guests is two settings, said once. */
function settingChoice(setting: string, to: unknown, policy: Record<string, unknown>, t: Translate) {
  if (setting === "GuestInvites" || setting === "GuestInviteRequests") {
    return labelled(t("whoInvitesGuestsLabel"), t(GUEST_INVITERS[guestInvitersOf(policy.GuestInvites, Boolean(policy.GuestInviteRequests))]));
  }
  if (setting === "ViewLinkMaxSeconds") return labelled(t("viewLinkMaxSecondsLabel"), t("viewLinkMinutes", { count: Math.round(Number(to) / 60) }));
  const choice = SETTING_CHOICES[setting], words = choice?.[1][String(to)];
  return words ? labelled(t(choice[0]), t(words)) : "";
}

/** What an organization setting change changed: "내보내기 비활성화: 켬", who may do something now, the storage limit it took. */
function organizationSettingsChange(event: OrganizationSettingsAuditEvent, t: Translate) {
  const metadata = event.metadata ?? {};
  const parts: string[] = [];
  let others = 0;
  const policy = (metadata.sharingSecurity ?? {}) as Record<string, unknown>;
  for (const change of Array.isArray(metadata.changes) ? metadata.changes : []) {
    const setting = typeof change?.setting === "string" ? SETTING_SWITCHES[change.setting] : undefined;
    const chosen = setting ? "" : settingChoice(String(change?.setting), change?.to, policy, t);
    if (chosen) {
      if (!parts.includes(chosen)) parts.push(chosen);
      continue;
    }
    if (!setting) {
      others += 1;
      continue;
    }
    const on = Boolean(change.to) !== setting[1];
    parts.push(labelled(t(setting[0]), t(on ? "auditSettingOn" : "auditSettingOff")));
  }
  if (others) parts.push(t("auditSettingOthers", { count: others }));
  if ("storageLimitBytes" in metadata) {
    const bytes = metadata.storageLimitBytes;
    parts.push(labelled(t("storageLimitField"), typeof bytes === "number" && bytes > 0 ? formatFileSize(bytes) : t("noLimit")));
  }
  return parts.join(" · ");
}

// SAML's settings as its settings name them, and the sign-in rule's choices.
const SAML_SETTINGS: Readonly<Record<string, string>> = {
  enabled: "enterpriseEnableSso", issuer: "enterpriseSamlIdpEntityId", loginUrl: "enterpriseSamlLoginUrl",
  certificate: "enterpriseSamlCertificate", allowIdpInitiated: "enterpriseSamlAllowIdpInitiated",
  enforcement: "enterpriseEnforcement", linkedWorkspaceId: "enterpriseLinkedWorkspace", accountCreation: "enterpriseAutoCreate",
};
const SAML_ENFORCEMENTS: Readonly<Record<string, string>> = {
  optional: "enterpriseOptional", required_for_verified_domains: "enterpriseVerifiedDomains",
  required_for_all_members: "enterpriseAllMembers",
};

/** What a SAML save changed: "SAML SSO 활성화: 켬", the sign-in rule it took, "서명 인증서: 바뀜". */
function samlSettingsChange(event: OrganizationSettingsAuditEvent, t: Translate) {
  const parts: string[] = [];
  let others = 0;
  for (const change of Array.isArray(event.metadata?.changes) ? event.metadata.changes : []) {
    const label = typeof change?.setting === "string" ? SAML_SETTINGS[change.setting] : undefined;
    if (!label) {
      others += 1;
      continue;
    }
    const to = change.setting === "accountCreation" ? change.to === "automatic" : change.to;
    const value = typeof to === "boolean" ? t(to ? "auditSettingOn" : "auditSettingOff")
      : change.setting === "enforcement" && SAML_ENFORCEMENTS[String(to)] ? t(SAML_ENFORCEMENTS[String(to)]) : t("auditSettingChanged");
    parts.push(labelled(t(label), value));
  }
  if (others) parts.push(t("auditSettingOthers", { count: others }));
  return parts.join(" · ");
}

/**
 * What a target filter's chip calls the target: as the line it was picked on
 * names it, gone or not, never by its record's id.
 */
export function organizationAuditTargetName(
  event: OrganizationSettingsAuditEvent,
  t: Translate,
  names: Readonly<Record<string, string>> = {},
) {
  return organizationAuditTarget(event, t, names) || organizationAuditSubject(event, t, names);
}

/**
 * What a line touched, as the server names it for the log and its CSV alike
 * (its name now, else the one its line kept); then as this screen knows it.
 */
function organizationAuditTarget(event: OrganizationSettingsAuditEvent, t: Translate, names: Readonly<Record<string, string>>) {
  if (!event.targetId) return "";
  const taken = settingTaken(event, t);
  if (taken) return taken;
  // An app is named in the screen's language as its listings name it, from
  // the names its line kept; the server's one name (its English) otherwise.
  const appNames = event.targetType === "app" ? event.metadata?.names : undefined;
  if (appNames && typeof appNames === "object" && !Array.isArray(appNames)) {
    const name = appText(appNames as Record<string, string>, i18next.language || "en");
    if (name) return name;
  }
  // An app's own account reads "〈앱〉 (앱)" wherever the log names it.
  if (typeof event.targetName === "string" && event.targetName) {
    return event.targetApp && PERSON_TARGETS.has(event.targetType) ? t("appAccountName", { name: event.targetName }) : event.targetName;
  }
  const known = names[event.targetId];
  if (known) return known;
  if (personTarget(event)) return t("auditUnknownPerson");
  if (typeof event.targetName === "string") return t("auditUntitled");
  const remembered = typeof event.metadata?.name === "string" ? event.metadata.name : "";
  if (remembered) return remembered;
  if (NAMED_TARGETS.has(event.targetType)) return t("auditTargetGone");
  // A setting's target is the value it took (a domain, a policy); other
  // targets are internal records with nothing to show.
  return event.targetType === "organization_settings" && !RECORD_ID.test(event.targetId) ? event.targetId : "";
}
