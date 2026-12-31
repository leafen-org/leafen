// What the pages of apps' endpoints left in this browser (endpoint_keeps.go),
// for the page around each (page.js) and for the worker that opens it with the
// line down (worker.js): both have this before their own. It is a database and
// a cache of its own, where nothing else of Leafen's is, by the endpoint's
// address: what an endpoint left is its own, and no other's page is handed it.
//
//   places: { opening, digest, opened, texts: { name: length }, unsent: { name: the version that left it }, files: { address: { size, tag } } }  by the endpoint's address
//   texts, files: a text and a Blob each, by [the endpoint's address, the name or the address]
//
// Plain words of the language here, as a television's browser may be years old.
const KEEPS = "leafen-endpoint-keeps";
/** The header a page to keep comes with, and an endpoint's standing is told in: its opening's name, "aside" for one shut that may open again, or "shut". */
const SAYS = "Leafen-Keeps";
/** Where an endpoint's standing is told, by what follows the endpoints' own prefix in its address. */
const ENDPOINTS = "/a/_platform/endpoints/", STANDS = "/a/_platform/keeps/stands/";
/** Where the worker finds what a short address leads to: under an address nothing answers at. */
const LEADS = "/a/_platform/keeps/leads";
/** Where an endpoint is marked that the server said last is shut for now, before its address: under one nothing answers at, too. */
const ASIDE = "/a/_platform/keeps/aside";

const answered = (request) => new Promise((done, failed) => {
  request.onsuccess = () => done(request.result);
  request.onerror = () => failed(request.error);
});

let database;
const kept = () => {
  if (!database) {
    const opening = indexedDB.open(KEEPS, 1);
    opening.onupgradeneeded = () => ["places", "texts", "files"].forEach((name) => opening.result.createObjectStore(name));
    database = answered(opening).then((made) => {
      made.onversionchange = () => { made.close(); database = undefined; };
      made.onclose = () => { database = undefined; };
      return made;
    });
    database.catch(() => { database = undefined; });
  }
  return database;
};

/** Does something with what is kept in one transaction, all of it or nothing. */
const within = async (mode, work) => {
  const transaction = (await kept()).transaction(["places", "texts", "files"], mode);
  const over = new Promise((done, failed) => {
    transaction.oncomplete = done;
    transaction.onabort = () => failed(transaction.error);
  });
  const [came] = await Promise.all([work((name) => transaction.objectStore(name)), over]);
  return came;
};

/** Everything an endpoint left under a store, by its address. */
const allOf = (folder) => IDBKeyRange.bound([folder], [folder, []]);

const hasCaches = typeof caches !== "undefined";
const pagesUnder = async (cache, folder) => (await cache.keys()).filter((one) => new URL(one.url).pathname.startsWith(folder));

/** Marks an endpoint shut for now, or open again, so that nothing of it opens with the line down either till the server says it may. */
const putsAside = async (folder, now) => {
  if (!hasCaches || !now && !await caches.has(KEEPS)) return;
  const cache = await caches.open(KEEPS);
  await (now ? cache.put(ASIDE + folder, new Response("")) : cache.delete(ASIDE + folder));
};

/** Lets go of all an endpoint left: its place, texts and files, its pages, and the short addresses that led to it. */
const letGo = async (folder) => {
  await within("readwrite", async (store) => {
    store("places").delete(folder);
    store("texts").delete(allOf(folder));
    store("files").delete(allOf(folder));
  }).catch(() => undefined);
  if (!hasCaches || !await caches.has(KEEPS)) return;
  const cache = await caches.open(KEEPS);
  for (const page of await pagesUnder(cache, folder)) await cache.delete(page);
  await cache.delete(ASIDE + folder);
  for (const lead of await pagesUnder(cache, LEADS)) {
    const to = await cache.match(lead);
    if (to && await to.text() === folder) await cache.delete(lead);
  }
};

/** How long the server is waited for. */
const WAITS_MS = 5000;
const past = () => new Promise((none) => setTimeout(none, WAITS_MS, null));

/** How the endpoint stands to what an opening of it left here (`was`): its opening's name, "aside", "shut", or "" where Leafen didn't say. */
const standing = async (folder, was) => {
  const asked = fetch(`${STANDS + folder.slice(ENDPOINTS.length)}?was=${encodeURIComponent(was || "")}`, { credentials: "omit", cache: "no-store", redirect: "error" });
  const told = await Promise.race([asked.catch(() => null), past()]);
  return told && told.headers.get(SAYS) || "";
};
