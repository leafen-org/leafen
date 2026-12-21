// The drive and the office opened without the server, on a device where the
// person turned offline on (src/offline/): the drive's page registers this
// worker for both places, /drive/ and /office/, keeps the files and what
// opens them in this browser's caches, and this answers with what is kept
// where the server doesn't. With offline off no worker is here at all. The
// documents' own worker (/sw.js) leaves both places alone, and this one's
// caches are named apart from its.
//
// Files and what was changed in them without the server are at addresses the
// server never sees, the drive on this device (onDevice below):
//   GET    /drive/offline/v1/files/<id>    the file as it is here: its bytes, with X-Leafen-Over the version they
//                                          are of (or were changed over), X-Leafen-Changed "1" when changed here,
//                                          and X-Leafen-Facts, the drive's facts of it as JSON, URI-encoded
//   POST   /drive/offline/v1/files         keeps a file made here, with X-Leafen-Facts (name, mimeType, parents);
//                                          answered with its facts and the id it has on this device, local-…
//   PUT    /drive/offline/v1/files/<id>    keeps bytes changed here, made over the version X-Leafen-Over
//   DELETE /drive/offline/v1/changes/<id>  the change is in the drive: forgotten, or kept as version X-Leafen-Version;
//                                          one saved since the time X-Leafen-Saved stays, changed over that version,
//                                          and with X-Leafen-Owner, whose it is, it is never another person's
//   GET    /drive/offline/v1/changes       what was changed here and isn't in the drive yet
// What is changed here is its person's, who is the list's: two people of one browser who change the same file each
// have their own, neither read, written over nor let go of as the other's.
const FILES = "leafen-drive-offline-files";
const SCREENS = "leafen-drive-offline-screens";
const EDITORS = "leafen-drive-offline-editors";
const ANSWERS = "leafen-drive-offline-answers";
const DEVICE = "/drive/offline/v1/";
/** What is kept, and whose (shared-web/src/offlineKept.ts writes it). */
const LIST = `${DEVICE}list`;
const ANSWERS_MOST = 400;
const ANSWER_BYTES_MOST = 2 << 20;
/**
 * How long a server may say nothing before what is kept is shown, on a network that stopped without failing: a screen,
 * the same either way, soon; what it lists, which a busy server may take its time over, later.
 */
const SILENT_MS = 4000;
const SILENT_ANSWER_MS = 20_000;
const ANYWAY = { ignoreVary: true };
/** Whom an address is for that was given with no sign-in (internal/drive/v3/anonymous.go). */
const NO_SIGN_IN = "~anonymous";
/** The server's word for a sign-in that ended: it ran out, or was ended from another device. */
const ENDED = "LEAFEN_AUTH_SESSION_INVALID";

// Addresses under the two places that are the server's own, not their screens'.
const SERVERS = /^\/(?:drive\/(?:v\d+|upload|admin|labels|takeout|thumbnail|content|import|dav|activity|leafen|archive|assets|offline)|office\/(?:engine|wopi|assets))(?:\/|$)/;
const ASSET = /^\/(?:drive|office)\/assets\//;
// An editor's file: its package by its bytes, whom the address is for, signed, and its name.
const EDITOR_FILE = /^\/office\/engine\/([^/]+)\/[^/.]+\.[\w-]+\/(.+)$/;
// What screens read that is worth showing again: lists, files' facts, settings, labels, pictures. The admin console's
// answers, the organization's people among them, are never kept.
const ANSWERED = /^\/(?:drive\/(?:v3|labels|thumbnail|activity)\/|office\/engine\/(?:info|template\/))/;

self.addEventListener("install", () => self.skipWaiting());
self.addEventListener("activate", (event) => event.waitUntil(self.clients.claim()));

const read = (cache, key) => caches.match(key, { ...ANYWAY, cacheName: cache });
const list = async () => (await read(FILES, LIST))?.json().catch(() => null) ?? null;

/** A kept answer, marked as one, with the time it was the server's. */
function marked(response) {
  const headers = new Headers(response.headers);
  headers.set("X-Leafen-Kept", response.headers.get("X-Leafen-Kept-At") ?? "1");
  return new Response(response.body, { status: response.status, statusText: response.statusText, headers });
}

/** The server's answer, or where it fails or says nothing for a while, what is kept. */
async function serverOr(request, kept, { silence = SILENT_MS, answered = (response) => response } = {}) {
  const asked = fetch(request).then(answered);
  if (self.navigator.onLine === false) return asked.catch(async (error) => (await kept()) ?? Promise.reject(error));
  const silent = new Promise((resolve) => { setTimeout(resolve, silence); }).then(async () => (await kept()) ?? asked);
  return Promise.race([asked.catch(async (error) => (await kept()) ?? Promise.reject(error)), silent]);
}

