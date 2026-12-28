import { isOutsidePicture, pictureShownAt } from "./outsidePictures";
import { serverOrigin } from "./serverOrigin";

// How long the pictures other sites keep may take to come before a page is printed without those still coming.
const PICTURES_WAIT_MS = 20_000;

/**
 * Where the document names a picture by a web address: each place such an
 * address stands in it. Read tag by tag and quote by quote, as the server
 * writes every attribute in double quotes: a pattern looking for the
 * address went letter by letter through a picture the document holds itself,
 * and one of some 6.5 MB ended the print ("Maximum call stack size exceeded").
 */
function webAddresses(html: string): { start: number; end: number }[] {
  const places: { start: number; end: number }[] = [];
  for (let tag = html.indexOf("<img"); tag >= 0; tag = html.indexOf("<img", tag)) {
    tag += 4;
    for (;;) {
      const open = html.indexOf('"', tag), end = html.indexOf(">", tag);
      if (open < 0 || (end >= 0 && end < open)) break;
      const close = html.indexOf('"', open + 1);
      if (close < 0) return places;
      if (/\ssrc=$/iu.test(html.slice(tag, open)) && /^https?:/iu.test(html.slice(open + 1, open + 7))) places.push({ start: open + 1, end: close });
      tag = close + 1;
    }
  }
  return places;
}

function unescaped(value: string) {
  return new DOMParser().parseFromString(`<a title="${value}"></a>`, "text/html").querySelector("a")?.title ?? "";
}

function escaped(value: string) {
  return value.replace(/&/gu, "&amp;").replace(/"/gu, "&quot;").replace(/</gu, "&lt;");
}

/**
 * The printable export with each picture another site keeps drawn from where
 * the server shows it (outsidePictures.ts), as on the page it prints: the
 * export names each by its own address, which the frame it is printed in
 * would ask itself. One that can't be had is left out of the print.
 */
export async function withPicturesShown(html: string, signal?: AbortSignal): Promise<string> {
  const places = webAddresses(html), addresses = new Map<string, string>();
  for (const { start, end } of places) {
    const written = html.slice(start, end);
    if (!addresses.has(written)) addresses.set(written, unescaped(written));
  }
  const outside = [...addresses].filter(([, address]) => isOutsidePicture(address));
  if (!outside.length) return html;
  const waiting = new AbortController();
  const stop = () => waiting.abort();
  const timer = window.setTimeout(stop, PICTURES_WAIT_MS);
  signal?.addEventListener("abort", stop, { once: true });
  const shown = new Map(await Promise.all(outside.map(async ([written, address]) => {
    const at = await pictureShownAt(address, waiting.signal);
    return [written, at && new URL(at, serverOrigin()).href] as const;
  })));
  window.clearTimeout(timer);
  signal?.removeEventListener("abort", stop);
  const parts: string[] = [];
  let from = 0;
  for (const { start, end } of places) {
    const at = shown.get(html.slice(start, end));
    if (at === undefined) continue;
    parts.push(html.slice(from, start), escaped(at));
    from = end;
  }
  return parts.join("") + html.slice(from);
}
