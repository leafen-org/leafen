// The drive's changes as a screen follows them, the one way every app's
// screens do — the drive's lists, the office's homes and its open editors:
// the server says on its open socket that something of the person's in the
// drive changed (openOnServer.ts hearServer), never what, and the screen
// reads the changes list as the person from where it last read it. A socket
// opened again, or the page shown again, is told so too, for what changed
// while it wasn't open.
import { hearServer } from "./openOnServer";

export type DriveChange<F> = { changeType: "file" | "drive"; fileId?: string; driveId?: string; removed: boolean; file?: F };
type ChangeList<F> = { changes: DriveChange<F>[]; nextPageToken?: string; newStartPageToken?: string };

/**
 * Whether something went out of the person's reach among them — deleted, out
 * of their sight, or their access taken from it or from a folder or shared
 * drive above it, which the changes name alone: what a screen shows of an
 * item may have gone with it, and is read again.
 */
export const someLeft = <F>(changes: DriveChange<F>[]): boolean => changes.some((one) => one.removed);

/** Asks the drive's API as the person, the app's own way: what it answered, or why not. */
export type DriveGet = <T>(path: string) => Promise<T>;

/**
 * Follows the drive's changes from now on while the page holds the server
 * open: `told` has those since the last read, each item's facts as `fields`
 * asks for them; `terms` are more of the list's own (its labels, say).
 * Answers how to stop.
 */
export function followDriveChanges<F>(get: DriveGet, fields: string, told: (changes: DriveChange<F>[]) => void, terms: Record<string, string> = {}): () => void {
  let token: string | null = null;
  let reading = false, again = false, stopped = false;
  const read = (pageToken: string) => get<ChangeList<F>>(`/drive/v3/changes?${new URLSearchParams({
    pageToken, pageSize: "1000", includeRemoved: "true", includeItemsFromAllDrives: "true", supportsAllDrives: "true", ...terms,
    fields: `nextPageToken,newStartPageToken,changes(changeType,fileId,driveId,removed,file(${fields}))`,
  })}`);
  const look = async () => {
    if (reading) return void (again = true);
    reading = true;
    try {
      if (!token) token = (await get<{ startPageToken: string }>("/drive/v3/changes/startPageToken")).startPageToken;
      else {
        const all: DriveChange<F>[] = [];
        for (let at: string | undefined = token; at && !stopped;) {
          const page = await read(at);
          all.push(...page.changes);
          at = page.nextPageToken;
          if (page.newStartPageToken) token = page.newStartPageToken;
        }
        if (all.length && !stopped) told(all);
      }
    } catch {
      // Not read now: the next word from the server, or the screen shown again, reads from the same place.
    } finally {
      reading = false;
      if (again && !stopped) (again = false, void look());
    }
  };
  void look();
  const stop = hearServer("drive", () => void look());
  return () => {
    stopped = true;
    stop();
  };
}