/**
 * A file that never changes at its address: what is kept, else the server's, kept from then on. A page asking past
 * every cache for one (cache "reload" — a file that failed or came cut short, a browser having died while keeping it)
 * gets the server's, kept in place of the copy here, as the pages' worker does (web/public/sw.js answerBuildFile).
 */
async function keptFirst(request, cache, key) {
  const anew = request.cache === "reload" || request.cache === "no-cache" || request.cache === "no-store";
  const held = anew ? undefined : await read(cache, key);
  if (held) return held;
  const response = await fetch(request);
  if (response.ok && response.status === 200 && !response.redirected && (await list())) {
    await (await caches.open(cache)).put(key, response.clone()).catch(() => undefined);
    if (!(await list())) await caches.delete(cache);
  }
  return response;
}

/** Keeps an answer for when the server is away, the oldest going first. */
async function keepAnswer(request, response) {
  if (!response.ok || response.status !== 200 || Number(response.headers.get("Content-Length") ?? 0) > ANSWER_BYTES_MOST || !(await list())) return;
  const body = await response.arrayBuffer();
  if (body.byteLength > ANSWER_BYTES_MOST) return;
  const headers = new Headers({ "Content-Type": response.headers.get("Content-Type") ?? "application/json", "X-Leafen-Kept-At": new Date().toISOString() });
  const cache = await caches.open(ANSWERS);
  await cache.put(request.url, new Response(body, { headers }));
  // Turned off meanwhile: nothing stays.
  if (!(await list())) return void caches.delete(ANSWERS);
  const keys = await cache.keys();
  await Promise.all(keys.slice(0, Math.max(0, keys.length - ANSWERS_MOST)).map((key) => cache.delete(key)));
}

const HANGUL_FRAME = "/office/hangul-frame.js";

/**
 * The office's page opened without the server: by the rules the server gave it, and one more. The Hangul editor's frame
 * has no origin, so no worker answers it: one text of the office's own may start it, from the files the page hands over.
 */
async function officePage() {
  const page = await read(SCREENS, "/office/");
  const script = await read(SCREENS, HANGUL_FRAME);
  if (!page || !script) return page;
  const digest = new Uint8Array(await crypto.subtle.digest("SHA-256", await script.clone().arrayBuffer()));
  const rule = `script-src 'self' blob: 'sha256-${btoa(String.fromCharCode(...digest))}'`;
  const headers = new Headers(page.headers);
  headers.set("Content-Security-Policy", (headers.get("Content-Security-Policy") ?? "script-src 'self'").replace("script-src 'self'", rule));
  return new Response(page.body, { headers });
}

/**
 * Once the server says the sign-in ended, as an administrator ends a lost device's, the files kept here go, and what
 * the screens were told of them. The page leaves for the sign-in screen meanwhile, so it is done here. That offline is
 * on stays, and which files were asked for by name, for the same person to have them again once signed in; so does
 * what they changed here and the drive hasn't got.
 */
async function letGo(response) {
  const refusal = response.status === 401 ? await response.json().catch(() => null) : null;
  const held = refusal?.error?.code === ENDED ? await list() : null;
  if (!held) return;
  const cache = await caches.open(FILES);
  await cache.put(LIST, new Response(JSON.stringify({ ...held, files: [] }), { headers: { "Content-Type": "application/json" } }));
  const files = (await cache.keys()).filter((key) => new URL(key.url).pathname.startsWith(`${DEVICE}files/`));
  await Promise.all([...files.map((key) => cache.delete(key)), caches.delete(ANSWERS)]);
}

// ---- the files on this device ----

const fileKey = (id) => `${DEVICE}files/${encodeURIComponent(id)}`;
const changeKey = (id) => `${DEVICE}changes/${encodeURIComponent(id)}`;
const said = (status, body) => new Response(body === undefined ? null : JSON.stringify(body), { status, headers: { "Content-Type": "application/json", "X-Leafen-Device": "1" } });

/** Everyone's changes of a file waiting here: each one's place, whose it is, and when it was made. */
async function changesAt(cache, id) {
  const found = [];
  for (const key of await cache.keys(changeKey(id), { ...ANYWAY, ignoreSearch: true })) {
    const change = await cache.match(key, ANYWAY);
    if (change) found.push({ key, change, owner: change.headers.get("X-Leafen-Owner"), saved: change.headers.get("X-Leafen-Saved") });
  }
  return found;
}

