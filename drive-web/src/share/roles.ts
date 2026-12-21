// The roles the share dialog offers, as the original names them.
import { t, type MessageKey } from "../i18n";
import { guideUrl } from "../shell/guide";
import type { Pick } from "./parts";

export const roles = ["reader", "commenter", "writer"] as const;

/** A shared drive's members' roles, least first, as its member list offers them. */
export const driveRoles = ["reader", "commenter", "writer", "fileOrganizer", "organizer"] as const;
export type Role = (typeof driveRoles)[number];

/** What a shared drive's role lets its member do, under its name. */
export function driveRoleHint(role: Role): string | undefined {
  if (role === "writer") return t("drives.role.writerHint");
  if (role === "fileOrganizer") return t("drives.role.fileOrganizerHint");
  if (role === "organizer") return t("drives.role.organizerHint");
  return undefined;
}

/** The words at the foot of a shared drive's roles, as the original's: a member may hold more on some files. */
export const rolesNote = (): Pick => ({ note: t("drives.role.note"), more: { label: t("share.learnMore"), href: guideUrl("shared-drives") } });

export function roleName(role: string, inDrive = false): string {
  if (role === "owner") return t("share.owner");
  return t(`${inDrive && role === "writer" ? "drives" : "share"}.role.${role}` as MessageKey);
}

/** A request's words by the role asked, as the original's: view, comment or edit access. */
export const askedFor = (role: string): MessageKey => (role === "reader" ? "inbox.askedView" : role === "commenter" ? "inbox.askedComment" : "inbox.askedEdit");

/** How much a role allows, the least first. */
export function roleRank(role: string): number {
  return [...driveRoles, "owner"].indexOf(role as Role) + 1;
}

/** The verb a general-access role grants, for its sentence. */
export function roleVerb(role: string): string {
  return t(role === "writer" ? "share.edit" : role === "commenter" ? "share.comment" : "share.view");
}
