// The files the reader saved for later (a canvas's or a list's ⋮ "저장됨에
// 추가"), at the head of 저장됨 as Slack's lists them among the messages:
// each opened as it is pressed, or taken out; and how many there are, for
// the sidebar's 저장됨 row.
import { useSyncExternalStore } from "react";

import { act } from "./act";
import { callMethod, nextCursor } from "./api";
import { EmojiWords } from "./EmojiFace";
import { ReadFailed } from "./FailedLine";
import * as I from "./icons";
import { broadcast, listen, useLive } from "./liveBus";
import type { SavedItem, StarEvent } from "./starsWire.generated";
import { useRead } from "./useRead";
import type { Words } from "./words";

type Saved = { id: string; title: string; kind: "canvas" | "list" | "file" };

async function readSaved() {
  const items: Saved[] = [];
  // A file saved is as files.info has it; all of them, a page at a time.
  for (let cursor = ""; ; ) {
    const answer = await callMethod("stars.list", { types: "file", limit: "1000", ...(cursor ? { cursor } : {}) });
    if (!answer.ok) return { why: answer.error };
    const page = (answer.items as (Omit<SavedItem, "file"> & { file?: { id: string; title?: string; name?: string; filetype?: string } })[]) ?? [];
    items.push(...page.flatMap((item): Saved[] => (item.type === "file" && item.file
      ? [{ id: item.file.id, title: item.file.title || item.file.name || "", kind: item.file.filetype === "list" ? "list" : item.file.filetype === "quip" ? "canvas" : "file" }]
      : [])));
    if (!(cursor = nextCursor(answer))) return { items, next: "" };
  }
}

/** Reads which files are saved anew, as the saved messages are. */
export function readSavedFiles() {
  void readSaved().then((answer) => answer.items && tellSavedFiles(answer.items.map((one) => one.id)));
}

// Which files are saved: told by every read of the saved items, and read
// again as one is saved or taken out on any of the reader's screens.
let saved = new Set<string>();
let following = false;
const told = new Set<() => void>();
export function tellSavedFiles(files: string[]) {
  saved = new Set(files);
  told.forEach((one) => one());
}
const isFile = (event: Record<string, unknown>) => (event.item as Partial<StarEvent["item"]> | undefined)?.type === "file";
export function useSavedFileCount(): number {
  if (!following) {
    following = true;
    listen((event) => {
      if ((event.type === "star_added" || event.type === "star_removed") && isFile(event))
        readSavedFiles();
    });
  }
  return useSyncExternalStore((change) => (told.add(change), () => told.delete(change)), () => saved.size);
}

/** Whether a file is saved, for a menu as it opens. */
export const isFileSaved = (id: string) => saved.has(id);

/** Saves a file for later or takes it out, as its menu's line says. */
export function saveFile(t: Words, id: string, say: (text: string) => void) {
  const on = !saved.has(id);
  void act(on ? "stars.add" : "stars.remove", { file: id }).then((went) => {
    if (!went) return;
    tellSavedFiles(on ? [...saved, id] : [...saved].filter((one) => one !== id));
    if (on) say(t("savedForLater"));
  });
}

export function SavedFiles({ t, none }: { t: Words; none: boolean }) {
  const read = useRead<Saved>("saved-files", readSaved);
  useLive((event) => {
    if (event.type === "star_added" || event.type === "star_removed") read.reload();
  });
  return (
    <>
      {none && read.known && read.items.length === 0 && <p className="m-empty">{t("noSaved")}</p>}
      {read.why && <ReadFailed t={t} why={read.why} words={t("savedFailed")} onRetry={read.again} />}
      {read.items.map((one) => (
        <div key={one.id} className="m-saved-file">
          <button type="button" className="m-saved-file-open" disabled={one.kind === "file"} onClick={() => broadcast({ type: `open_${one.kind}`, file: one.id })}>
            {one.kind === "list" ? <I.ListTable size={18} /> : one.kind === "canvas" ? <I.Canvas size={18} /> : <I.Files size={18} />}
            <strong><EmojiWords text={one.title || t("untitled")} /></strong>
          </button>
          <button type="button" className="m-icon-button" aria-label={t("removeSaved")} title={t("removeSaved")} onClick={() => void act("stars.remove", { file: one.id }).then((went) => went && read.reload())}>
            <I.Bookmark size={16} filled />
          </button>
        </div>
      ))}
    </>
  );
}