/** A kept file, with what was changed in it here, or null. */
async function fileHere(id) {
  const held = await list();
  if (!held) return null;
  const cache = await caches.open(FILES);
  const mine = (await changesAt(cache, id)).find(({ owner }) => owner === held.owner)?.change ?? null;
  const bytes = mine ?? (await cache.match(fileKey(id), ANYWAY));
  if (!bytes) return null;
  const facts = held.files.find((file) => file.id === id)?.facts ?? JSON.parse(decodeURIComponent(bytes.headers.get("X-Leafen-Facts") ?? "%7B%7D"));
  return new Response(bytes.body, {
    headers: {
      "Content-Type": bytes.headers.get("Content-Type") ?? "application/octet-stream", "X-Leafen-Device": "1", "X-Leafen-Kept": "1",
      "X-Content-Type-Options": "nosniff", "Content-Disposition": "attachment", "Content-Security-Policy": "sandbox",
      "X-Leafen-Over": bytes.headers.get("X-Leafen-Over") ?? "", ...(mine ? { "X-Leafen-Changed": "1" } : {}), "X-Leafen-Facts": encodeURIComponent(JSON.stringify(facts)),
    },
  });
}

/** Keeps a person's change of a file: at the file's place, or at one of their own beside it where someone else's waits there. */
async function keepChange(cache, id, bytes, over, owner, facts) {
  const there = await changesAt(cache, id);
  const key = there.find((one) => one.owner === owner)?.key ?? (there.length ? `${changeKey(id)}?of=${encodeURIComponent(owner)}` : changeKey(id));
  await cache.put(key, new Response(bytes, {
    headers: {
      "Content-Type": facts.mimeType ?? "application/octet-stream", "X-Leafen-Over": over, "X-Leafen-Owner": owner,
      "X-Leafen-Facts": encodeURIComponent(JSON.stringify(facts)), "X-Leafen-Saved": new Date().toISOString(),
    },
  }));
}

/** What one person changed or made here and the drive doesn't have yet. */
async function changesOf(owner) {
  const cache = await caches.open(FILES);
  const changes = [];
  for (const key of await cache.keys()) {
    const { pathname } = new URL(key.url);
    if (!pathname.startsWith(`${DEVICE}changes/`)) continue;
    const change = await cache.match(key, ANYWAY);
    if (!change || change.headers.get("X-Leafen-Owner") !== owner) continue;
    changes.push({
      fileId: decodeURIComponent(pathname.slice(`${DEVICE}changes/`.length)), over: change.headers.get("X-Leafen-Over") ?? "",
      savedTime: change.headers.get("X-Leafen-Saved") ?? "", facts: JSON.parse(decodeURIComponent(change.headers.get("X-Leafen-Facts") ?? "%7B%7D")),
    });
  }
  return changes;
}
const changeOf = async (id, owner) => (await changesOf(owner)).find((change) => change.fileId === id);

async function onDevice(request, path) {
  const [what, name] = path.slice(DEVICE.length).split("/");
  const id = decodeURIComponent(name ?? "");
  const held = await list();
  const cache = await caches.open(FILES);
  if (what === "files" && id && request.method === "GET") return (await fileHere(id)) ?? said(404, {});
  if (what === "files" && !id && request.method === "POST") {
    if (!held) return said(404, {});
    const now = new Date().toISOString();
    const bytes = await request.arrayBuffer();
    const facts = {
      ...JSON.parse(decodeURIComponent(request.headers.get("X-Leafen-Facts") ?? "%7B%7D")), id: `local-${crypto.randomUUID()}`, size: String(bytes.byteLength),
      createdTime: now, modifiedTime: now, modifiedByMeTime: now, viewedByMeTime: now, ownedByMe: true, owners: [{ me: true }],
      capabilities: { canEdit: true, canDownload: true, canShare: false, canRename: false, canTrash: false, canCopy: false, canModifyContent: true, canReadRevisions: true },
    };
    await keepChange(cache, facts.id, bytes, "", held.owner, facts);
    return said(200, facts);
  }
  if (what === "files" && id && request.method === "PUT") {
    if (!held) return said(404, {});
    const facts = held.files.find((file) => file.id === id)?.facts ?? (await changeOf(id, held.owner))?.facts ?? {};
    const bytes = await request.arrayBuffer();
    await keepChange(cache, id, bytes, request.headers.get("X-Leafen-Over") ?? "", held.owner, facts);
    return said(204);
  }
  if (what === "changes" && !id && request.method === "GET") return said(200, { changes: held ? await changesOf(held.owner) : [] });
  if (what === "changes" && id && request.method === "DELETE") {
    const version = request.headers.get("X-Leafen-Version");
    const sent = request.headers.get("X-Leafen-Saved");
    // The person's who is named, whoever the list is by now. A page from before that names none: the one named by its time,
    // or the list's person's; with no list any more, as someone else signed in while it was sent, the only one.
    const named = request.headers.get("X-Leafen-Owner");
    const there = (await changesAt(cache, id)).filter(({ owner }) => !named || owner === named);
    const one = there.find(({ saved }) => sent && saved === sent) ?? (held && !named ? there.find(({ owner }) => owner === held.owner) : there.length === 1 ? there[0] : undefined);
    if (!one) return said(204);
    const { key, change } = one;
    if (sent && one.saved !== sent) {
      const headers = new Headers(change.headers);
      if (version) headers.set("X-Leafen-Over", version);
      await cache.put(key, new Response(change.body, { headers }));
      return said(409, {});
    }
    // Sent: what was changed is the drive's version now, kept as it is.
    if (version && one.owner === held?.owner && held.files.some((file) => file.id === id)) {
      const headers = new Headers(change.headers);
      headers.set("X-Leafen-Over", version);
      await cache.put(fileKey(id), new Response(change.body, { headers }));
    }
    await cache.delete(key, ANYWAY);
    return said(204);
  }
  return said(405, {});
}

