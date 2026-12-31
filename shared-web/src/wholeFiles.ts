// Files that never change at their addresses, kept whole in a browser: an
// app's build files (appFiles.ts) and the files of an editors' package
// (packageFiles.ts). A browser that ends while it is writing a file into its
// cache can keep the part it had and answer with it as the whole file ever
// after, and what never changes at its address it never asks for again. A
// copy cut short is known by its size: the server lists, beside the files,
// the sizes they have whole, and one that came shorter is fetched anew past
// every cache, which mends the browser's copy for every load after.
//
// What a page read is told by the browser as it reads it, with its size —
// but not in every browser: Safari says 0 for a file it had kept (Safari 27,
// 2026-12-16). Such a file is read out of the browser's cache, the server
// asked nothing, and measured so.

/** A folder of files that never change at their addresses, and where their sizes are listed. */
export type WholeFolder = {
  /** The folder's path, ending in a slash: "/messenger/assets/". */
  folder: string;
  /** The address of the list naming each file's size by its path, under "sizes"; or those sizes. */
  list: string | Record<string, number>;
  /** The list never changes at its address either, as a package's doesn't: the browser keeps it too. */
  listStays?: boolean;
};

/** A file that came shorter than it is, and the size it has whole. */
export type CutFile = { address: string; size: number };

/** Whether the browser keeps what a frame with no origin reads, where the page has it too: Chrome keeps none of it, its page aside. */
export const FRAMES_KEPT = typeof navigator !== "undefined" && !/Chrom(e|ium)\//u.test(navigator.userAgent);

/** How long nothing may come of a file fetched anew. */
const STALLED_MS = 30_000;

const folders = new Map<string, WholeFolder>();
// The files this page read, by address, with the bytes each came with: 0 where the browser doesn't say.
const read = new Map<string, number>();
// Those of them the browser answered with a copy of its own, and whether a worker answered for any.
const fromCache = new Set<string>();
let throughWorker = false;
// Those whose answer broke off as it came: the browser keeps none of one, and says no size of it that tells.
const broken = new Set<string>();
let reads: PerformanceObserver | null = null;

/** Notes a file whose answer broke off as this page read it, on a line that comes and goes: as one cut short, it is fetched anew where something fails for it. */
export function brokeOff(address: string): void {
  broken.add(address);
}

function noteRead(entries: PerformanceEntryList) {
  for (const entry of entries as PerformanceResourceTiming[]) {
    if (!entry.name.startsWith(`${window.location.origin}/`)) continue;
    const address = entry.name.split("#")[0];
    const path = address.slice(window.location.origin.length);
    if (![...folders.keys()].some((folder) => path.startsWith(folder))) continue;
    read.set(address, entry.decodedBodySize);
    if (entry.workerStart > 0) throughWorker = true;
    else if (entry.transferSize === 0) fromCache.add(address);
  }
}

const readNow = () => {
  if (reads) noteRead(reads.takeRecords());
};

/** Notes, from here on and from what the page read already, the files of a folder it reads. */
export function watchFolder(where: WholeFolder): void {
  if (typeof window === "undefined" || folders.has(where.folder)) return;
  folders.set(where.folder, where);
  try {
    // One for each folder: each is told first what the page read before it.
    const observer = new PerformanceObserver((list) => noteRead(list.getEntries()));
    observer.observe({ type: "resource", buffered: true });
    readNow();
    reads?.disconnect();
    reads = observer;
  } catch {
    // A browser that can't say what it read: only files named as failing are fetched again.
  }
}

/** Notes the files a frame of the page's own read, which only the frame's window is told of. */
export function noteReadsIn(frame: Window): void {
  noteRead(frame.performance.getEntriesByType("resource"));
}

/** Whether the page read a file of a folder — one whose path `which` takes — from a copy kept on the device: the browser's, or — `worker` — an offline worker's. */
export function readKept(folder: string, { worker = false, which = () => true }: { worker?: boolean; which?: (path: string) => boolean } = {}): boolean {
  readNow();
  return [...(worker && throughWorker ? read.keys() : fromCache)].some((address) => {
    const path = new URL(address).pathname;
    return path.startsWith(folder) && which(path);
  });
}

/**
 * The bytes of a file as the browser has it kept, the server asked nothing;
 * null where it has none. A copy a module's or a style's own request left is
 * found only where the file is answered alike whatever Origin a request
 * carries (internal/webscreens AnswerEveryOrigin).
 */
export async function bytesKept(address: string): Promise<number | null> {
  const answer = await fetch(address, { cache: "only-if-cached", mode: "same-origin", credentials: "same-origin" }).catch(() => null);
  if (!answer?.ok) return null;
  // One that breaks off as it is read isn't whole.
  return answer.blob().then((bytes) => bytes.size, () => 0);
}

