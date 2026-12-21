// What the sharing window knows of the items it is open on: who has access
// to them, one row for a person however many items they are on, and the
// changes made to the rows that wait to be saved.
import { api, FOLDER, linkTo, type DriveFile, type Permission } from "../api";
import { together } from "../together";
import { eachItem, type Each } from "../files/each";
import { keyOf, type Chip } from "./PeopleField";
import { nameOf } from "./parts";
import { roleRank } from "./roles";

/** Someone with access, and their permission on each of the items. */
export type Holder = { key: string; name: string; under: string; type: "user" | "group"; perms: Map<string, Permission> };

/** A change to a holder that waits to be saved; expires: "" takes the end of their access away. */
export type Change = { role?: string; gone?: boolean; expires?: string };

export type Access = Map<string, Permission[]>;

export const isFolder = (file: DriveFile) => file.mimeType === FOLDER;

/** Whether an item's own permission gives it, not only a folder above. */
export const isOwn = (perm: Permission) => perm.permissionDetails?.some((detail) => !detail.inherited) ?? true;

/** The folder above a permission comes from. */
export const fromAbove = (perm: Permission) => perm.permissionDetails?.find((detail) => detail.inherited)?.inheritedFrom;

/** The least a holder may be given here: what a folder above gives them. */
export const leastRole = (perm: Permission) =>
  Math.max(0, ...(perm.permissionDetails ?? []).filter((detail) => detail.inherited).map((detail) => roleRank(detail.role)));

export async function readAccess(files: DriveFile[]): Promise<Access> {
  const lists = await Promise.all(files.map((file) => api.permissions(file.id, {}, together)));
  return new Map(files.map((file, index) => [file.id, lists[index].permissions]));
}

/** Everyone with access to any of the items, owners first. */
export function holdersOf(files: DriveFile[], access: Access): Holder[] {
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
  const owns = (holder: Holder) => Number([...holder.perms.values()].some((perm) => perm.role === "owner"));
  return [...holders.values()].sort((one, other) => owns(other) - owns(one));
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
    if (change.gone) return isOwn(perm) ? api.unshare(file.id, perm.id) : undefined;
    // One only a folder above gives is raised by one of the item's own.
    if (!isOwn(perm)) {
      const raised = { type: perm.type, role: change.role as Permission["role"], ...(change.expires ? { expirationTime: change.expires } : {}), ...addressed(perm) };
      return void (await api.share(file.id, raised, { sendNotificationEmail: false }));
    }
    // On a folder only a viewer's access ends: another role there has none, whatever the other items' do.
    const endless = change.expires === "" || (isFolder(file) && !change.expires && change.role !== undefined && change.role !== "reader");
    await api.changePermission(file.id, perm.id, { role: change.role, expirationTime: change.expires || undefined }, { removeExpiration: endless || undefined });
  });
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
