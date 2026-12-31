import type { OrganizationSettingsAuditEvent } from "@/organizationWire.generated";
import { displayDateTime } from "@/lib/displayDate";
import { labelled } from "@/lib/sentenceGap";
import { fromTo } from "../../../../shared-web/src/fromTo";

type Translate = (key: string, options?: Record<string, unknown>) => string;

/**
 * The member a group or a share took or lost: by the name the line kept — an app's own account as "〈앱〉 (앱)"
 * (targetApp) — or, their account gone, "알 수 없는 사용자".
 */
export function auditMember(metadata: Record<string, unknown>, t: Translate, app = "") {
  if (typeof metadata.member === "string") return app && metadata.member ? t("appAccountName", { name: metadata.member }) : metadata.member;
  return typeof metadata.memberId === "string" && metadata.memberId ? t("auditUnknownPerson") : "";
}

// A line about someone's place in a teamspace: added, their role changed, taken out, or their asking to join answered.
export const TEAMSPACE_MEMBER_LINE = /^teamspace\.(add_member|update_member|remove_member|respond)$/u;

/** The member a teamspace's line is about, by account: one kept before the line said "memberId" names them as a principal. */
function teamspaceMemberId(event: OrganizationSettingsAuditEvent) {
  const { memberId, principalType, principalId } = event.metadata ?? {};
  return typeof memberId === "string" ? memberId : principalType === "user" && typeof principalId === "string" ? principalId : "";
}

export function teamspaceOwnerTaken(event: OrganizationSettingsAuditEvent) {
  return /^teamspace\.(add|update)_member$/u.test(event.action) && event.metadata?.to === "owner" && event.metadata?.from !== "owner"
    && Boolean(event.actorId) && teamspaceMemberId(event) === event.actorId;
}

/** Whose place in a teamspace changed and their role before and after; of an older line, the role it gave alone. */
export function teamspaceMemberChange(event: OrganizationSettingsAuditEvent, t: Translate) {
  const metadata = event.metadata ?? {}, own = teamspaceMemberId(event) === event.actorId;
  const role = (value: unknown) => t(value === "owner" ? "teamspaceDialog:memberList.ownerRole" : value === "member" ? "teamspaceDialog:memberList.memberRole" : "auditRoles.none");
  const changed = metadata.answer === "denied" ? t("auditAnswerDenied")
    : "from" in metadata ? fromTo(role(metadata.from), role(metadata.to)) : metadata.to ? role(metadata.to) : "";
  // Their own role on its pages, where it isn't the members'.
  const pageRole = typeof metadata.pageRole === "string" && metadata.pageRole
    ? labelled(t("teamspaceDialog:memberList.pageRole"), t(`auditRoles.${metadata.pageRole}`, { defaultValue: metadata.pageRole })) : "";
  return [own ? "" : auditMember(metadata, t, event.targetApp), changed, pageRole].filter(Boolean).join(" · ");
}

// A page's share given, changed or taken away, or its link to the web turned on or off (public_mutation_audit_share.go).
export const SHARE_LINE = /^public_mutation\.(?:(?:grant|update|remove)_permission|set_web_sharing)$/u;

// Whom a share names that is no person or group, as the share window words them.
const SHARE_PLACES: Readonly<Record<string, string>> = {
  web: "auditShareWeb", workspace: "auditShareEveryone",
  teamspace_owners: "auditShareTeamspaceOwners", teamspace_members: "auditShareTeamspaceMembers",
};

/**
 * Whose share and its role before and after, as the share window words them:
 * "guest@example.com · 편집 허용 → 읽기 허용", "〈워크스페이스〉의 모든 사용자 ·
 * 전체 허용 → 댓글 허용"; a share taken away goes to "없음".
 */
export function shareChange(event: OrganizationSettingsAuditEvent, t: Translate) {
  const metadata = event.metadata ?? {};
  // A database's share whose people make pages in it too says so, turned on or off as its role stays.
  const role = (value: unknown, makesPages: unknown) => typeof value === "string" && value
    ? t(`auditRoles.${value}${makesPages === true ? "MakesPages" : ""}`, { defaultValue: value }) : t("auditRoles.none");
  const parts: string[] = [];
  const place = SHARE_PLACES[String(metadata.principalType)];
  const name = String(metadata.member ?? "");
  const member = place ? t(place, { workspace: name, teamspace: name }) : auditMember(metadata, t, event.targetApp);
  if (member) parts.push(member);
  if ("from" in metadata || "to" in metadata) {
    const from = role(metadata.from, metadata.fromMakesPages), to = role(metadata.to, metadata.toMakesPages);
    // A link whose expiry alone changed says the role it has.
    parts.push(place === "auditShareWeb" && from === to ? to : fromTo(from, to));
  }
  if ("toExpiresAt" in metadata && metadata.to) {
    const ends = (value: unknown) => typeof value === "string" && value ? displayDateTime(value) : t("auditRoles.none");
    parts.push(labelled(t("topBar:linkExpiresAt"), metadata.fromExpiresAt === metadata.toExpiresAt || !metadata.from
      ? ends(metadata.toExpiresAt) : fromTo(ends(metadata.fromExpiresAt), ends(metadata.toExpiresAt))));
  }
  return parts.join(" · ");
}
