// The app opens without the server: installing keeps this build's shell and
// what it starts with (sw-precache.json "bootAssets", the shell only with all
// of them), and once the app has drawn the page asks for the rest of its
// modules ("assets"), kept while the person works. Hashed build files never
// change, so a kept one answers and others are kept as they come. A new build
// is a new worker, which keeps all its files before it takes over, and drops
// the build before once every open window runs the new one.
const BUILD_GENERATION = /*__LEAFEN_SW_BUILD_GENERATION__*/ "dev";
const SHELL = "/";
const CACHE_PREFIX = "leafen-v2-";
const BUILD_CACHE = `${CACHE_PREFIX}build-${BUILD_GENERATION}`;
const FONT_CACHE = `${CACHE_PREFIX}fonts`;
const COVER_CACHE = `${CACHE_PREFIX}covers`;
const PRECACHE_LIST = "/sw-precache.json";
// A build's list, kept in its own cache once every file on it is kept there,
// at an address no page asks the server for: the page reads it there to know
// its code is on this device (lib/keptBuild.ts).
const KEPT_LIST = `${PRECACHE_LIST}?kept`;
const WARM_OFFLINE_MESSAGE = "leafen:warm-offline-assets";
const TAKE_OVER_MESSAGE = "leafen:take-over";
const START_SETTLED_MESSAGE = "leafen:start-settled";
// How long keeping waits for a window to say its start has settled: a page
// settles within ten seconds (lib/startSettled.ts).
const START_WAIT_MS = 10_000;
// Files fetched at once while keeping the rest: enough to finish in seconds
// on a near server, few enough to leave the page's own requests room.
const WARM_AT_ONCE = 4;
// Copies between caches here take no connection.
const COPY_AT_ONCE = 8;
const OWNED_FONT_PATH_PREFIX = "/fonts/leafen/";
// The gallery's covers, at versioned addresses pages keep (lib/covers.ts).
const GALLERY_COVER_PATH_PREFIX = "/covers/";
// Pictures the app gives as icons, at versioned addresses too (a new task database's).
const OWNED_ICON_PATH_PREFIX = "/icons/v1/";
const SILENT_SERVER_WAIT_MS = 4000;
// How long files being kept may all hear nothing before they give up
// (keeping): a connection that stopped without failing ends no fetch itself.
const SILENT_KEEPING_MS = 30_000;
const ownedFetches = new Map();
let warming = null;
let warmedAll = false;
// The open windows that said which build they run (by the entry module they
// started from) and whether it is this one.
const windowsOnThisBuild = new Map();

// Addresses whose pages are not this app's: a git client's, the frames apps
// and uploaded HTML run in, an app's endpoints, the sign-in a connecting
// agent is sent to, and the discovery documents. A failure there is theirs to
// show, where the shell read as Leafen's sign-in or "page not found". Each
// folder's own address, without its last slash, is the server's too, which
// answers 404 where nothing there takes a path: the same list as its
// serverOnlyFolders (internal/app/web_app_route.go;
// scripts/check-web-app-boundaries.mjs keeps the two one).
const SERVER_PAGE_PREFIXES = ["/git/", "/apps-frame/", "/html-frame/", "/held/", "/app-endpoints/", "/oauth/", "/.well-known/"];

// The paths of the services beside the documents — the messenger's, the
// drive's — are their own, with or without their last slash: slow, failing or
// offline, they never show this app's shell (internal/app/service_routes.go;
// scripts/check-web-app-boundaries.mjs keeps this list the server's).
const SERVICE_PATHS = ["/chat/", "/messenger/", "/drive/", "/office/", "/upload/drive/", "/batch/drive/", "/mail/", "/calendar/", "/contacts/", "/crm/", "/a/"];

// The two that open without the server, where the person turned offline on:
// the drive's worker (leafen-drive/drive-web/public/sw.js) answers them from
// their last slash on, and without it their address reaches this one alone.
// It is sent on from here as the server sends it, whether it answers or not;
// the browser said there was no connection though the files were kept.
const KEPT_PLACES = ["/drive", "/office"];
// What is kept of their screens, by that worker's name for it.
const DRIVE_SCREENS = "leafen-drive-offline-screens";
// Where it reads that the server was waited for here already.
const DRIVE_WAITED = "/drive/offline/v1/waited";

