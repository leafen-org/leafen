// The drive's lists follow what changes elsewhere — other people's changes,
// and the person's on another screen or by an agent — within seconds: the
// server says on its open socket that something of the person's changed, and
// the screens read the changes list from where they last read it, as the person
// (shared-web/src/driveChanges.ts, the way the office's screens follow it too).
// What changed shows where the lists hold it (shown.ts): changed in place, gone
// from where it no longer belongs, put where it now does; a list that only the
// server can say holds an item reads again — but a search, which stays as it was
// found —, and so do the folders' tree and the shared drives.
import { useSyncExternalStore } from "react";
import { followDriveChanges, type DriveChange } from "@leafen/shared-web/driveChanges";
import { call, FILE_FIELDS, type DriveFile } from "../api";
import { ApiError } from "../refusals";
import { pagesWantedOf } from "./officePages";
import { changed, fileEdits, gone, isPending } from "./shown";

type Changed = DriveChange<DriveFile>;

// A list a change may have put something in, which only the server can say, reads again on this.
let heard = 0;
const hearers = new Set<() => void>();
const heardAgain = () => {
  heard += 1;
  for (const hearer of hearers) hearer();
};

/** How many times items changed elsewhere, for a list that can't tell by itself whether it now holds one to read again on; none for one that can, or that stays as it was read (`stays`). */
export function useHeard(stays: boolean): number {
  const count = useSyncExternalStore((listener) => (hearers.add(listener), () => void hearers.delete(listener)), () => heard);
  return stays ? 0 : count;
}

// Items went out of the person's reach — deleted, their access taken away, from them or from a folder above them, which
// the changes name alone: a screen showing an item (a folder open, its path, the details, a preview) reads it again on
// this, and one the server no longer answers for them shows nothing more of it.
let lost = 0;
const losers = new Set<() => void>();
const lostAgain = () => {
  lost += 1;
  for (const loser of losers) loser();
};

/** How many times items went out of the person's reach, for a screen showing one to read it again on. */
export function useLostHeard(): number {
  return useSyncExternalStore((listener) => (losers.add(listener), () => void losers.delete(listener)), () => lost);
}

/** Whether a refusal says the item isn't there for the person any more. */
export const outOfReach = (error: unknown): boolean => error instanceof ApiError && (error.status === 404 || error.status === 403);

/**
 * Follows the changes from now on while the screens are open; `aside` reads
 * again what isn't a list of items. Answers how to stop.
 */
export function followChanges(aside: () => void): () => void {
  return followDriveChanges<DriveFile>(call, FILE_FIELDS, (all) => show(all, aside), { includeLabels: "*" });
}

/** Shows what changed, what an action of this screen is doing aside: that shows as the server answers it. */
function show(all: Changed[], aside: () => void): void {
  const last = new Map<string, Changed>();
  let drives = false;
  for (const one of all) {
    if (one.changeType === "drive") {
      drives = true;
      // A shared drive deleted goes with all it held, as its top folder (of its ID) would.
      if (one.removed && one.driveId) last.set(one.driveId, { ...one, fileId: one.driveId });
    } else if (one.fileId && !isPending(one.fileId)) last.set(one.fileId, one);
  }
  const now = [...last.values()];
  const files = now.flatMap((one) => (!one.removed && one.file ? [one.file] : []));
  const away = now.flatMap((one) => (one.removed && one.fileId ? [one.fileId] : []));
  if (files.length) fileEdits.show(changed(files));
  // A file whose readers now wait for its pages has them made, whether or not a list here shows it — one an action of
  // this screen is changing too, as one shared here with its readers barred from taking it.
  pagesWantedOf(all.flatMap((one) => (one.changeType === "file" && !one.removed && one.file ? [one.file] : [])));
  if (away.length) fileEdits.show(gone(away));
  if (files.length) heardAgain();
  if (drives || files.some((file) => file.mimeType === "application/vnd.google-apps.folder") || away.length) aside();
  if (away.length) lostAgain();
}
