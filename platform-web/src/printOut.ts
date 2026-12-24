// Printing a page an app made (sdk/platform/ui/leafen.js printOut): the app's
// own frame may open no print window, so its HTML is printed here, in a frame
// of this page no one sees. What an app hands over may hold anything, words of
// someone else's among it, so the frame runs no script — it is never given
// allow-scripts, only what print() of it takes — and loads nothing from
// anywhere: what is drawn is in the HTML itself, pictures and fonts as data:.
// What draws nothing on paper is left out first — scripts, links to other
// files, frames —, and what is left is put in the frame as it was read, never
// written out and read again as something else. A
// sheet's size and margins are the app's to say, by @page in its own styles.
import { inPhoneApp } from "@leafen/shared-web/packagedOrigins";
import { pressedInApp } from "./appPress";
import { refusal } from "./refusals";

/** The most an app may hand over to print, in characters, its pictures in it. */
const most = 64 * 1024 * 1024;
/**
 * How long a picture that doesn't come is waited for, and, in a browser that never says its print window closed, how
 * long the page's title stays the file's and the printed page is there: Leafen's app on Linux prints it only as the
 * person presses the window's button.
 */
const drawnWithin = 10_000, titleFor = 60_000, goneAfter = 10 * 60_000;

/** What the printed page may load, before any of the app's own HTML. */
const policy = "default-src 'none'; img-src data: blob:; font-src data:; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'";
/** What has nothing of its own to draw on paper. */
const leftOut = "script, noscript, template, link, meta, base, iframe, frame, frameset, object, embed, applet, portal, fencedframe";
/** Attributes that say nothing of how an element is drawn. */
const undrawn = ["ping", "attributionsrc"];

let printing: (() => void) | undefined;

/** Prints the page an app's screen asked for, and answers what the screen is told of it. */
export async function printOut(language: string, asked: { html?: unknown; title?: unknown }): Promise<object> {
  const no = (code: string) => ({ ok: false, ...refusal(language, code) });
  if (!(await pressedInApp())) return no("print_not_pressed");
  if (typeof asked.html !== "string") return no("request");
  if (asked.html.length > most) return no("size");
  // A phone app's window prints nothing.
  if (inPhoneApp()) return no("not_here");
  try {
    await printPage(asked.html, typeof asked.title === "string" ? asked.title.trim().slice(0, 200) : "");
    return { ok: true };
  } catch (error) {
    console.error(error);
    return no("failed");
  }
}

async function printPage(html: string, title: string): Promise<void> {
  printing?.();
  const frame = document.createElement("iframe");
  frame.setAttribute("sandbox", "allow-same-origin allow-modals");
  frame.setAttribute("referrerpolicy", "no-referrer");
  frame.setAttribute("aria-hidden", "true");
  frame.tabIndex = -1;
  // A sheet's size: Safari lays a printed page's own lengths (vh, a picture's height) out by the frame on screen.
  Object.assign(frame.style, { position: "fixed", insetInlineEnd: "0", insetBlockEnd: "0", width: "210mm", height: "297mm", border: "0", visibility: "hidden", zIndex: "-1" });
  // Chrome names a PDF after this page's title, and reads it as the file is saved.
  const before = document.title;
  const retitle = () => { if (title && document.title === title) document.title = before; };
  const remove = () => {
    retitle();
    frame.remove();
    if (printing === remove) printing = undefined;
  };
  printing = remove;
  const loaded = new Promise<void>((resolve) => { frame.addEventListener("load", () => resolve(), { once: true }); });
  const late = () => new Promise<void>((resolve) => { window.setTimeout(resolve, drawnWithin); });
  frame.srcdoc = `<!doctype html><html><head><meta http-equiv="Content-Security-Policy" content="${policy}"><meta http-equiv="x-dns-prefetch-control" content="off"><title></title></head><body></body></html>`;
  document.body.append(frame);
  try {
    await Promise.race([loaded, late()]);
    const view = frame.contentWindow, page = frame.contentDocument;
    if (!view || !page) throw new Error("The page to print didn't open.");
    page.title = title;
    putIn(page, html);
    await Promise.race([Promise.all([page.fonts?.ready, ...[...page.images].map((image) => image.decode().catch(() => undefined))]), late()]);
    // Another print took its place meanwhile.
    if (!frame.isConnected) return;
    view.addEventListener("afterprint", () => window.setTimeout(remove, 0), { once: true });
    if (title) document.title = title;
    view.print();
    window.setTimeout(retitle, titleFor);
    window.setTimeout(remove, goneAfter);
  } catch (error) {
    remove();
    throw error;
  }
}

/** Puts the app's HTML in the page to print, without what isn't drawn there. */
function putIn(page: Document, html: string): void {
  // Read apart from any page: nothing of it runs or loads here.
  const read = new DOMParser().parseFromString(html, "text/html");
  for (const each of read.querySelectorAll(leftOut)) each.remove();
  for (const name of undrawn) for (const each of read.querySelectorAll(`[${name}]`)) each.removeAttribute(name);
  for (const { name, value } of read.documentElement.attributes) page.documentElement.setAttribute(name, value);
  for (const each of read.head.querySelectorAll("style")) page.head.append(page.importNode(each, true));
  page.body.replaceWith(page.importNode(read.body, true));
}