// Where a tab opened ahead of its address waits at the server for its page's
// word of it (shared-web/src/tabAhead.ts).
const OPENED_TABS = "/api/leafen/v1/opened-tabs/";

function serverPage(pathname) {
  return [...SERVER_PAGE_PREFIXES, ...SERVICE_PATHS].some((prefix) => pathname.startsWith(prefix) || pathname === prefix.slice(0, -1));
}

function earlierBuild(key) {
  return key.startsWith(CACHE_PREFIX) && key !== BUILD_CACHE && key !== FONT_CACHE && key !== COVER_CACHE;
}

// A page's module and font requests carry an Origin, the kept copies' don't;
// copies from a server whose build files varied by it match regardless.
const KEPT = { ignoreVary: true };

// Files that never change at their address, the app's own fonts, the
// gallery's covers and its own icon pictures, are kept apart from any build
// as they are first shown, and answer from here after, offline too.
async function readOwnedFile(request, cacheName) {
  const cached = await caches.match(request, KEPT);
  if (cached) return cached;

  let pending = ownedFetches.get(request.url);
  if (!pending) {
    pending = fetch(request).then(async (response) => {
      if (response.ok) {
        const cache = await caches.open(cacheName);
        await cache.put(request, response.clone());
      }
      return response;
    }).finally(() => ownedFetches.delete(request.url));
    ownedFetches.set(request.url, pending);
  }
  return (await pending).clone();
}

// The server first; without it (failing, or silent for a few seconds, as on a
// network that stopped without failing), what is kept here, which then says
// what it can't read. With nothing kept, the server's answer in its time. What
// is kept of a silent server may wait as long again: `still` says whether it
// is silent even then.
function serverOrKept(request, kept, answered = (response) => response) {
  let heard = false;
  const answer = fetch(request).finally(() => { heard = true; }).then(answered, async () => (await kept()) ?? Response.error());
  const wait = () => new Promise((resolve) => { setTimeout(resolve, SILENT_SERVER_WAIT_MS); });
  const silent = wait().then(async () => (await kept(() => wait().then(() => !heard))) ?? answer);
  return Promise.race([answer, silent]);
}

// What opens an address of this app without the server: its shell. "/" alone
// opens the drive instead where that is kept here and this app's modules
// aren't all: this worker is also there for whoever turned the drive's offline
// on and opens no pages (shared-web/src/offlineKept.ts register), and the
// shell alone waited on that screen's module, which couldn't come. That is
// another place than the one asked for, so a server that is only slow is
// waited for twice as long; the drive's worker, told of it, doesn't wait for
// it again, and opens no later on a network that stopped.
async function shellFor(pathname, still) {
  if (pathname === "/" && !warmedAll && !(await keptList()) && await caches.match("/drive/", { ...KEPT, cacheName: DRIVE_SCREENS })) {
    if (still) {
      if (!(await still())) return null;
      await (await caches.open(DRIVE_SCREENS)).put(DRIVE_WAITED, new Response(String(Date.now()))).catch(() => {});
    }
    return Response.redirect("/drive/");
  }
  return caches.match(SHELL, { ...KEPT, cacheName: BUILD_CACHE });
}

// Without the server that tab stays empty, as the server leaves one it doesn't
// know (internal/pressedtabs), and its page sends it on or closes it itself:
// a page has no hold on the browser's page for a failure, nor on a proxy's,
// which are of no opener's (Cross-Origin-Opener-Policy), and a file just made
// on this device stayed behind "no internet" there.
async function openedTab(request) {
  const answer = await fetch(request).catch(() => null);
  return answer && answer.status < 502 ? answer : new Response(null, { status: 204 });
}

