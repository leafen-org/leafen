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

async function writeParts(entries: [string, CopyPart][]): Promise<boolean> {
  try {
    const item = new ClipboardItem(Object.fromEntries(entries.map(([type, part]) => [type, blobOf(type, part)])));
    await navigator.clipboard.write([item]);
    return true;
  } catch {
    return false;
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

/**
 * What the clipboard holds of the types asked, each as text (absent where it
 * holds none of that type); null where the page may not read it — the
 * browser has no clipboard here (plain http), or refuses — and the screen
 * tells the person to paste with the keys.
 */
export async function readParts(types: string[]): Promise<Record<string, string | undefined> | null> {
  if (typeof navigator === "undefined" || !navigator.clipboard?.read) return null;
  try {
    const items = await navigator.clipboard.read();
    const read: Record<string, string | undefined> = {};
    for (const type of types) {
      const item = items.find((one) => one.types.includes(type));
      read[type] = item ? await (await item.getType(type)).text() : undefined;
    }
    return read;
  } catch {
    return null;
  }
}
