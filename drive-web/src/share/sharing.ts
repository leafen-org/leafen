// What the sharing window knows of the items it is open on: who has access
// to them, one row for a person however many items they are on, and the
// changes made to the rows that wait to be saved.
import { api, FOLDER, linkTo, type DriveFile, type Permission } from "../api";
import { together } from "../together";
import { eachItem, type Each } from "../files/each";
import { names } from "../files/shown";
import { changeOver } from "./above";
import { keyOf, type Chip } from "./PeopleField";
import { nameOf } from "./parts";
import { roleRank } from "./roles";

/** Someone with access, and their permission on each of the items. */
export type Holder = { key: string; name: string; under: string; type: "user" | "group"; perms: Map<string, Permission> };

/**
 * A change to a holder that waits to be saved; expires: "" takes the end of their access away. `above`: the folders
 * that give them more than that, the highest up first, which give no more either; asked before, and then waiting too.
 */
export type Change = { role?: string; gone?: boolean; expires?: string; above?: string[] };

export type Access = Map<string, Permission[]>;

export const isFolder = (file: DriveFile) => file.mimeType === FOLDER;

/**
 * The items a share window is open on in the order it lists them: by their IDs, whatever order they were picked or
 * listed in — the same every time it opens on them.
 */
export const inShareOrder = (files: DriveFile[]) => [...files].sort((one, other) => (one.id < other.id ? -1 : one.id > other.id ? 1 : 0));

/** Whether an item's own permission gives it, not only a folder above. */
export const isOwn = (perm: Permission) => perm.permissionDetails?.some((detail) => !detail.inherited) ?? true;

/** How many people and groups an item is shared with itself at most, a group one of them, as the drive counts them. */
const SHARED_WITH_MOST = 600;

/**
 * Of some items, the one with the least room for these to be added: how many of them it takes (`left`), and how many it has room for
 * once they are in, below none where they are too many. Who has an item by a folder above it or its shared drive takes no room.
 */
export function roomFor(files: DriveFile[], access: Access, chips: Chip[]): { file: DriveFile; left: number; after: number } {
  const rooms = files.map((file) => {
    const own = (access.get(file.id) ?? []).filter((perm) => (perm.type === "user" || perm.type === "group") && perm.role !== "owner" && isOwn(perm));
    const held = new Set(own.flatMap((perm) => [perm.id, perm.emailAddress?.toLowerCase()]));
    const left = Math.max(0, SHARED_WITH_MOST - own.length);
    return { file, left, after: left - chips.filter((chip) => !held.has(chip.groupId ?? chip.userId ?? chip.address)).length };
  });
  return rooms.reduce((least, room) => (room.after < least.after ? room : least));
}

/**
 * Whether it comes with membership of the item's shared drive: only the drive's own members' window takes that away. Someone who has
 * one folder of the drive is told so too, though not which drive it is.
 */
export const byMembership = (perm: Permission, file: DriveFile) =>
  Boolean(file.driveId) && (perm.permissionDetails?.some((detail) => detail.inherited && detail.permissionType === "member") ?? false);

/** The least a holder may be given here: what a folder above gives them. */
export const leastRole = (perm: Permission) =>
  Math.max(0, ...(perm.permissionDetails ?? []).filter((detail) => detail.inherited).map((detail) => roleRank(detail.role)));

/** What membership of the item's shared drive alone gives. */
const memberRole = (perm: Permission) => Math.max(0, ...(perm.permissionDetails ?? []).filter((detail) => detail.inherited && detail.permissionType === "member").map((detail) => roleRank(detail.role)));

export async function readAccess(files: DriveFile[]): Promise<Access> {
  const lists = await Promise.all(files.map((file) => api.permissions(file.id, {}, together)));
  return new Map(files.map((file, index) => [file.id, lists[index].permissions]));
}

/** Everyone with access to any of the items: owners first, then whoever looks (`me`), then the others by their names. */
export function holdersOf(files: DriveFile[], access: Access, me: string | undefined): Holder[] {
  const holders = new Map<string, Holder>();
  for (const file of files) {
    for (const perm of access.get(file.id) ?? []) {
      if (perm.type !== "user" && perm.type !== "group") continue;
      // One waiting for an address has an ID of its own on each item.
      const key = perm.pendingInvite ? `${perm.emailAddress}` : perm.id;
      const holder = holders.get(key) ?? { key, ...nameOf(perm), type: perm.type, perms: new Map() };
      holder.perms.set(file.id, perm);
      holders.set(key, holder);
    }
  }
  const place = (holder: Holder) => ([...holder.perms.values()].some((perm) => perm.role === "owner") ? 0 : holder.key === me ? 1 : 2);
  return [...holders.values()].sort((one, other) => place(one) - place(other) || names().compare(one.name, other.name) || names().compare(one.under, other.under));
}