// Files kept together, given up together once none of them has heard
// anything, no answer and no more of a body, for SILENT_KEEPING_MS: a slow
// link keeps them going, a silent one ends them. A request held by a proxy or
// a network gone quiet never ended, and an install waiting on it held every
// later job of the registration (the page's look for a new build, its
// registering again) for nine minutes and more (2026-12-09, 2026-12-10).
// Given up, the install fails and the page registers again
// (lib/serviceWorker.ts); a warm-up goes on when the page asks again. `end`
// gives up what is still going.
function keeping() {
  const stop = new AbortController();
  let timer = 0;
  const heard = () => {
    clearTimeout(timer);
    timer = setTimeout(() => stop.abort(), SILENT_KEEPING_MS);
  };
  heard();
  return {
    // A file whole, read as it comes; one that isn't there as it answered,
    // or one that came cut short (cutShort) again past the browser's cache.
    async fetch(path, init, size) {
      const response = await fetch(path, { ...init, signal: stop.signal });
      heard();
      if (!response.ok || !response.body) return response;
      const parts = [];
      const reader = response.body.getReader();
      for (let part = await reader.read(); !part.done; part = await reader.read()) {
        parts.push(part.value);
        heard();
      }
      const body = new Blob(parts);
      if (cutShort(body, size)) return init?.cache === "reload" ? new Response(null, { status: 502 }) : this.fetch(path, { ...init, cache: "reload" }, size);
      return new Response(body, { status: response.status, statusText: response.statusText, headers: response.headers });
    },
    end() {
      clearTimeout(timer);
      stop.abort();
    },
  };
}

// A build file shorter than its listed size is a copy the browser's cache
// kept cut short: a browser that ended while writing it answered with it, as
// whole, ever after, and the page failed on every load (2026-12-14). Kept
// here it would too; asked for past that cache, it is mended there as well.
function cutShort(body, size) {
  return typeof size === "number" && body.size < size;
}

// Files kept all or none, the shell last, as cache.addAll keeps them but
// given up when they go silent (keeping): the shell is kept only with what
// it starts with (keepShell). Each whole, by the list's sizes.
async function keepTogether(cache, paths, sizes) {
  const files = keeping();
  try {
    const responses = await Promise.all(paths.map((path) => files.fetch(path, undefined, sizes?.[path])));
    if (responses.some((response) => !response.ok)) throw new Error("A file to keep is unavailable.");
    await Promise.all(paths.map((path, at) => (path === SHELL ? null : cache.put(path, responses[at]))));
    if (paths.includes(SHELL)) await cache.put(SHELL, responses[paths.indexOf(SHELL)]);
  } finally {
    files.end();
  }
}

// The sizes every build list read here names, whichever build's: a hashed
// file never changes at its address.
const listedSizes = new Map();
async function readList(answer) {
  const list = await answer.json();
  for (const [path, size] of Object.entries(list.sizes ?? {})) listedSizes.set(path, size);
  return list;
}

// The list the server gives now, one read for all who ask while it comes.
let listComing = null;
function servedList() {
  if (!listComing) {
    const files = keeping();
    listComing = files.fetch(PRECACHE_LIST, { cache: "no-store" }).then((response) => {
      if (!response.ok) throw new Error("The offline file list is unavailable.");
      return readList(response);
    }).finally(() => { files.end(); listComing = null; });
  }
  return listComing;
}

// This build's list, or null for a build made without one (it keeps the shell only).
let buildList = null;
async function precacheList() {
  if (BUILD_GENERATION === "dev") return null;
  if (buildList) return buildList;
  const list = await servedList();
  // A newer build went up meanwhile: its own worker keeps its files.
  if (list.version !== BUILD_GENERATION) throw new Error("The offline file list belongs to another build.");
  buildList = list;
  return list;
}

// This build's list as kept here once all its files are (KEPT_LIST), or null.
let listKept = null;
function keptList() {
  listKept ??= caches.match(KEPT_LIST, { cacheName: BUILD_CACHE }).then((list) => (list ? readList(list) : null)).catch(() => null);
  return listKept;
}

// A build file's size, by this build's list or the one the server gives now,
// read once: the first page after an update starts under this worker, and each
// of its changed files read that list again, 85 reads beside one start
// (2026-12-16). After a list that doesn't name the file, files are kept
// unmeasured: the next build's worker measures what it copies.
let sizesListed = BUILD_GENERATION !== "dev";
async function listedSize(path) {
  await keptList();
  if (!listedSizes.has(path) && sizesListed) sizesListed = await servedList().then(() => listedSizes.has(path), () => true);
  return listedSizes.get(path);
}

