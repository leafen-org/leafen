// The one way the screens of every app on the server put more than a text on
// the clipboard — a picture, or rich text beside its plain words — and read
// it back, as copyText.ts is for a text alone: screens that called the
// browser's clipboard themselves copied nothing over plain http on the local
// network, where it is missing, and some said nothing of it.
//
// The browser's clipboard first, its write started before anything is
// awaited: WebKit (Safari, the Mac app) takes only a write a press starts, so
// a part still being made goes as a promise and the clipboard waits for it.
// Then, where every part is text (plain, HTML), a copy event, which plain
// http has too. Where neither takes it the answer says so, and the screen
// tells the person the next way — the keys, or the picture to keep.

import { readClipboard } from "./clipboardRead";

/** A part of what is copied, by its type: a text, a file's bytes, or either still being made. */
export type CopyPart = string | Blob | Promise<string | Blob>;

/** What is copied, by type ("text/plain", "text/html", "image/png" …). */
export type CopyParts = Record<string, CopyPart>;

/** Puts the parts on the clipboard the one way; whether they are there. Call it from the press itself. */
export async function copyParts(parts: CopyParts): Promise<boolean> {
  const entries = Object.entries(parts);
  if (entries.length === 0) return false;
  // A part that fails before the clipboard asks for it is not left unheard.
  for (const [, part] of entries) if (part instanceof Promise) part.catch(() => undefined);
  // Without the browser's clipboard nothing is awaited before the copy event, which stays inside the press.
  if (clipboardHere() && await writeParts(entries)) return true;
  return copyByEvent(entries);
}

const clipboardHere = () => typeof navigator !== "undefined" && typeof ClipboardItem !== "undefined" && !!navigator.clipboard?.write;

/** The write before, once it has ended. A browser takes two of a page's at once for one, and the last to end leaves one of its parts there alone. */
let written: Promise<unknown> = Promise.resolve();
/** How long one that never ends holds back the next. */
const heldMs = 3_000;

async function writeParts(entries: [string, CopyPart][]): Promise<boolean> {
  const before = Promise.race([written, new Promise((done) => setTimeout(done, heldMs))]);
  try {
    const item = new ClipboardItem(Object.fromEntries(entries.map(([type, part]) => [type, before.then(() => blobOf(type, part))])));
    const writing = navigator.clipboard.write([item]);
    written = writing.catch(() => undefined);
    await writing;
    return true;
  } catch {
    return false;
  }
}

/**
 * Does `work`, the clipboard kept to copyParts meanwhile: words anything else in the page puts there by itself, as an
 * editor shown in it does at each copy, are held, and go on it after where `goes` answers so.
 */
export async function aloneOnClipboard<T>(work: () => Promise<T>, goes: (text: string) => Promise<boolean>): Promise<T> {
  // There only where the page came by a secure address; without it nothing else puts words there either.
  const clipboard: Clipboard | undefined = navigator.clipboard;
  if (!clipboard) return work();
  const own = clipboard.writeText;
  const others: Promise<unknown>[] = [];
  const held = (text: string) => {
    const put = goes(text).then((may) => (may ? own.call(clipboard, text) : undefined));
    others.push(put.catch(() => undefined));
    return put;
  };
  Object.defineProperty(clipboard, "writeText", { configurable: true, value: held });
  try {
    const done = await work();
    await Promise.all(others);
    return done;
  } finally {
    Reflect.deleteProperty(clipboard, "writeText");
  }
}

function blobOf(type: string, part: CopyPart): Promise<Blob> {
  return Promise.resolve(part).then((made) => (typeof made === "string" ? new Blob([made], { type }) : made));
}

/**
 * Text parts through a copy event the page starts on a hidden text box: the
 * event writes each type at once. A picture can't go so, and a page without
 * the keys has its copy refused (copyText.ts).
 */
async function copyByEvent(entries: [string, CopyPart][]): Promise<boolean> {
  if (typeof document === "undefined" || entries.some(([type]) => !type.startsWith("text/"))) return false;
  const texts: [string, string][] = [];
  for (const [type, part] of entries) {
    // Parts already made are taken as they are, so the copy stays inside the press.
    const made = typeof part === "string" ? part : await Promise.resolve(part).catch(() => null);
    const text = made instanceof Blob ? await made.text().catch(() => null) : made;
    if (text === null) return false;
    texts.push([type, text]);
  }
  if (typeof document.hasFocus === "function" && !document.hasFocus()) return false;
  let written = false;
  const write = (event: ClipboardEvent) => {
    if (!event.clipboardData) return;
    for (const [type, text] of texts) event.clipboardData.setData(type, text);
    event.preventDefault();
    event.stopImmediatePropagation();
    written = true;
  };
  const previousFocus = document.activeElement instanceof HTMLElement ? document.activeElement : null;
  const box = document.createElement("textarea");
  box.value = texts.find(([type]) => type === "text/plain")?.[1] ?? " ";
  box.setAttribute("readonly", "true");
  Object.assign(box.style, { position: "fixed", insetBlockStart: "0", insetInlineStart: "-9999px", opacity: "0" });
  document.body.appendChild(box);
  document.addEventListener("copy", write, true);
  box.select();
  try {
    return document.execCommand("copy") && written;
  } catch {
    return false;
  } finally {
    document.removeEventListener("copy", write, true);
    document.body.removeChild(box);
    previousFocus?.focus({ preventScroll: true });
  }
}

/** The pictures a clipboard is read for; a browser keeps one it was given as the first of them. */
const pictureTypes = ["image/png", "image/jpeg", "image/gif", "image/webp", "image/bmp"];

/**
 * What the clipboard holds as a paste's event brings it — words, HTML and a
 * picture as a file —, for a screen's own Paste to hand on as its keys do;
 * null where the page may not read it — the browser has no clipboard here
 * (plain http), or refuses — and the screen tells the person to paste with
 * the keys.
 */
export async function readPaste(): Promise<DataTransfer | null> {
  if (typeof navigator === "undefined" || !navigator.clipboard?.read) return null;
  return readClipboard(readHeld).catch(() => null);
}

async function readHeld(): Promise<DataTransfer> {
  const held = new DataTransfer();
  for (const item of await navigator.clipboard.read()) {
    for (const type of ["text/plain", "text/html"]) {
      if (item.types.includes(type) && !held.getData(type)) held.setData(type, await (await item.getType(type)).text());
    }
    const picture = pictureTypes.find((type) => item.types.includes(type));
    if (picture) held.items.add(new File([await item.getType(picture)], `image.${picture.slice("image/".length)}`, { type: picture }));
  }
  return held;
}
