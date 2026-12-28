// A file of an editors' package, read by a page of the server's own: for itself, or to hand to a frame with no origin
// (frameFiles.ts). Its address names the package as it is (leafen-drive/drive/engine.go), and the browser is told to keep
// what it reads there for good — but its cache is shared with every site it opens and drops what was read longest
// ago, and keeps no answer larger than a share of its size (an eighth in Chrome, 10 MB in WebKit): an engine of tens of
// megabytes came again every so often in a busy browser, or at every opening, and the fonts of some megabytes with it;
// after an hour of other sites' pictures so did those of a few hundred kilobytes, three megabytes of them for a document.
// So the page keeps all but the least itself, in the browser's caches, which it keeps apart from every other site's and
// lets go of only when the disk runs short: by the package and the file's name; those of a package the server has no
// more go as one of the new one is kept. A page that has no such caches (one not served over https, but the
// computer's own) leaves them to the browser; and one whose worker keeps them, with offline on (leafen-drive/drive-web/public/sw.js),
// leaves them to that, which keeps the same files whole: twice over they were half a gigabyte.

import { putWhole } from "./keptWhole";

const KEPT = "leafen-office-engines";
/** A smaller answer, as it is sent, is left to the browser. */
const LEAST_BYTES = 32 << 10;
/** How much an answer says it sends, or, of a file the server packs as it goes, has unpacked. */
const sizeOf = ({ headers }: Response) => Number(headers.get("Content-Length") ?? headers.get("X-Leafen-Unpacked-Length") ?? Infinity);
/**
 * How many bytes the file has whole, unpacked, as the server says it of every one of a package's files; 0 where the answer
 * doesn't: one the browser had from an earlier version, whose length is only what was sent, which may be cut short.
 */
const wholeOf = ({ headers }: Response) => Number(headers.get("X-Leafen-Unpacked-Length") ?? 0) || 0;
/** An engine's file: its package by its bytes, whom the address is for, signed, and its name. */
const ENGINE_FILE = /^\/office\/engine\/([^/]+)\/[^/]+\/(.+)$/u;

type Where = { key: string; folder: string; hash: string; name: string };

/** Where a file is kept: by its package and its name, whomever its address is for. */
function keyOf(address: string): Where | null {
  const { pathname, origin } = new URL(address, window.location.origin);
  const [, hash, name] = ENGINE_FILE.exec(pathname) ?? [];
  return hash ? { key: `${origin}/office/engine/${hash}/kept/${name}`, folder: `${origin}/office/engine/${hash}/`, hash, name } : null;
}

/**
 * The file at `address`, from what is kept of it here, else from the server. Asked past every copy (cache "reload", a
 * copy cut short or broken) it comes from the server and takes the kept one's place; asked only of copies
 * ("only-if-cached"), it comes from this one or the browser's, the server asked nothing.
 */
export async function readEngineFile(address: string, init: RequestInit = {}): Promise<Response> {
  const asked: RequestInit = { credentials: "same-origin", ...init };
  const where = keyOf(address);
  if (!where) return fetch(address, asked);
  const cache = typeof caches === "undefined" ? null : await caches.open(KEPT).catch(() => null);
  const kept = cache && init.cache !== "reload" ? await cache.match(where.key).catch(() => undefined) : undefined;
  if (kept && wholeOf(kept)) return kept;
  // One kept before its size was asked for may be cut short, which nothing here would find out: it is read anew, and goes.
  if (kept) await cache?.delete(where.key).catch(() => undefined);
  // Only a plain read shares one under way, or is shared: one past the copies, or only of them, asks the browser itself.
  const plain = init.cache === undefined && (init.method ?? "GET") === "GET";
  const going = plain ? underWay.get(where.key) : undefined;
  if (going) return joined(where, going, () => readEngineFile(address, { ...init, cache: "default" }));
  if (init.cache !== "only-if-cached") heardOf(where);
  if (!plain) return answered(cache, where, await fetch(address, asked));
  let settle: (spare: Response | null) => void = () => undefined;
  const sharing = new Promise<Response | null>((done) => (settle = done));
  underWay.set(where.key, sharing);
  const stop = () => {
    if (underWay.get(where.key) === sharing) underWay.delete(where.key);
  };
  try {
    const answer = answered(cache, where, await fetch(address, asked));
    const whole = wholeOf(answer);
    if (answer.status !== 200 || !answer.body || !whole || whole > SHARED_BYTES) return (stop(), answer);
    // The answer kept unread, for whoever asks while it comes; let go of once it came, or broke off.
    const spare: Response = new Response(watched(answer.body, () => (stop(), void spare.body?.cancel().catch(() => undefined))),
      { status: answer.status, statusText: answer.statusText, headers: answer.headers });
    const mine = spare.clone();
    settle(spare);
    return mine;
  } catch (error) {
    stop();
    throw error;
  } finally {
    // Not shared (it failed, or isn't one to share): whoever waited reads it themselves.
    settle(null);
  }
}

/** What a package draws with, not its screens' own code: the engines and the fonts, by which it is known (packageOf). */
const DRAWN_WITH = /(?:^|\/)vendor\//u;

