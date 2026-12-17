// The pages of an office file for who may see it and not take it: the server
// can't lay the file out, so the office does, in a frame out of sight
// (/office/<kind>/d/<file>/pages), for someone who may edit the file and has
// the drive open (leafenPagesWanted), and gives them to the drive: a file on
// their screen, and one the drive's changes say wants them wherever it is —
// its readers barred from taking it as it is shared, here, on another screen
// or by an agent, or a reader waiting for its pages (files/following.ts) —
// so that its readers see it within moments, not once it is next opened.
import { useEffect } from "react";
import type { DriveFile } from "../api";
import { editorKind, editorKnown, editorsAvailable } from "./editors";
import { mayDrawUnseen, quiet } from "./officePictures";
import { askOffice } from "./officeOutOfSight";

/** Larger files aren't made, as the office doesn't. */
const SIZE_MOST = 64 << 20;
const MAKE_WAIT = 3 * 60_000;

const wanted = new Map<string, DriveFile>();
/** Made, or tried, while this page is open. */
const tried = new Set<string>();
let running = false;

async function run(): Promise<void> {
  if (running || !wanted.size || !mayDrawUnseen()) return;
  running = true;
  try {
    await editorsAvailable();
    for (const [key, file] of wanted) {
      if (!editorKnown(editorKind(file.mimeType))) continue;
      await quiet();
      tried.add(key);
      wanted.delete(key);
      await askOffice(file, "pages", MAKE_WAIT);
    }
  } finally {
    running = false;
  }
}

/** Has the pages wanted of the files made, once the hands rest: those shown, or those the drive's changes name. */
export function pagesWantedOf(files: (DriveFile | null)[]): void {
  for (const file of files) {
    if (!file?.leafenPagesWanted || Number(file.size ?? 0) > SIZE_MOST || !editorKind(file.mimeType)) continue;
    const key = `${file.id} ${file.headRevisionId ?? ""}`;
    if (!tried.has(key)) wanted.set(key, file);
  }
  void run();
}

/** Has the pages wanted of the files shown made, once the hands rest. */
export function usePagesMade(files: (DriveFile | null)[]): void {
  useEffect(() => pagesWantedOf(files), [files]);
}