// Every module of this build, so that any screen opens without the server:
// what is kept is skipped, the rest comes a few at a time at low priority.
// Without the server (or a file gone) it stops until the page asks again;
// once all is kept, asking costs nothing.
async function warmOfflineAssets() {
  warmedAll ||= Boolean(await keptList());
  if (warmedAll) return;
  const list = await precacheList().catch(() => null);
  if (list) await keepAllAssets(list);
}

async function keepAllAssets(list) {
  const cache = await caches.open(BUILD_CACHE);
  // By path and query: the page's icons are kept at addresses marked with their pictures.
  const kept = new Set((await cache.keys()).map((request) => { const url = new URL(request.url); return url.pathname + url.search; }));
  const waiting = startFirst(list, await copyKept(cache, list.assets.filter((path) => !kept.has(path)), list.sizes));
  let stopped = false;
  const files = keeping();
  const keepNext = async () => {
    for (let path = waiting.shift(); path !== undefined && !stopped; path = waiting.shift()) {
      // A page that asked for it meanwhile had it kept where its worker keeps what it fetches.
      if ((await copyKept(cache, [path], list.sizes)).length === 0) continue;
      const response = await fetchOnceStarted(files, path, { priority: "low" }, list.sizes?.[path]).catch(() => null);
      if (!response?.ok) {
        stopped = true;
        return;
      }
      await cache.put(path, response).catch(() => { stopped = true; });
    }
  };
  await Promise.all(Array.from({ length: WARM_AT_ONCE }, keepNext)).finally(files.end);
  if (stopped) return;
  warmedAll = true;
  await cache.put(KEPT_LIST, new Response(JSON.stringify(list), { headers: { "Content-Type": "application/json" } })).catch(() => {});
}

// The code a page draws with past what it starts with (the list's
// startAssets) comes first, then the rest in the list's order: a tab opened
// while a new build's files were kept found the reading view, which came near
// the end, not yet kept, and fetched it over the link the worker was using.
function startFirst(list, paths) {
  const start = new Set(list.startAssets ?? []);
  return [...paths.filter((path) => start.has(path)), ...paths.filter((path) => !start.has(path))];
}

// A hashed build file a cache here holds, the build before's or this build's
// own as the worker before kept it for a page of this build, is the same
// file: copied, not fetched again. The rest, a copy cut short (keepCopy) too,
// is given back to be fetched.
async function copyKept(cache, paths, sizes) {
  const rest = [];
  const copyNext = async () => {
    for (let path = paths.shift(); path !== undefined; path = paths.shift()) {
      const copy = path.startsWith("/assets/") ? await caches.match(path, KEPT) : undefined;
      if (!copy || !(await keepCopy(cache, path, copy, sizes?.[path]).catch(() => false))) rest.push(path);
    }
  };
  await Promise.all(Array.from({ length: COPY_AT_ONCE }, copyNext));
  return rest;
}

// What this worker fetches waits for the start of every open window, each
// asked once, so the files a page draws with come first: beside a new build's
// first tab, its page showed seconds later on a NAS (2026-11-18). A window
// answers once its start has settled (lib/serviceWorker.ts); one that doesn't
// is waited for START_WAIT_MS at most.
const startsSettled = new Map();

async function windowsStarted() {
  const windows = await self.clients.matchAll({ type: "window", includeUncontrolled: true });
  await Promise.all(windows.map((client) => {
    let settled = startsSettled.get(client.id);
    if (!settled) {
      settled = new Promise((resolve) => {
        const answer = new MessageChannel();
        const timer = setTimeout(resolve, START_WAIT_MS);
        answer.port1.onmessage = () => {
          clearTimeout(timer);
          resolve();
        };
        client.postMessage({ type: START_SETTLED_MESSAGE }, [answer.port2]);
      });
      startsSettled.set(client.id, settled);
    }
    return settled;
  }));
}

async function fetchOnceStarted(files, path, init, size) {
  await windowsStarted();
  return files.fetch(path, init, size);
}

// A kept copy into a cache, whole (cutShort): false where it is cut short.
async function keepCopy(cache, path, copy, size) {
  const body = typeof size === "number" ? await copy.blob() : null;
  if (body && cutShort(body, size)) return false;
  await cache.put(path, body ? new Response(body, { status: copy.status, statusText: copy.statusText, headers: copy.headers }) : copy);
  return true;
}