/** A file's answer as it is to be read: noted as had, and kept apart where it is an engine or a font, but for the least. */
function answered(cache: Cache | null, where: Where, answer: Response): Response {
  if (answer.status !== 200) return answer;
  had(where);
  if (cache && wholeOf(answer) && DRAWN_WITH.test(where.name) && sizeOf(answer) > LEAST_BYTES && !keptByWorker()) void keep(cache, where, answer.clone());
  return answer;
}

/** Whether the page's worker is the one offline has, which keeps every engine's file it hands over. */
const keptByWorker = () => /\/(?:drive|office)\/sw\.js$/u.test(navigator.serviceWorker?.controller?.scriptURL ?? "");

/** Lets go of what is kept here that offline's worker keeps too, by the paths it keeps a package's files at (offlineKeeping.ts). */
export async function leaveToWorker(kept: ReadonlySet<string>): Promise<void> {
  if (typeof caches === "undefined" || !(await caches.has(KEPT))) return;
  const cache = await caches.open(KEPT);
  for (const { url } of await cache.keys()) if (kept.has(new URL(url).pathname.replace("/kept/", "/"))) await cache.delete(url);
}

/**
 * A file's reads under way, by where it is kept: one that asks for it meanwhile shares the answer as it comes. As a
 * document opens, its light view and its editor's engine read the same fonts at once, and the browser was asked for
 * each twice: Chrome had the second wait on the first's copy — which a private window, keeping it in memory alone, may
 * cut off —, and a browser that shares no read under way reads it twice.
 */
const underWay = new Map<string, Promise<Response | null>>();
/**
 * The most a shared answer has unpacked: the fonts (the largest, Noto Serif SC's bold, 12 MB), not an engine's
 * WebAssembly, which one reader asks for and whose copy kept for another would hold all of it meanwhile.
 */
const SHARED_BYTES = 16 << 20;

/** An answer of the one under way, as it comes; read anew where that one isn't to be shared or came whole already. */
async function joined(where: Where, going: Promise<Response | null>, anew: () => Promise<Response>): Promise<Response> {
  const spare = await going;
  return spare && underWay.get(where.key) === going ? spare.clone() : anew();
}

/** A body as it comes, `over` told once it came whole or broke off. */
function watched(body: ReadableStream<Uint8Array>, over: () => void): ReadableStream<Uint8Array> {
  const reader = body.getReader();
  return new ReadableStream<Uint8Array>({
    async pull(out) {
      try {
        const { done, value } = await reader.read();
        if (done) (over(), out.close());
        else out.enqueue(value);
      } catch (error) {
        over();
        out.error(error);
      }
    },
    cancel: (why) => (over(), reader.cancel(why)),
  });
}

/**
 * Keeps an answer as it comes, once it came as long as the file is whole (keptWhole.ts): what is kept here is never asked of
 * the server again, so one cut short stayed so however often the page was loaded. A new package's file kept, the old one's go.
 */
async function keep(cache: Cache, where: Where, answer: Response): Promise<void> {
  if (!await putWhole(cache, where.key, answer, { whole: wholeOf(answer), sent: sizeOf(answer) })) return;
  await letGoOfOthers(cache, where.folder, where.key).catch(() => undefined);
}

/** The package a kept file is of, whatever its version: the Hangul one, all of whose engines and fonts are rhwp's, or the other. */
const packageOf = (url: string) => /\/rhwp-[^/]*\//u.test(url) ? "hwp" : "office";

/** Lets go of what is kept of the same package as it was before: its address names nothing on the server any more. */
async function letGoOfOthers(cache: Cache, folder: string, key: string): Promise<void> {
  for (const { url } of await cache.keys()) if (!url.startsWith(folder) && packageOf(url) === packageOf(key)) await cache.delete(url);
}

/**
 * How an engine read from the server comes: the first time in this browser, again (what the browser had of it is
 * gone), or as the package it came in changed since (the server was updated). What is said while it comes says which.
 */
export type EngineComing = "first" | "again" | "changed";

/** The engines this browser had, each by its WebAssembly's name without its build, with the package it came in. */
const HAD = "leafen:engines-had";
let coming: EngineComing = "first";

/** How the engine this page last asked the server for comes (office-web coming.tsx). */
export const engineComing = (): EngineComing => coming;

/** The editors' engine a file is the WebAssembly of, by a name no build of it changes; null for another file, the light view's calculator among them. */
const engineOf = (name: string) => (/_bg\.wasm$/u.test(name) && !name.includes("/ironcalc-") ? name.replace(/^.*\//u, "").replace(/-[0-9a-f]{8,}(?=_bg\.wasm$)/u, "") : null);

function engines(): Record<string, string> {
  try {
    return (JSON.parse(window.localStorage.getItem(HAD) ?? "{}") ?? {}) as Record<string, string>;
  } catch {
    return {};
  }
}

/** Notes, as an engine is asked of the server, whether this browser had it before. */
function heardOf({ hash, name }: Where): void {
  const engine = engineOf(name);
  if (!engine) return;
  const before = engines()[engine];
  coming = !before ? "first" : before === hash ? "again" : "changed";
}

/** Notes an engine this browser has now. */
function had({ hash, name }: Where): void {
  const engine = engineOf(name);
  if (!engine) return;
  try {
    const now = engines();
    if (now[engine] !== hash) window.localStorage.setItem(HAD, JSON.stringify({ ...now, [engine]: hash }));
  } catch {
    // Said as the first time next time.
  }
}
