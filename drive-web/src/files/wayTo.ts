// The way to an item: where it begins — My Drive, a shared drive, or what
// others shared — and the folders from there down to the one the item is in,
// as the bar at the foot of the lists and the Location column say it; and
// going to a place along it, what it leads on to picked there; and going to
// where an item is, wherever that is.
import { appPlaceOf } from "./appPlaces";
import { api, FOLDER, FOLDER_DEPTH, type DriveFile } from "../api";
import { folderPath, go } from "../router";
import { pickWhenListed } from "./picking";
import { knowFolders, knownFolders } from "./shown";

/** Its `folders` begin with the shared drive where it is in one, or the app's place where it is an installed app's file; the others begin under My Drive's top, or under Shared with me. */
export type Way = { top: "mine" | "drives" | "shared" | "apps"; folders: DriveFile[] };

export async function wayTo(file: DriveFile, root: string): Promise<Way> {
  const folders: DriveFile[] = [];
  let up = file.parents?.[0];
  while (up && up !== root && folders.length <= FOLDER_DEPTH) {
    const folder: DriveFile | null = knownFolders.get(up) ?? (await api.oneOf(up).catch(() => null));
    if (!folder) break;
    folders.unshift(folder);
    up = folder.parents?.[0];
  }
  knowFolders(folders);
  const app = appPlaceOf(file);
  // In a folder the app gives them nothing of, it is at the top of the app's place for them.
  if (app && folders[0]?.id !== app.id) folders.unshift({ id: app.id, driveId: app.id, name: app.name, mimeType: FOLDER } as DriveFile);
  // One's own item in a folder one doesn't see shows no folder: My Drive lists it, as it does what is at its top.
  const mine = up === root || (!up && !file.driveId && !!(folders[0] ?? file).ownedByMe);
  return { top: mine ? "mine" : app ? "apps" : file.driveId ? "drives" : "shared", folders };
}

/** Opens a list with an item of it picked; one in the trash is in no other list, so none is looked for. */
function goPicking(item: DriveFile, where: string, address: string): void {
  if (!item.trashed) pickWhenListed(item.id, where, "center");
  go(address);
}

/** Goes to a place on the way to an item: a folder of it by its number, or -1 for where it begins. What comes next on the way is picked. */
export function goAlong({ top, folders }: Way, at: number, file: DriveFile, root: string): void {
  const next = folders[at + 1] ?? file;
  if (at >= 0) return goPicking(next, folders[at].id, folderPath(folders[at].id, root));
  if (top === "mine") return goPicking(next, root, folderPath(root, root));
  if (top === "shared") goPicking(next, "shared", "/drive/shared-with-me");
  if (top === "apps") go("/drive/apps");
}

/** Goes to where an item is, the item picked there: its folder, or, where it is in none the person sees, Shared with me. */
export function goToPlace(file: DriveFile, root: string): void {
  const parent = file.parents?.[0];
  if (parent) goPicking(file, parent, folderPath(parent, root));
  // An app's file in a folder the app gives them nothing of is at the top of its place.
  else if (appPlaceOf(file)) goPicking(file, file.driveId ?? "", folderPath(file.driveId ?? "", root));
  else if (file.ownedByMe) goPicking(file, root, folderPath(root, root));
  else goPicking(file, "shared", "/drive/shared-with-me");
}

/**
 * Shows an item where it is: in its folder, in Shared with me where it is in none the person sees, or, once it is in the trash, in
 * the trash of My Drive or of its shared drive — where what went in with its folder isn't listed itself, and that folder is picked.
 * What someone else put in their own trash is in no list of the person's.
 */
export async function showInPlace(file: DriveFile, root: string): Promise<void> {
  if (!file.trashed) return goToPlace(file, root);
  const inside = file.explicitlyTrashed === false ? (await wayTo(file, root)).folders : [];
  const item = [...inside].reverse().find((folder) => folder.explicitlyTrashed) ?? file;
  if (item.ownedByMe || item.driveId) pickWhenListed(item.id, "trash", "center");
  go(file.driveId ? `/drive/trash/${file.driveId}` : "/drive/trash");
}