// What a build starts with: the hashed files a cache here holds copied, the
// rest fetched together with the shell and root files, so the shell is kept
// only with all of them (keepShell).
async function keepBootAssets(cache, list) {
  const paths = list ? list.bootAssets : [SHELL];
  const hashed = paths.filter((path) => path.startsWith("/assets/"));
  const missing = await copyKept(cache, hashed, list?.sizes);
  await windowsStarted();
  await keepTogether(cache, [...missing, ...paths.filter((path) => !path.startsWith("/assets/"))], list?.sizes);
}

// The build before stays while this one doesn't keep all its files or a
// window still runs that build, so a screen it opened before opens without
// the server (2026-11-11: gone at once, they left only what this one starts
// with). A window says which build it runs when it asks for the warm-up.
async function dropEarlierBuilds() {
  if (!warmedAll || !inCharge()) return;
  const windows = await self.clients.matchAll({ type: "window" });
  if (windows.some((client) => windowsOnThisBuild.get(client.id) !== true)) return;
  const keys = await caches.keys();
  if (!inCharge()) return;
  await Promise.all(keys.filter(earlierBuild).map((key) => caches.delete(key)));
}

// Only the worker in charge lets other builds go, and none while a newer one
// is on its way: one being replaced let the new build's files go while the new
// worker kept them, which took over without its shell, and a reload without
// the server showed the browser's error page (2026-11-11).
function inCharge() {
  const { active, installing, waiting } = self.registration;
  return !installing && !waiting && (!self.serviceWorker || active === self.serviceWorker);
}

// This build's shell is kept before it takes over, kept again if it went,
// while the server still gives this build.
async function keepShell() {
  if (await caches.match(SHELL, { ...KEPT, cacheName: BUILD_CACHE })) return;
  warmedAll = false;
  const list = await precacheList().catch(() => undefined);
  if (list === undefined) return;
  await keepTogether(await caches.open(BUILD_CACHE), list ? list.bootAssets : [SHELL], list?.sizes).catch(() => {});
}

self.addEventListener("install", (event) => {
  event.waitUntil((async () => {
    const list = await precacheList();
    // The open windows' starts first, then what they fetched is copied.
    await windowsStarted();
    const cache = await caches.open(BUILD_CACHE);
    await keepBootAssets(cache, list);
    // Over an earlier build, all of this one's files are kept before it
    // takes over, as far as the server gives them; a first visit keeps the
    // rest once its page has drawn.
    if (list && (await caches.keys()).some(earlierBuild)) await keepAllAssets(list);
  })());
  self.skipWaiting();
});

self.addEventListener("activate", (event) => {
  event.waitUntil((async () => {
    // Builds before the last one go; the last one goes once nothing needs it.
    const earlier = (await caches.keys()).filter(earlierBuild);
    await Promise.all(earlier.slice(0, -1).map((key) => caches.delete(key)));
    await keepShell();
    await self.clients.claim();
  })());
});

// Unlocked local-lock keys waiting out a reload, in memory only, by tab
// (lib/localLockHold.ts). They go when this worker stops.
const MAX_HELD_LOCK_KEYS = 32;
const heldLockKeys = new Map();

self.addEventListener("message", (event) => {
  const type = event.data && event.data.type;
  if (type === "leafen-local-lock-hold") {
    heldLockKeys.delete(event.data.key);
    heldLockKeys.set(event.data.key, event.data.snapshot);
    if (heldLockKeys.size > MAX_HELD_LOCK_KEYS) heldLockKeys.delete(heldLockKeys.keys().next().value);
    return;
  }
  if (type === "leafen-local-lock-read") return void event.ports[0]?.postMessage(heldLockKeys.get(event.data.key) ?? null);
  if (type === "leafen-local-lock-drop") {
    for (const key of [...heldLockKeys.keys()]) if (key.startsWith(event.data.prefix)) heldLockKeys.delete(key);
    return;
  }
  if (type === "leafen-local-lock-keep") return;
  // A tab asks a waiting worker again once the one in charge runs, which the
  // browser then stops at its first quiet moment (lib/workerTakeOver.ts).
  if (type === TAKE_OVER_MESSAGE) return void self.skipWaiting();
  if (type !== WARM_OFFLINE_MESSAGE) return;
  const told = keptList().then((list) => list ?? precacheList()).catch(() => null).then((list) => {
    if (event.source?.id) windowsOnThisBuild.set(event.source.id, Boolean(list?.assets.includes(event.data.entry)));
  });
  warming ??= warmOfflineAssets().finally(() => { warming = null; });
  event.waitUntil(Promise.all([told, warming]).then(dropEarlierBuilds));
});

