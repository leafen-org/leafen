// An editor that opens its file again because the file changed under it: one
// of its versions was restored here, or another version was put in the drive
// outside the editor — uploaded, or written by an agent — while it was open,
// or someone else, or the person themself in another window, edits it now.
// The page opened again says which, once.
import { uploadFile } from "./api";
import { copyName } from "./copyName";
import type { MessageKey } from "./i18n";
import { takenAlong } from "./keptBeside";
import { editorAddress, type HomeKind } from "./kinds";
import { signedInAs } from "./whose";
import type { host } from "./wopi";

export type Why = "restored" | "newer" | "newerCopied" | "taken" | "takenCopied" | "apart";

const key = "leafen:office:reopened";
// A file taken says who has it by itself (Band.tsx).
const words: Record<Why, MessageKey | null> = {
  restored: "versions.restored", newer: "editor.newer", newerCopied: "editor.newerCopied", taken: null, takenCopied: "editor.keptApart",
  apart: "offline.apart",
};

/** The bands the person closes once read. */
export const closable: ReadonlySet<MessageKey> = new Set(Object.values(words).filter((key) => key !== null));

export function openAgain(fileId: string, why: Why): void {
  window.sessionStorage.setItem(key, JSON.stringify([fileId, why]));
  window.location.reload();
}

/** Goes on with a file of the person's own that took what they changed, the one it was of no longer theirs to change. */
export function openApart(kind: HomeKind, id: string): void {
  window.sessionStorage.setItem(key, JSON.stringify([id, "apart"]));
  window.location.assign(editorAddress(kind, id));
}

/** The file opening here says once that what its page left unsaved is in a copy beside it, a newer version come in (leftSaves.ts). */
export function sayKeptApart(fileId: string): void {
  window.sessionStorage.setItem(key, JSON.stringify([fileId, "takenCopied"]));
}

/** What the page says of the file having been opened again, told once; null where it wasn't. */
export function openedAgain(fileId: string): MessageKey | null {
  const kept = window.sessionStorage.getItem(key);
  if (!kept) return null;
  const [id, why] = JSON.parse(kept) as [string, Why];
  if (id !== fileId) return null;
  window.sessionStorage.removeItem(key);
  return words[why] ?? null;
}

/**
 * Keeps what the person changed and the drive can't take over a newer
 * version: as a copy beside the file, or in their My Drive where they may
 * not add to its folder — in theirs alone (whose.ts) —, with what the drive
 * keeps beside the file either way (keptBeside.ts). Answers the copy's ID.
 */
export async function keepApart(file: ReturnType<typeof host>, bytes: Uint8Array, name: string, mimeType: string, user: string, locale?: string): Promise<string> {
  const copy = copyName(name);
  const beside = await file.saveCopy(bytes, copy, locale).catch(() => null);
  if (beside) return /\/files\/([^/?]+)/u.exec(beside.Url)?.[1] ?? "";
  const along = await takenAlong(file.id, locale);
  if (!signedInAs(user)) throw new Error("another account is signed in here now");
  return (await uploadFile(new File([bytes as BlobPart], copy, { type: mimeType }), undefined, along)).id;
}
