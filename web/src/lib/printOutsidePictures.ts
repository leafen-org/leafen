import { isOutsidePicture, pictureShownAt } from "./outsidePictures";
import { serverOrigin } from "./serverOrigin";

// How long the pictures other sites keep may take to come before a page is printed without those still coming.
const PICTURES_WAIT_MS = 20_000;
const PICTURE = /(<img\b[^>]*?\ssrc=")(https?:[^"]+)(")/giu;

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
  const addresses = new Map<string, string>();
  for (const [, , written] of html.matchAll(PICTURE)) {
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
  return html.replace(PICTURE, (tag, before: string, written: string, after: string) => {
    const at = shown.get(written);
    return at === undefined ? tag : `${before}${escaped(at)}${after}`;
  });
}
