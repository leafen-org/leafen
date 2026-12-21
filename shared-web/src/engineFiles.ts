// A file of an editors' package, read by a page of the server's own: for itself, or to hand to a frame with no origin
// (frameFiles.ts). Its address names the package as it is (internal/drive/engine.go), and the browser keeps what it
// reads there for good — but WebKit (Safari, the Mac app's window) keeps no answer larger than 10 MB, and an engine is
// several times that: it came again at every opening, and so did the fonts of some megabytes in the office's page.
// There the page keeps the large ones itself, in the browser's caches, by the package and the file's name; those of a
// package the server has no more go as one of the new one is kept.

const KEPT = "leafen-office-engines";
/** A smaller answer, as it is sent, is left to the browser. */
const LARGE_BYTES = 1 << 20;
/** How much an answer says it sends, or has unpacked; the server's first of a file it packs as it goes says neither, and counts as large. */
const sizeOf = ({ headers }: Response) => Number(headers.get("Content-Length") ?? headers.get("X-Leafen-Unpacked-Length") ?? Infinity);
/** An engine's file: its package by its bytes, whom the address is for, signed, and its name. */
const ENGINE_FILE = /^\/office\/engine\/([^/]+)\/[^/]+\/(.+)$/u;

/** Whether the browser leaves large answers to the page: WebKit, which reads nothing ahead by a link either. */
const leavesLargeOnes = () => typeof caches !== "undefined" && document.createElement("link").relList?.supports?.("prefetch") !== true;

/** Where a file is kept: by its package and its name, whomever its address is for. */
function keyOf(address: string): { key: string; folder: string } | null {
  const { pathname, origin } = new URL(address, window.location.origin);
  const [, hash, name] = ENGINE_FILE.exec(pathname) ?? [];
  return hash ? { key: `${origin}/office/engine/${hash}/kept/${name}`, folder: `${origin}/office/engine/${hash}/` } : null;
}

/**
 * The file at `address`, from what is kept of it here, else from the server. Asked past every copy (cache "reload", a
 * copy cut short or broken) it comes from the server and takes the kept one's place.
 */
export async function readEngineFile(address: string, init: RequestInit = {}): Promise<Response> {
  const asked: RequestInit = { credentials: "same-origin", ...init };
  const where = leavesLargeOnes() ? keyOf(address) : null;
  const cache = where && await caches.open(KEPT).catch(() => null);
  if (!where || !cache) return fetch(address, asked);
  const kept = init.cache === "reload" ? undefined : await cache.match(where.key).catch(() => undefined);
  if (kept) return kept;
  const answer = await fetch(address, asked);
  if (answer.status === 200 && sizeOf(answer) > LARGE_BYTES) {
    // Kept as it comes; one that breaks off isn't, and is read from the server next time.
    void cache.put(where.key, answer.clone()).then(() => letGoOfOthers(cache, where.folder, where.key)).catch(() => undefined);
  }
  return answer;
}

/** The package a kept file is of, whatever its version: the Hangul one, all of whose large files are rhwp's, or the other. */
const packageOf = (url: string) => /\/rhwp-[^/]*\//u.test(url) ? "hwp" : "office";

/** Lets go of what is kept of the same package as it was before: its address names nothing on the server any more. */
async function letGoOfOthers(cache: Cache, folder: string, key: string): Promise<void> {
  for (const { url } of await cache.keys()) if (!url.startsWith(folder) && packageOf(url) === packageOf(key)) await cache.delete(url);
}
