// A file shown as a card by what names it — a canvas's block, a list's
// cell — read by its ID, once for every card of it.
import { useEffect, useState } from "react";

import { callMethod } from "./api";
import type { FileObject } from "./filesWire.generated";
import { useLive } from "./liveBus";
import { filesOf, type ShownFile } from "./MessageFiles";
import { EARLY, ends } from "./useFresh";

export type CardFile = ShownFile & { canvas: boolean; list?: boolean; template?: boolean };
const files = new Map<string, Promise<CardFile | null>>();
// What a read found, to tell when its address ages.
const found = new Map<string, CardFile | null>();

// The answers that say a file is gone for this reader; any other failure is
// a failure, read again.
const GONE = new Set(["file_not_found", "file_deleted", "not_found", "access_denied"]);

/** A file's title as it was last read here, "" for one that wasn't. */
export const titleHere = (id: string) => found.get(id)?.title ?? "";

// The files a canvas or a list shows, asked for together as it is drawn, each
// call naming where they stand: another server may keep that, and is then asked
// once for them all.
const MOST = 100;
type Asked = { id: string; take: (file: FileObject | null) => void; fail: (why: Error) => void };
const waiting = new Map<string, Asked[]>();

function askTogether(holder: string) {
  const all = waiting.get(holder) ?? [];
  waiting.delete(holder);
  for (let from = 0; from < all.length; from += MOST) {
    const some = all.slice(from, from + MOST);
    void callMethod("files.infos", { files: some.map((one) => one.id).join(","), file: holder }).then((answer) => {
      for (const one of some) {
        if (answer.ok) one.take(answer.files.find((file) => file.id === one.id) ?? null);
        else one.fail(new Error(answer.error));
      }
    });
  }
}

/** A file as the server answers it now, null for one that is gone for this reader; a failure rejects. */
function ask(id: string, holder: string): Promise<FileObject | null> {
  if (holder)
    return new Promise((take, fail) => {
      const line = waiting.get(holder);
      if (line) return void line.push({ id, take, fail });
      waiting.set(holder, [{ id, take, fail }]);
      window.setTimeout(() => askTogether(holder), 0);
    });
  return callMethod("files.info", { file: id }).then((answer) => {
    if (answer.ok) return answer.file;
    if (GONE.has(answer.error)) return null;
    throw new Error(answer.error);
  });
}

/** A file a canvas or a list (holder, none for a message's block) shows, read
 * once for all of them — again once its address would end soon, as every
 * signed address is (useFresh's rule). A read that failed rejects: the file may
 * well be there. */
export function readFile(id: string, holder = ""): Promise<CardFile | null> {
  const had = found.get(id);
  if (had?.url && ends(had.url) - EARLY <= Date.now()) {
    files.delete(id);
    found.delete(id);
  }
  let read = files.get(id);
  if (!read) {
    read = ask(id, holder).then((raw) => {
      // Not kept: asked again the next time it is shown.
      if (!raw) return files.delete(id), null;
      const file: CardFile | null =
        raw.filetype === "quip" || raw.filetype === "list"
          ? {
              id, name: String(raw.title ?? ""), title: String(raw.title ?? ""), mimetype: String(raw.mimetype ?? ""), size: 0,
              url: "", download: "", user: String(raw.user ?? ""), link: "", alt: "",
              ...(raw.filetype === "list" ? { canvas: false, list: true } : { canvas: true }), created: raw.created, template: raw.is_template,
            }
          : ((file) => (file ? { ...file, canvas: false } : null))(filesOf([raw])?.[0]);
      found.set(id, file);
      return file;
    });
    read.catch(() => files.delete(id));
    files.set(id, read);
  }
  return read;
}

/** The same for a card: null for one that is gone, undefined while it is
 * read — and while a read that failed is tried again, never drawn as gone. */
export function useCardFile(id: string | null, holder = "") {
  const [file, setFile] = useState<CardFile | null | undefined>(undefined);
  const [turn, setTurn] = useState(0);
  // Put back, or given to the reader, it is read again.
  useLive((event) => {
    if (id && file === null && event.type === "file_change" && event.file_id === id) setTurn(turn + 1);
  });
  useEffect(() => {
    let timer = 0;
    setFile(undefined);
    // One someone just put in is theirs alone until the server has read the
    // canvas again: asked a few times before it is said to be gone. One that
    // couldn't be read is asked again, less often each time.
    const read = (left: number, failed: number) =>
      void readFile(id!, holder).then(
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
      if (had?.url && ends(had.url) - EARLY <= Date.now()) void readFile(id!, holder).then((got) => timer >= 0 && setFile(got), () => undefined);
    }, 60_000);
    return () => {
      window.clearTimeout(timer);
      window.clearInterval(again);
      timer = -1;
    };
  }, [id, holder, turn]);
  return file;
}
