// The roles sharing offers, and what each is called where.
import { FOLDER, type DriveFile } from "../api";
import { t, type MessageKey } from "../i18n";
import { guideUrl } from "../shell/guide";
import type { Pick as Line } from "./parts";

export const roles = ["reader", "commenter", "writer"] as const;

/** A shared drive's members' roles, least first, as its member list offers them. */
export const driveRoles = ["reader", "commenter", "writer", "fileOrganizer", "organizer"] as const;
export type Role = (typeof driveRoles)[number];

/**
 * The roles sharing some items offers: on a shared drive's folders a content manager's too, of what they hold — to
 * people, groups and the organization, not to whoever has the link.
 */
export const rolesFor = (items: Pick<DriveFile, "driveId" | "mimeType">[], toAnyone = false): readonly Role[] =>
  !toAnyone && items.length > 0 && items.every((item) => item.driveId && item.mimeType === FOLDER) ? [...roles, "fileOrganizer"] : roles;

/** What a shared drive's role lets its member do, under its name. */
export function driveRoleHint(role: Role): string | undefined {
  if (role === "writer") return t("drives.role.writerHint");
  if (role === "fileOrganizer") return t("drives.role.fileOrganizerHint");
  if (role === "organizer") return t("drives.role.organizerHint");
  return undefined;
}

/** The words at the foot of a shared drive's roles: a member may hold more on some files. */
export const rolesNote = (): Line => ({ note: t("drives.role.note"), more: { label: t("share.learnMore"), href: guideUrl("shared-drives") } });

export function roleName(role: string, inDrive = false): string {
  if (role === "owner") return t("share.owner");
  return t(`${inDrive && role === "writer" ? "drives" : "share"}.role.${role}` as MessageKey);
}

/**
 * How sharing items names the roles on them, and what it says under one. A folder of a shared drive keeps the drive's names, as what each
 * allows in it differs; on a file of one a contributor, a content manager and a manager all do what an editor of any file does, and are
 * called so.
 */
export function rolesOn(items: Pick<DriveFile, "driveId" | "mimeType">[]): { named: (role: string) => string; hint: (role: string) => string | undefined } {
  const inDrive = items.every((item) => Boolean(item.driveId)), folders = items.some((item) => item.mimeType === FOLDER);
  return {
    named: (role) => (inDrive && !folders && (role === "fileOrganizer" || role === "organizer") ? roleName("writer") : roleName(role, inDrive && folders)),
    hint: (role) => (!folders ? undefined : inDrive ? driveRoleHint(role as Role) : role === "writer" ? t("share.role.writerFolder") : undefined),
  };
}

/** A request's words by the role asked: view, comment or edit access. */
export const askedFor = (role: string): MessageKey => (role === "reader" ? "inbox.askedView" : role === "commenter" ? "inbox.askedComment" : "inbox.askedEdit");

/** How much a role allows, the least first. */
export function roleRank(role: string): number {
  return [...driveRoles, "owner"].indexOf(role as Role) + 1;
}

/** The verb a general-access role grants, for its sentence. */
export function roleVerb(role: string): string {
  return t(roleRank(role) >= roleRank("writer") ? "share.edit" : role === "commenter" ? "share.comment" : "share.view");
}