/** The files kept, as a list the screens asked for: those in a folder it names, or all of them. */
async function listHere(url) {
  const held = await list();
  if (!held) return undefined;
  const asked = url.searchParams.get("q") ?? "";
  const parent = /'([^']+)' in parents/.exec(asked)?.[1];
  const types = [...asked.matchAll(/mimeType\s*=\s*'([^']+)'/g)].map((type) => type[1]);
  const files = /trashed\s*=\s*true|sharedWithMe|starred\s*=\s*true/.test(asked)
    ? []
    : [...(await changesOf(held.owner)).filter((change) => change.fileId.startsWith("local-")), ...held.files].map((file) => file.facts).filter((facts) => (!parent || facts.parents?.includes(parent)) && (!types.length || types.includes(facts.mimeType)));
  return marked(said(200, { kind: "drive#fileList", incompleteSearch: false, files }));
}

/** What the server is asked that a screen can be shown again: its answer kept, and here where it doesn't come. */
function answered(event, url) {
  const { request } = event;
  const one = /^\/drive\/v3\/files\/([^/]+)$/.exec(url.pathname)?.[1];
  const bytes = one !== undefined && url.searchParams.get("alt") === "media";
  const kept = async () => {
    if (bytes) return request.destination === "" ? ((await fileHere(decodeURIComponent(one))) ?? undefined) : undefined;
    const answer = await read(ANSWERS, request.url);
    if (answer) return marked(answer);
    if (one !== undefined) {
      const held = await list();
      const id = decodeURIComponent(one);
      const facts = held?.files.find((file) => file.id === id)?.facts ?? (held && (await changeOf(id, held.owner))?.facts);
      return facts ? marked(said(200, facts)) : undefined;
    }
    return url.pathname === "/drive/v3/files" ? listHere(url) : undefined;
  };
  const told = (response) => {
    if (response.status === 401) event.waitUntil(letGo(response.clone()).catch(() => undefined));
    if (!bytes) event.waitUntil(keepAnswer(request, response.clone()).catch(() => undefined));
    return response;
  };
  return serverOr(request, kept, { silence: SILENT_ANSWER_MS, answered: told });
}

self.addEventListener("fetch", (event) => {
  const { request } = event;
  const url = new URL(request.url);
  if (url.origin !== self.location.origin) return;
  const { pathname } = url;
  // What people put in files is only ever a page's own to read, never a page, a script or a picture itself.
  const readByPage = request.destination === "";
  // The Hangul editor is a page of its package, in a frame.
  const editor = request.method === "GET" && EDITOR_FILE.exec(pathname);
  if (editor) return void event.respondWith(keptFirst(request, EDITORS, `/office/engine/${editor[1]}/${editor[2]}`));
  if (request.mode === "navigate") {
    if (request.method !== "GET" || SERVERS.test(pathname)) return;
    const shell = /^\/(drive|office)(?:\/|$)/.exec(pathname)?.[1];
    if (shell) event.respondWith(serverOr(request, () => (shell === "office" ? officePage() : read(SCREENS, "/drive/"))));
    return;
  }
  if (pathname.startsWith(DEVICE)) return void event.respondWith(readByPage ? onDevice(request, pathname) : said(404, {}));
  if (request.method !== "GET") return;
  if (ASSET.test(pathname)) return void event.respondWith(keptFirst(request, SCREENS, pathname));
  if (pathname === "/office/read.js" || pathname === HANGUL_FRAME) return void event.respondWith(serverOr(request, () => read(SCREENS, pathname)));
  // Asked with no sign-in, by a link anyone may open: nothing kept here is theirs to be shown, and nothing they are
  // told is kept. The pictures such a page shows are at addresses that say so.
  if ((readByPage && !request.headers.has("Authorization")) || pathname.startsWith(`/drive/thumbnail/${NO_SIGN_IN}.`)) return;
  if (ANSWERED.test(pathname)) event.respondWith(answered(event, url));
});

// An office editor's save carried on past its page (the documents' worker's, which the office's pages here aren't).
importScripts("/sw-saves.js");
