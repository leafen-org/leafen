// Opening an item tells the server it was seen (its viewedByMeTime). One
// someone else shared that the person took out of their views, or came to by
// its link, is back in them by it — in Shared with me, dated now, where it was
// shared with them itself, in Recent and in a search — (the server's comeBack).
import { api, type DriveFile } from "../api";

/** A file opened to be seen: told each time it is opened. */
export const sawFile = (id: string): void => void api.update(id, { viewedByMeTime: new Date().toISOString() }).catch(() => undefined);

/**
 * A folder opened (the last of the way to it, as far up as the person sees): told only where it comes back by it —
 * someone else's, outside the shared drives, taken out of their views or, with nothing above it, not yet in Shared with me.
 */
export function openedFolder(path: DriveFile[]): void {
  const folder = path[path.length - 1];
  if (!folder || folder.ownedByMe !== false || folder.driveId) return;
  if (folder.removedByMe || (path.length === 1 && !folder.sharedWithMeTime)) sawFile(folder.id);
}
