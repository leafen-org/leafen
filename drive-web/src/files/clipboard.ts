// The drive's clipboard for items, as the original's ⌘C, ⌘X, ⇧⌘C and ⌘V: the
// items go to the system clipboard as links — the original's two forms, each
// item's name linked to its address (⌘C, ⌘X) or its address with its name
// as the plain text (⇧⌘C) — so they paste as links in a page, a message or
// another app, and paste as items in a folder of the drive, in this tab or
// another. A paste in the drive reads the items from what the clipboard holds
// at that moment: copies for a copy, a move for a cut, shortcuts for ⇧⌘V.
// Where the system clipboard can't be written, the items wait in the page.
import { copyParts } from "@leafen/shared-web/copyParts";
import { api, type DriveFile } from "../api";

/** The note in what is copied that names the items, as the original's carries one: read back on a paste. */
const NOTE = "Leafen drive items:";

type Held = { files: DriveFile[]; cut: boolean };
type Words = { text: string; html: string };

let held: Held | null = null;
/** Whether the system clipboard took the items held, so a paste goes by what it holds now. */
let written = false;
/** The note of a cut already pasted: a cut is pasted once, though the clipboard still holds it. */
let spent = "";

const escape = (text: string) => text.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");

/** The items as the original puts them on the clipboard: links one a line in the text, linked names one a line in the page form. */
export function wordsOf(files: DriveFile[], link: (file: DriveFile) => string, cut: boolean, titles: boolean): Words {
  const note = JSON.stringify({ ids: files.map((file) => file.id), cut });
  const links = files.map((file) => {
    const address = escape(link(file));
    return `<a href="${address}">${titles ? address : escape(file.name)}</a>`;
  });
  return {
    text: (titles ? files.map((file) => file.name) : files.map(link)).join("\r\n"),
    html: `<!-- ${NOTE}${note} --><html><head></head><body>${links.join("<br>")}</body></html>`,
  };
}

/** Holds items copied or cut, and puts their words on the system clipboard; called from the key's press itself. */
export function hold(files: DriveFile[], cut: boolean, words: Words): void {
  held = { files, cut };
  written = false;
  spent = "";
  void copyParts({ "text/plain": words.text, "text/html": words.html }).then((done) => {
    if (held?.files === files) written = done;
  });
}

/**
 * The items a paste brings: those the clipboard names, else — where the
 * system clipboard couldn't take them — those held here. `html` is null
 * where the browser brought no paste to read (WebKit has none outside a
 * text field): then what is held here is all there is to go by.
 */
export async function pastedItems(html: string | null): Promise<Held | null> {
  if (html === null) return held;
  const named = noteIn(html);
  if (!named) return written ? null : held;
  const note = JSON.stringify(named);
  if (named.cut && note === spent) return null;
  if (named.cut) spent = note;
  const same = held && held.files.length === named.ids.length && held.files.every((file, index) => file.id === named.ids[index]);
  const files = same && held ? held.files : (await Promise.all(named.ids.map((id) => api.get(id).catch(() => null)))).filter((file): file is DriveFile => file !== null);
  return files.length ? { files, cut: named.cut } : null;
}

function noteIn(html: string): { ids: string[]; cut: boolean } | null {
  const at = html.indexOf(NOTE);
  if (at < 0) return null;
  const end = html.indexOf("-->", at);
  try {
    const note = JSON.parse(html.slice(at + NOTE.length, end < 0 ? undefined : end)) as { ids?: unknown; cut?: unknown };
    const ids = Array.isArray(note.ids) ? note.ids.filter((id): id is string => typeof id === "string" && id.length > 0 && id.length < 200) : [];
    return ids.length ? { ids: ids.slice(0, 1000), cut: note.cut === true } : null;
  } catch {
    return null;
  }
}

/** A cut is pasted once; what was copied can be pasted again. */
export function pasted(cut: boolean): void {
  if (!cut) return;
  held = null;
  written = false;
}