/** The sizes a folder's files have whole, by path; none where the list can't be had. */
async function sizesOf({ list, listStays }: WholeFolder): Promise<Record<string, unknown>> {
  if (typeof list !== "string") return list;
  const asked = async (cache: RequestCache) => {
    const answer = await fetch(list, { cache, credentials: "same-origin" });
    return answer.ok ? (((await answer.json()) as { sizes?: Record<string, unknown> }).sizes ?? {}) : {};
  };
  // A list the browser keeps can be cut short itself, and reads as none then.
  return listStays ? asked("default").catch(() => asked("reload")) : asked("no-store");
}

/**
 * The files of a folder this page read that came cut short: all of them, or
 * those whose path `which` takes. One the browser gave no size of is read
 * from its cache for it where `unsized` takes its path (all, unless said).
 * `unseen` names files the page doesn't hear of, as a frame in it with no
 * origin read them, in a browser that keeps those.
 */
export async function cutFiles(where: WholeFolder, { which = () => true, unsized = () => true, unseen = () => false }: {
  which?: (path: string) => boolean; unsized?: (path: string) => boolean; unseen?: (path: string) => boolean;
} = {}): Promise<CutFile[]> {
  readNow();
  const sizes = await sizesOf(where);
  const origin = window.location.origin;
  const paths = new Set([...read.keys(), ...broken].map((address) => new URL(address).pathname).filter((path) => path.startsWith(where.folder) && which(path)));
  if (FRAMES_KEPT) for (const path of Object.keys(sizes)) if (unseen(path)) paths.add(path);
  const cut = await Promise.all([...paths].map(async (path): Promise<CutFile | null> => {
    const size = sizes[path];
    if (typeof size !== "number") return null;
    const address = origin + path;
    const bytes = broken.has(address) ? 0 : read.get(address) || (unsized(path) || unseen(path) ? await bytesKept(address) : null);
    return bytes !== null && bytes < size ? { address, size } : null;
  }));
  return cut.filter((file) => file !== null);
}

const asking = new Map<string, Promise<boolean>>();

/**
 * Fetches a file anew past every cache, to its end — a page that left before
 * it would leave the browser without it — and says whether it came: whole,
 * where its size is known. `come` hears its bytes.
 */
export function fetchWhole(address: string, size = 0, come?: (bytes: number) => void): Promise<boolean> {
  let ask = asking.get(address);
  if (!ask) {
    const stop = new AbortController();
    let timer = 0;
    const wait = () => {
      window.clearTimeout(timer);
      timer = window.setTimeout(() => stop.abort(), STALLED_MS);
    };
    ask = (async () => {
      wait();
      const answer = await fetch(address, { cache: "reload", credentials: "same-origin", signal: stop.signal });
      if (!answer.ok) return false;
      let bytes = 0;
      const reader = answer.body?.getReader();
      for (let part = await reader?.read(); part && !part.done; part = await reader?.read()) {
        wait();
        bytes += part.value.byteLength;
        come?.(part.value.byteLength);
      }
      if (bytes < size) return false;
      if (size) read.set(address, bytes);
      broken.delete(address);
      return true;
    })().catch(() => false).finally(() => {
      window.clearTimeout(timer);
      asking.delete(address);
    });
    asking.set(address, ask);
  }
  return ask;
}

/** Hears how much of the files fetched anew has come, and how much there is. */
export type Coming = (come: number, there: number) => void;

/**
 * Fetches anew the files of a folder this browser kept cut short, of those
 * the page read — all, or those `which` takes — and those `unseen` names
 * (cutFiles). Resolves whether there was one, and all have come whole.
 */
export async function mendFolder(where: WholeFolder, { which, unseen, coming }: {
  which?: (path: string) => boolean; unseen?: (path: string) => boolean; coming?: Coming;
} = {}): Promise<boolean> {
  const cut = await cutFiles(where, { which, unseen }).catch(() => []);
  if (!cut.length) return false;
  const there = cut.reduce((all, { size }) => all + size, 0);
  let come = 0;
  const came = await Promise.all(cut.map(({ address, size }) => fetchWhole(address, size, (bytes) => coming?.((come += bytes), there))));
  return came.every(Boolean);
}

// A page that loads again by itself for a file cut short does it once in this
// time, and a service's first script (classic/app-files-again.js) keeps to
// the same key and time.
const RELOAD_KEY = "leafen:app-files-reload";
const RELOAD_ONCE_MS = 30_000;

// The key of this frame of the tab, by its place among them: the frames of
// one page share the tab's storage, and each loads again for itself.
function reloadKey(): string {
  let frame = "";
  for (let at: Window = window; at.parent !== at; at = at.parent) {
    let among = 0;
    while (among < at.parent.length && at.parent[among] !== at) among += 1;
    frame = `:${among}${frame}`;
  }
  return RELOAD_KEY + frame;
}

/** Loads the page again, unless it did for this a moment ago (`what`: for a package's files, apart from the build's); says whether it does. */
export function loadPageAgainOnce(what = ""): boolean {
  try {
    const key = reloadKey() + what;
    if (Date.now() - Number(window.sessionStorage.getItem(key) || 0) < RELOAD_ONCE_MS) return false;
    window.sessionStorage.setItem(key, String(Date.now()));
  } catch {
    return false;
  }
  window.location.reload();
  return true;
}
