// A file shown as a card by what names it — a canvas's block, a list's
// cell — read by its ID alone, once for every card of it.
import { useEffect, useState } from "react";

import { callMethod } from "./api";
import { filesOf, type ShownFile } from "./MessageFiles";
import { EARLY, ends } from "./useFresh";

export type CardFile = ShownFile & { canvas: boolean };
const files = new Map<string, Promise<CardFile | null>>();
// What a read found, to tell when its address ages.
const found = new Map<string, CardFile | null>();

// The answers that say a file is gone for this reader; any other failure is
// a failure, read again.
const GONE = new Set(["file_not_found", "file_deleted", "not_found", "access_denied"]);

/** A file a canvas shows, read once for all of them — again once its
 * address would end soon, as every signed address is (useFresh's rule). A
 * read that failed rejects: the file may well be there. */
export function readFile(id: string): Promise<CardFile | null> {
  const had = found.get(id);
  if (had?.url && ends(had.url) - EARLY <= Date.now()) {
    files.delete(id);
    found.delete(id);
  }
  let read = files.get(id);
  if (!read) {
    read = callMethod("files.info", { file: id }).then((answer) => {
      if (!answer.ok) {
        // Not kept: asked again the next time it is shown.
        files.delete(id);
        if (GONE.has(answer.error)) return null;
        throw new Error(answer.error);
      }
      const raw = answer.file as Record<string, unknown>;
      const file: CardFile | null =
        raw.filetype === "quip"
          ? {
              id, name: String(raw.title ?? ""), title: String(raw.title ?? ""), mimetype: String(raw.mimetype ?? ""), size: 0,
              url: "", download: "", user: String(raw.user ?? ""), link: "", alt: "", canvas: true,
            }
          : raw.filetype === "list"
            ? null
            : ((file) => (file ? { ...file, canvas: false } : null))(filesOf([raw])?.[0]);
      found.set(id, file);
      return file;
    });
    files.set(id, read);
  }
  return read;
}

/** The same for a card: null for one that is gone, undefined while it is
 * read — and while a read that failed is tried again, never drawn as gone. */
export function useCardFile(id: string | null) {
  const [file, setFile] = useState<CardFile | null | undefined>(undefined);
  useEffect(() => {
    let timer = 0;
    setFile(undefined);
    // One someone just put in is theirs alone until the server has read the
    // canvas again: asked a few times before it is said to be gone. One that
    // couldn't be read is asked again, less often each time.
    const read = (left: number, failed: number) =>
      void readFile(id!).then(
        (got) => {
          if (timer < 0) return;
          if (got || left === 0) setFile(got);
          else timer = window.setTimeout(() => read(left - 1, failed), 2000);
        },
        () => {
          if (timer >= 0) timer = window.setTimeout(() => read(left, failed + 1), Math.min(2000 * 2 ** failed, 60_000));
        },
      );
    if (id) read(3, 0);
    // A card shown for hours has its address read anew before it ends.
    const again = window.setInterval(() => {
      const had = id ? found.get(id) : undefined;
      if (had?.url && ends(had.url) - EARLY <= Date.now()) void readFile(id!).then((got) => timer >= 0 && setFile(got), () => undefined);
    }, 60_000);
    return () => {
      window.clearTimeout(timer);
      window.clearInterval(again);
      timer = -1;
    };
  }, [id]);
  return file;
}
