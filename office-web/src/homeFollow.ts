// A kind's home follows what changes elsewhere — a file put in the trash,
// renamed, deleted, or no longer shared with the person, in another tab, by
// someone else or by an agent — as the original's list does within seconds:
// it hears the drive's changes the way the drive's own lists do (shared-web
// driveChanges.ts), and where one is of a file it shows, or of its kind, or
// something went from the person's reach (a folder or a shared drive above a
// file shown), it reads the list again as far as it was shown, the cards
// staying until then.
// So a card is never left for a file that is gone, nor with a name it no
// longer has, for the person to rename, remove or open from.
import { useEffect, useRef } from "react";
import { followDriveChanges, someLeft } from "@leafen/shared-web/driveChanges";
import { driveGet, type OfficeFile } from "./api";
import { sendLeftSaves } from "./leftSaves";
import { sendKeptCopies } from "./unsentCopies";

/**
 * Has the list read `again` when what changed in the drive is of a file it
 * shows (`shown`) or of one of its types; and makes the copies an editor of
 * the person's (`user`) that went left on this device (unsentCopies.ts), and
 * sends the saves one left there (leftSaves.ts).
 */
export function useFollowedList(user: string, mimeTypes: string[], shown: OfficeFile[] | null, again: () => void): void {
  useEffect(() => sendKeptCopies(user), [user]);
  useEffect(() => sendLeftSaves(user), [user]);
  const now = useRef({ mimeTypes, shown, again });
  now.current = { mimeTypes, shown, again };
  useEffect(() => followDriveChanges<{ mimeType?: string }>(driveGet, "mimeType", (changes) => {
    const { mimeTypes, shown, again } = now.current;
    const listed = new Set(shown?.map((file) => file.id));
    // Anything gone from the person's reach may take files shown with it: a folder's, or a shared drive's.
    const ours = someLeft(changes) ||
      changes.some((one) => one.changeType === "file" && ((one.fileId && listed.has(one.fileId)) || mimeTypes.includes(one.file?.mimeType ?? "")));
    if (ours) again();
  }), []);
}
