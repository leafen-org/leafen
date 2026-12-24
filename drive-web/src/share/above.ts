// What the folders above an item give someone on it, and what lowering or
// ending that takes: an item can't give less than a folder it is in does, so
// the folders give less too — each that gives more than what is chosen, the
// one highest up first, as none under it may give less than it.
import { useEffect, useMemo, useState } from "react";
import { api, type DriveFile, type Permission } from "../api";
import { roleRank } from "./roles";

/** The folders above that access comes from, read, by their IDs; null for one the person can't open. */
export type Folders = Map<string, DriveFile | null>;

/** Each folder above that gives this access, the nearest first, `folder` unknown where the person doesn't see it. */
const given = (perm: Permission) =>
  (perm.permissionDetails ?? []).filter((detail) => detail.inherited).map((detail) => ({ folder: detail.inheritedFrom, role: detail.role, member: detail.permissionType === "member" }));

/** What the folders above change for a permission to be `role` on the item, or nothing at all (null), the highest up first: none where the item alone changes. */
export const foldersOver = (perm: Permission, role: string | null) => given(perm).filter((from) => role === null || roleRank(from.role) > roleRank(role)).reverse();

/**
 * Whether the person may have those folders give less: not one they don't see or may not share, nor a shared drive to its
 * members, nor a folder of the holder's own. One not read yet is taken as theirs to change; it is read before it is asked about.
 */
export const mayChangeOver = (perm: Permission, role: string | null, folders: Folders): boolean =>
  !perm.leafenOwnsFolder && foldersOver(perm, role).every(({ folder, member }) => {
    if (!folder || member) return false;
    const read = folders.get(folder);
    return read === undefined || (read !== null && read.capabilities?.canShare !== false);
  });

/** Reads the folders some permissions come from, each once. */
export function useFolders(perms: Permission[] | null): Folders {
  const [folders, setFolders] = useState<Folders>(new Map());
  const wanted = useMemo(() => [...new Set((perms ?? []).flatMap((perm) => given(perm).flatMap(({ folder, member }) => (folder && !member ? folder : []))))].sort().join(" "), [perms]);
  useEffect(() => {
    if (!wanted) return;
    let live = true;
    void Promise.all(wanted.split(" ").map(async (id) => [id, await api.oneOf(id).catch(() => null)] as const)).then((read) => live && setFolders(new Map(read)));
    return () => {
      live = false;
    };
  }, [wanted]);
  return folders;
}

/** Has the folders above give a permission's holder `role`, or nothing, before the item does. */
export async function changeOver(folders: string[], id: string, role: string | null): Promise<void> {
  for (const folder of folders) await (role === null ? api.unshare(folder, id) : api.changePermission(folder, id, { role: role as Permission["role"] }));
}
