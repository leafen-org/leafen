import type { OrganizationSettingsAuditEvent } from "@/organizationWire.generated";
import { labelled, listed } from "@/lib/sentenceGap";
import { fromTo } from "../../../../shared-web/src/fromTo";

type Translate = (key: string, options?: Record<string, unknown>) => string;

/** What a setting's value is read as: on and off, a page's access, a value of a list of its own, or as it is written. */
type ValueKind = "switch" | "role" | "text" | "list" | Readonly<Record<string, string>>;

const ACCESS = { open: "teamspaceDialog:access.open", closed: "teamspaceDialog:access.closed", private: "teamspaceDialog:access.private" };

// The settings a save can change, by the event, each as its settings page names it.
const SETTINGS: Readonly<Record<string, Readonly<Record<string, readonly [label: string, value: ValueKind]>>>> = {
  "workspace.settings.update": {
    name: ["workspaceNameField", "text"], domain: ["identityWorkspaceDomain", "text"], landingPage: ["landingPageField", "text"], icon: ["iconField", "text"],
  },
  "teamspace.update": {
    name: ["teamspaceDialog:fields.name", "text"], icon: ["iconField", "text"], description: ["auditTeamspaceDescription", "text"],
    access: ["teamspacesAccess", ACCESS], memberPageRole: ["teamspaceDialog:roleRows.member", "role"],
    openPageRole: ["auditTeamspaceOthers", "role"], membersCanInvite: ["auditTeamspaceMembersInvite", "switch"],
    membersCanEditSidebar: ["auditTeamspaceMembersSidebar", "switch"], disablePublishing: ["teamspaceDialog:securityTab.disablePublishing", "switch"],
    disableGuests: ["teamspaceDialog:securityTab.disableGuests", "switch"], disableExport: ["teamspaceDialog:securityTab.disableExport", "switch"],
  },
  "workspace.connection_policies.update": {
    personalAccessTokens: ["tokenCreatorsField", { members: "policyAllMembers", owners: "policyOwnersOnly", owners_and_groups: "policyOwnersAndGroups" }],
    personalAccessTokenGroups: ["tokenCreatorsGroups", "list"], automationWebhooks: ["automationWebhooksField", "switch"],
    customEmojiOwnersOnly: ["emojiOwnersOnlyField", "switch"], siteBanner: ["siteBannerTitle", "switch"],
    customMcpServers: ["customMcpServersField", "switch"], customMcpAllowlist: ["customMcpAllowlistField", "list"],
  },
  "organization.sign_in_policy.update": { password_two_step: ["signInPolicyPasswordTwoStep", "switch"] },
};

function valueWord(kind: ValueKind, value: unknown, t: Translate): string {
  if (kind === "switch" || typeof value === "boolean") return t(value ? "auditSettingOn" : "auditSettingOff");
  if (Array.isArray(value)) return value.length ? listed(value.map(String)) : t("auditRoles.none");
  if (typeof value !== "string" || !value) return t("auditRoles.none");
  if (kind === "role") return t(`auditRoles.${value}`, { defaultValue: value });
  return typeof kind === "object" && kind[value] ? t(kind[value]) : value;
}

/**
 * The settings a save changed, each by its name with what it was and became
 * ("액세스: 비공개 → 공개"), a switch by what it took ("게스트 비활성화: 켬"),
 * and "바뀜" for one the line keeps no value of; one this app has no name for
 * is counted.
 */
export function auditSettingChanges(event: OrganizationSettingsAuditEvent, t: Translate) {
  const named = SETTINGS[event.action] ?? {}, parts: string[] = [];
  let others = 0;
  for (const change of Array.isArray(event.metadata?.changes) ? event.metadata.changes : []) {
    const setting = typeof change?.setting === "string" ? named[change.setting] : undefined;
    if (!setting) {
      others += 1;
      continue;
    }
    const [label, kind] = setting;
    parts.push(labelled(t(label), !("to" in change) ? t("auditSettingChanged") : kind === "switch" ? valueWord(kind, change.to, t)
      : fromTo(valueWord(kind, change.from, t), valueWord(kind, change.to, t))));
  }
  if (others) parts.push(t("auditSettingOthers", { count: others }));
  return parts.join(" · ");
}

/**
 * A change of a page's web link by what it did: opened, closed, or its access
 * or its end changed. All three were "shared to the web", and a page just
 * closed read as one opened again (2026-12-28). A line kept before it said
 * who has the page before and after says only that it changed.
 */
export function auditWebLinkLabel(event: OrganizationSettingsAuditEvent, t: Translate) {
  const { from, to } = event.metadata ?? {};
  if (typeof to !== "string" || (from && to)) return t("auditEvents.public_mutation.set_web_sharing");
  return t(to ? "auditWebLinkOn" : "auditWebLinkOff");
}
