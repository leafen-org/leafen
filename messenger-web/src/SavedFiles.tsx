// The files the reader saved for later (a canvas's or a list's ⋮ "저장됨에
// 추가"), at the head of 저장됨 as Slack's lists them among the messages:
// each opened as it is pressed, or taken out; and how many there are, for
// the sidebar's 저장됨 row.
import { useSyncExternalStore } from "react";

import { act } from "./act";
import { callMethod } from "./api";
import { EmojiWords } from "./EmojiFace";
import { ReadFailed } from "./FailedLine";
import * as I from "./icons";
import { broadcast, listen, useLive } from "./liveBus";
import { useRead } from "./useRead";
import type { Words } from "./words";

type Saved = { id: string; title: string; kind: "canvas" | "list" | "file" };

async function readSaved() {
  const answer = await callMethod("stars.list");
  if (!answer.ok) return { why: answer.error };
  const items = (answer.items as { type: string; file?: { id: string; title?: string; name?: string; filetype?: string } }[]) ?? [];
  return {
    items: items.flatMap((item): Saved[] => (item.type === "file" && item.file
      ? [{ id: item.file.id, title: item.file.title || item.file.name || "", kind: item.file.filetype === "list" ? "list" : item.file.filetype === "quip" ? "canvas" : "file" }]
      : [])),
    next: "",
  };
}

// How many files are saved: told by every read of the saved items, and read
// again as one is saved or taken out on any of the reader's screens.
let count = 0;
let following = false;
const told = new Set<() => void>();
export function tellSavedFiles(files: number) {
  count = files;
  told.forEach((one) => one());
}
const isFile = (event: Record<string, unknown>) => (event.item as { type?: string } | undefined)?.type === "file";
export function useSavedFileCount(): number {
  if (!following) {
    following = true;
    listen((event) => {
      if ((event.type === "star_added" || event.type === "star_removed") && isFile(event))
        void readSaved().then((answer) => answer.items && tellSavedFiles(answer.items.length));
    });
  }
  return useSyncExternalStore((change) => (told.add(change), () => told.delete(change)), () => count);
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
