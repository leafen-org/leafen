import { api, type SyncedBlockLocation } from "@/api";
import type { Session } from "@/types";

// Reads of where an original is, going on now, by the reader and the
// original: the copies of one original a page draws together ask once.
const reading = new Map<string, Promise<SyncedBlockLocation>>();

/**
 * Where a synced copy's original is — on its page, in the trash or gone —
 * read alone, without its copies (the toolbar's list of places reads those).
 * `original` names it where the copy knows it (its block, or a page whose
 * body it copies); copies naming the same one share the read going on.
 */
export function syncedOriginalPlace(session: Session, pageId: string, blockId: string, original = "") {
  const key = `${session.user.id} ${original || `${pageId} ${blockId}`}`;
  const going = reading.get(key);
  if (going) return going;
  const read = api.syncedBlockLocations(session, pageId, blockId, { copies: "none" })
    .then((places) => places.original).finally(() => reading.delete(key));
  reading.set(key, read);
  return read;
}