self.addEventListener("fetch", (event) => {
  const requestUrl = new URL(event.request.url);
  if (event.request.method !== "GET" || requestUrl.origin !== self.location.origin) return;
  if (event.request.mode === "navigate" && requestUrl.pathname.startsWith(OPENED_TABS)) return void event.respondWith(openedTab(event.request));
  if (requestUrl.pathname.startsWith("/api/")) return;
  if (event.request.mode === "navigate" && KEPT_PLACES.includes(requestUrl.pathname)) {
    return void event.respondWith(Response.redirect(`${requestUrl.pathname}/${requestUrl.search}`));
  }
  // Pages the server makes itself are never the app's shell, failing or
  // offline: their own answer, a failure too, or the browser's.
  if (serverPage(requestUrl.pathname)) return;
  if (requestUrl.pathname.startsWith(OWNED_FONT_PATH_PREFIX)) return void event.respondWith(readOwnedFile(event.request, FONT_CACHE));
  if (requestUrl.pathname.startsWith(GALLERY_COVER_PATH_PREFIX) || requestUrl.pathname.startsWith(OWNED_ICON_PATH_PREFIX)) {
    return void event.respondWith(readOwnedFile(event.request, COVER_CACHE));
  }
  if (event.request.mode === "navigate") {
    const shell = (still) => shellFor(requestUrl.pathname, still);
    // A server bringing its data up to date says so (X-Leafen-Updating): its
    // page shows, and opens the app once the update is done.
    return void event.respondWith(serverOrKept(event.request, shell,
      async (response) => (response.status >= 500 && !response.headers.has("x-leafen-updating") ? (await shell()) ?? response : response)));
  }
  if (requestUrl.pathname.startsWith("/assets/")) return void event.respondWith(answerBuildFile(event));
  // Root files that keep their names (icons, the pre-paint script): the
  // server first, the kept copy without it, a proxy before it answering that
  // it can't be reached too.
  const kept = () => caches.match(event.request, KEPT);
  event.respondWith(serverOrKept(event.request, kept, async (response) => (response.status >= 502 ? (await kept()) ?? response : response)));
});

// A build file: the copy kept here, else the server's, kept when whole
// (cutShort). A page asking past every cache for a file that failed in it
// (lib/failedAppFiles.ts) gets the server's, kept in place of every copy here.
async function answerBuildFile(event) {
  const { request } = event;
  const anew = request.cache === "reload" || request.cache === "no-cache" || request.cache === "no-store";
  const cached = anew ? undefined : await caches.match(request, KEPT);
  if (cached) return cached;
  const response = await fetch(request);
  if (response.ok) event.waitUntil(keepAnswered(request.url, response.clone(), anew).catch(() => {}));
  return response;
}

async function keepAnswered(address, response, anew) {
  const size = await listedSize(new URL(address).pathname);
  let answer = response, body = await response.blob();
  if (cutShort(body, size) && !anew) {
    answer = await fetch(address, { cache: "reload", credentials: "same-origin" });
    body = answer.ok ? await answer.blob() : new Blob();
  }
  if (!answer.ok || cutShort(body, size)) return;
  const others = anew ? (await caches.keys()).filter((key) => key.startsWith(CACHE_PREFIX) && key !== BUILD_CACHE) : [];
  await Promise.all(others.map(async (key) => (await caches.open(key)).delete(address, KEPT)));
  await (await caches.open(BUILD_CACHE)).put(address, new Response(body, { status: answer.status, statusText: answer.statusText, headers: answer.headers }));
}

// The notices the server's pushes bring, and where clicking one leads.
importScripts("/sw-notices.js");

// An office editor's save carried on past its page (the office's pages are this worker's where the drive's isn't).
importScripts("/sw-saves.js");
