// The picture of an office file no one has opened in its editor yet: the
// office draws its first page in a frame out of sight
// (/office/<kind>/d/<file>/picture) and gives it to the drive. Files seen
// without one are drawn first, then a few of those just uploaded; the rest
// when someone looks at their folder. One at a time, once the uploads are
// done and the hands rest, and never on a phone or where data is saved.
import { useEffect, useRef, useSyncExternalStore, type RefObject } from "react";
import { api, type DriveFile } from "../api";
import { editorKind, editorKnown, editorsAvailable } from "./editors";
import { askOffice } from "./officeOutOfSight";
import { uploadsLeft } from "./uploads";

/** Larger files aren't drawn, as the office doesn't. */
const SIZE_MOST = 64 << 20;
/** Of the files uploaded together, how many are drawn unseen. */
const UNSEEN_MOST = 20;
const DRAW_WAIT = 40_000;
/** How long the keyboard and the pointer rest before one is drawn. */
const REST = 1500;

const seen = new Map<string, DriveFile>();
let uploaded: DriveFile[] = [];
/** Drawn, or tried, while this page is open: a version that couldn't be drawn isn't tried again. */
const tried = new Set<string>();
const links = new Map<string, string>();
const listeners = new Set<() => void>();
let running = false;
let touched = 0;
for (const name of ["pointermove", "pointerdown", "keydown", "wheel"]) window.addEventListener(name, () => void (touched = Date.now()), { passive: true, capture: true });

const versionOf = (file: DriveFile) => `${file.id} ${file.headRevisionId ?? ""}`;

function drawable(file: DriveFile): boolean {
  const size = Number(file.size ?? 0);
  return !file.hasThumbnail && !file.trashed && file.capabilities?.canEdit !== false && size > 0 && size <= SIZE_MOST && editorKnown(editorKind(file.mimeType)) && !tried.has(versionOf(file));
}

const saves = () => (navigator as { connection?: { saveData?: boolean } }).connection?.saveData === true;
const phone = () => window.matchMedia("(max-width: 800px), (pointer: coarse) and (max-height: 500px)").matches;

/** Whether this page may have the office draw out of sight: one framed in another, such as a dialog in an editor, leaves it to the page it is in. */
export const mayDrawUnseen = () => window.top === window && !saves() && !phone();

/** Comes back when nothing is going up, the page is looked at and the person's hands rest. */
export async function quiet(): Promise<void> {
  while (uploadsLeft() > 0 || document.hidden || Date.now() - touched < REST || document.querySelector(".scrim, .menu-layer, .preview")) {
    await new Promise((next) => window.setTimeout(next, 400));
  }
  if ("requestIdleCallback" in window) await new Promise<void>((next) => window.requestIdleCallback(() => next(), { timeout: 2000 }));
}

/** Has the office draw a file; whether it gave the drive a picture. */
const draw = (file: DriveFile): Promise<boolean> => askOffice(file, "picture", DRAW_WAIT).then((said) => said?.given === true);

async function run(): Promise<void> {
  if (running || !mayDrawUnseen()) return;
  running = true;
  try {
    await editorsAvailable();
    for (;;) {
      const next = [...seen.values(), ...uploaded].find(drawable);
      if (!next) return;
      await quiet();
      // Gone from sight meanwhile, it waits until it is seen again.
      if (!seen.has(next.id) && !uploaded.includes(next)) continue;
      tried.add(versionOf(next));
      if (!(await draw(next))) continue;
      const link = (await api.get(next.id).catch(() => null))?.thumbnailLink;
      if (!link) continue;
      links.set(next.id, link);
      for (const listener of listeners) listener();
    }
  } finally {
    running = false;
  }
}

/** An office file was uploaded: it is drawn, unless many came with it. */
export function drawUploaded(file: DriveFile): void {
  if (!editorKind(file.mimeType)) return;
  uploaded = uploaded.filter((each) => !tried.has(versionOf(each)));
  if (uploaded.length >= UNSEEN_MOST) return;
  uploaded.push(file);
  void run();
}

/** The picture drawn of a file whose place (`box`) shows without one: drawn while it is in sight, undefined until then. */
export function useOfficePicture(file: DriveFile, box: RefObject<HTMLElement | null>): string | undefined {
  const link = useSyncExternalStore((listener) => (listeners.add(listener), () => listeners.delete(listener)), () => links.get(file.id));
  const latest = useRef(file);
  latest.current = file;
  const wanted = !file.hasThumbnail && editorKind(file.mimeType) !== null;
  useEffect(() => {
    const place = box.current;
    if (!wanted || !place) return;
    const { id } = file;
    const watch = new IntersectionObserver(([entry]) => {
      if (entry.isIntersecting) seen.set(id, latest.current);
      else seen.delete(id);
      if (entry.isIntersecting) void run();
    });
    watch.observe(place);
    return () => {
      watch.disconnect();
      seen.delete(id);
    };
  }, [file.id, file.headRevisionId, wanted, box]);
  return file.hasThumbnail ? undefined : link;
}