/** A holder's role on all the items, or null where it isn't the same on each. */
export function roleOf(holder: Holder, files: DriveFile[]): string | null {
  const held = files.map((file) => holder.perms.get(file.id)?.role);
  return held.every((role) => role && role === held[0]) ? (held[0] ?? null) : null;
}

type Edit = { file: DriveFile; holder: Holder; perm: Permission; change: Change };

/** Saves the waiting changes on every item they are for; what couldn't be is in `failed`. */
export function saveChanges(files: DriveFile[], holders: Holder[], changes: Map<string, Change>): Promise<Each<Edit, void>> {
  const edits = holders.flatMap((holder) => {
    const change = changes.get(holder.key);
    if (!change) return [];
    return files.flatMap((file) => {
      const perm = holder.perms.get(file.id);
      return perm && perm.role !== "owner" ? [{ file, holder, perm, change }] : [];
    });
  });
  return eachItem(edits, async ({ file, perm, change }) => {
    // Given no more there than the shared drive gives them as its member, a folder's own share of theirs is taken off.
    const asMember = byMembership(perm, file) && roleRank(change.role ?? "") <= memberRole(perm);
    if (change.above) await changeOver(change.above, perm.id, change.gone || asMember ? null : (change.role ?? null));
    if (change.gone) return isOwn(perm) ? api.unshare(file.id, perm.id) : undefined;
    if (change.above && !isOwn(perm)) return;
    // One only a folder above gives is raised by one of the item's own.
    if (!isOwn(perm)) {
      const raised = { type: perm.type, role: change.role as Permission["role"], ...(change.expires ? { expirationTime: change.expires } : {}), ...addressed(perm) };
      return void (await api.share(file.id, raised, { sendNotificationEmail: false }));
    }
    // A member of its shared drive given no more here than the drive gives them holds nothing of the item's own, so none of it outlives their membership.
    if (change.role && !change.expires && byMembership(perm, file) && roleRank(change.role) <= leastRole(perm)) return api.unshare(file.id, perm.id);
    // On a folder only a viewer's access ends: another role there has none, whatever the other items' do.
    const endless = change.expires === "" || (isFolder(file) && !change.expires && change.role !== undefined && change.role !== "reader");
    await api.changePermission(file.id, perm.id, { role: change.role, expirationTime: change.expires || undefined }, { removeExpiration: endless || undefined });
  });
}

/**
 * Whom some saved changes left with more than was chosen for them, in who has access as it is read afterwards: by name, and whether a
 * folder above or the items' shared drive gives it, as one changed meanwhile does. null where everyone has what was chosen, or less.
 */
export function stillHeld(files: DriveFile[], holders: Holder[], changes: Map<string, Change>, read: Access): { names: string[]; above: boolean } | null {
  const over = holders.flatMap((holder) => {
    const change = changes.get(holder.key);
    if (!change?.gone && change?.role === undefined) return [];
    const now = files.flatMap((file) => (read.get(file.id) ?? []).filter((perm) => perm.id === holder.perms.get(file.id)?.id && perm.role !== "owner"));
    const more = now.filter((perm) => change.gone || roleRank(perm.role) > roleRank(change.role ?? ""));
    return more.length ? [{ name: holder.name, above: more.some((perm) => leastRole(perm) > 0) }] : [];
  });
  return over.length ? { names: over.map(({ name }) => name), above: over.some(({ above }) => above) } : null;
}

/** Whom a permission is for, as another for them names it. */
export const addressed = (perm: Permission) => (perm.type === "group" ? { groupId: perm.id } : { emailAddress: perm.pendingInvite ? perm.emailAddress : perm.id });

/** Whom an address written by hand names: someone the drive suggests by it, by their account, or the address itself. */
export async function whoIs(address: string): Promise<string> {
  const { people } = await api.people(address);
  return people.find((person) => person.emailAddress.toLowerCase() === address.toLowerCase())?.permissionId ?? address;
}

/** A chip as a permission names whom it is for. */
export const permissionFor = (chip: Chip): Partial<Permission> & { groupId?: string } =>
  chip.groupId ? { type: "group", groupId: chip.groupId } : { type: "user", emailAddress: keyOf(chip) };

/** The items' links, each on a line. */
export const linksOf = (files: DriveFile[]) =>
  files.map((file) => linkTo(isFolder(file) ? `/drive/folders/${file.id}` : `/drive/file/d/${file.id}/view`)).join("\n");

/** Who has access in the folder above a limited one and not in it: whom its limit keeps out. */
export async function keptOut(folder: DriveFile, own: Permission[]): Promise<Permission[]> {
  const parent = folder.parents?.[0];
  if (!parent) return [];
  const above = await api.permissions(parent);
  const here = new Set(own.map((perm) => perm.id));
  return above.permissions.filter((perm) => (perm.type === "user" || perm.type === "group") && !here.has(perm.id) && perm.role !== "owner" && perm.role !== "organizer");
}
