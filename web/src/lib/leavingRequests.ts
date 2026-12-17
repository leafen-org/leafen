// What a page's going does to its requests (lib/pageLeaving.ts). From the
// moment the browser asks the page to go, it cuts off what the page has out
// and refuses what the page asks till the next address shows: WebKit says so
// in the console for each request ("Fetch API cannot load … due to access
// control checks."), Firefox for an answer's body cut off ("Failed to read
// data from the ReadableStream"), and each read failed as if the server were
// away. So a read asked then waits till the page proves to stay, and one cut
// off then goes again once it does: whoever waits on it waits on, quietly,
// and a page that goes takes the wait with it. A change asked then goes as
// one that outlives the page, which the browser lets through, while there is
// room for its body (outlivingRoom).

import { pageGoing, whenPageStays } from "./pageLeaving";
import { isReadRequest } from "./readRequests";

const API_ROOT_PATH = "/api/leafen/v1";
// The requests that outlive the page and are out at once carry 64 KiB in all
// (fetch's keepalive limit): past it Chrome and WebKit refuse one at once,
// a TypeError, so it never left (2026-12-07: the 1,000 lines an Undo took
// out, 101 KB, failed so as the Mac app reloaded the page). One that has no
// room goes as an ordinary request instead: the page's going may cut it off,
// and what asked it keeps it to go again — a page's changes are written down
// as it goes, and go once it opens again (nativePageMutationLeaving.ts).
const OUTLIVING_MOST = 64 * 1024;
// The bytes of those out now.
let outlivingOut = 0;

const requestOf = (input: RequestInfo | URL) => (typeof Request !== "undefined" && input instanceof Request ? input : null);

/** Whether a request only reads — a GET or a HEAD, or one of the API's reads sent as a POST — and isn't made to outlive the page. */
function onlyReads(input: RequestInfo | URL, init: RequestInit) {
  const request = requestOf(input);
  if ((init.keepalive ?? request?.keepalive) === true) return false;
  const method = (init.method ?? request?.method ?? "GET").toUpperCase();
  if (method === "GET" || method === "HEAD") return true;
  if (method !== "POST") return false;
  try {
    const base = typeof location === "undefined" ? "http://localhost/" : location.href;
    const path = new URL(request?.url ?? String(input), base).pathname;
    const at = path.indexOf(`${API_ROOT_PATH}/`);
    return at >= 0 && isReadRequest(method, path.slice(at + API_ROOT_PATH.length));
  } catch {
    return false;
  }
}

/** A text's length in UTF-8, as it goes. */
function utf8Bytes(text: string) {
  let bytes = 0;
  for (let at = 0; at < text.length; at += 1) {
    const code = text.charCodeAt(at);
    if (code < 0x80) bytes += 1;
    else if (code < 0x800) bytes += 2;
    else if (code >= 0xd800 && code < 0xdc00 && at + 1 < text.length) { bytes += 4; at += 1; }
    else bytes += 3;
  }
  return bytes;
}

/** The bytes a body sends, as far as they are known before it goes (more than `room` at least); one not known never outlives the page. */
function bodyBytes(body: BodyInit | null | undefined, room: number): number {
  if (body == null) return 0;
  // Each character is a byte at least: one longer than the room is past it without counting.
  if (typeof body === "string") return body.length > room ? Infinity : utf8Bytes(body);
  if (body instanceof Blob) return body.size;
  if (body instanceof ArrayBuffer) return body.byteLength;
  if (ArrayBuffer.isView(body)) return body.byteLength;
  if (body instanceof URLSearchParams) return utf8Bytes(body.toString());
  return Infinity;
}

const NOTHING_HELD = () => undefined;

/**
 * Whether a request that is to outlive the page has room to: then it holds
 * its bytes till `settled`; without room it goes as an ordinary request.
 */
function outlivingRoom(init: RequestInit): { init: RequestInit; settled: () => void } {
  const bytes = bodyBytes(init.body, OUTLIVING_MOST - outlivingOut);
  if (outlivingOut + bytes > OUTLIVING_MOST) return { init: init.keepalive ? { ...init, keepalive: false } : init, settled: NOTHING_HELD };
  outlivingOut += bytes;
  let held = true;
  return {
    init: init.keepalive ? init : { ...init, keepalive: true },
    settled: () => {
      if (held) outlivingOut -= bytes;
      held = false;
    },
  };
}

/** Whether a request with this body would outlive the page if it went now: whether the room left has it (outlivingRoom). */
export function outlivingHasRoom(body: string) {
  return outlivingOut + bodyBytes(body, OUTLIVING_MOST - outlivingOut) <= OUTLIVING_MOST;
}

/**
 * How a request goes as the page stands: a read asked while it goes `waits`;
 * a change asked then, or one asked to outlive the page, outlives it while
 * there is room (outlivingRoom) — `settled` once it is answered or failed.
 */
export function asPageStands(input: RequestInfo | URL, init: RequestInit): { waits: boolean; init: RequestInit; settled: () => void } {
  const going = pageGoing();
  if (going && onlyReads(input, init)) return { waits: true, init, settled: NOTHING_HELD };
  // A change made as a Request goes as its asker made it.
  if (requestOf(input)) return { waits: false, init, settled: NOTHING_HELD };
  if (init.keepalive === true || going) return { waits: false, ...outlivingRoom(init) };
  return { waits: false, init, settled: NOTHING_HELD };
}

/** Whether a failed request was a read the page's going cut off, its asker still waiting, that can go again. */
export function readCutAsPageGoes(input: RequestInfo | URL, init: RequestInit, signal?: AbortSignal | null) {
  return pageGoing() && !signal?.aborted && onlyReads(input, init) && !requestOf(input)?.body;
}

/** Whether an answer's body that failed was cut off by the page's going, its asker still waiting. */
export function bodyCutAsPageGoes(signal?: AbortSignal | null) {
  return pageGoing() && !signal?.aborted;
}

/**
 * Says a request's failure (`say`), or, met as the page goes, once the page
 * proves to stay. Unlike a read, a change that was out then isn't sent again
 * here — it may have reached the server — and fails to whoever asked it; but
 * the page's going cut it off (Firefox and WebKit do), which is no failure of
 * the product's, so a page that goes says nothing of it: opened and left at
 * once, a page said in its console that its visit's note couldn't be sent.
 */
export function sayAsPageStands(say: () => void) {
  if (pageGoing()) void whenPageStays().then(say);
  else say();
}

/** Settles once the page proves to stay; fails as its asker gives up. */
export function untilPageStays(signal?: AbortSignal | null): Promise<void> {
  const reason = () => signal?.reason ?? new DOMException("Aborted", "AbortError");
  if (signal?.aborted) return Promise.reject(reason());
  return new Promise<void>((resolve, reject) => {
    const stop = () => reject(reason());
    signal?.addEventListener("abort", stop, { once: true });
    void whenPageStays().then(() => {
      signal?.removeEventListener("abort", stop);
      resolve();
    });
  });
}
