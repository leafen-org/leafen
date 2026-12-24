// What each of the drive's lists holds, for what is done to items to show in
// it before the server says so (shown.ts), and the way to a folder the
// screens know of, drawn before the server's.
import { FOLDER_DEPTH, type DriveFile, type SharedDrive } from "../api";
import type { Source } from "./listing";
import { knownFolders, type ListRule } from "./shown";

/** Shared drives the screens read, by their IDs, for the head of their folders. */
export const knownDrives = new Map<string, SharedDrive>();

/**
 * What a list holds: an item in the trash none of these, a folder's list what
 * is in it, Starred what is starred; where chips narrow it, or only the server
 * knows (a search, Recent, Shared with me), what may leave it and no more: what the person took out of their views leaves those.
 */
export function ruleOf(source: Source, narrowed: boolean, compare: ListRule["compare"], inTrash = false): ListRule {
  const belongs = (file: DriveFile): boolean | undefined => {
    // A folder in the trash, opened by one it is shared with, holds what went in with it, as its owner told them it would.
    if (file.trashed && !(inTrash && file.explicitlyTrashed === false)) return false;
    switch (source.kind) {
      case "folder":
        return narrowed ? undefined : file.parents?.[0] === source.id;
      case "starred":
        return !file.starred ? false : narrowed ? undefined : true;
      case "shared":
      case "recent":
      case "search":
        return file.removedByMe ? false : undefined;
      default:
        return undefined;
    }
  };
  return { belongs, compare };
}

/** The folders from the top to a folder, as far up as the screens know them. */
export function knownTrail(id: string, root: string): DriveFile[] {
  const path: DriveFile[] = [];
  for (let at: string | undefined = id; at && at !== root && path.length <= FOLDER_DEPTH; at = path[0].parents?.[0]) {
    const folder = knownFolders.get(at);
    if (!folder) break;
    path.unshift(folder);
  }
  return path;
}
