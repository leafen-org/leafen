// An office editor's save carried on by the worker of its page, the documents' (/sw.js) or the drive's offline one
// (leafen-drive/drive-web/public/sw.js), so that it reaches the drive when its page is left on the way. The browser cuts what a
// page left still had going but for a small request it keeps going (keepalive, 64 KB in all), and a sheet's, a deck's
// or a Hangul document's save is mostly larger (leafen-office/office-web/src/wopi.ts). A worker's own request goes on after the
// page, as long as the save takes. The save is the editor's named one (X-Leafen-Save), which the drive takes before
// the page's letting go of its lock (leafen-drive/drive/wopi/turns.go); any other request is left to the network.
const OFFICE_SAVE = /^\/office\/wopi\/files\/[^/]+\/contents$/;

// The saves carried now, by their names. The page kept each on the device too (leafen-office/office-web/src/leftSaves.ts): the
// next page to send one its page left asks first whether it is still on its way here, and is told once it is done.
const carried = new Map();

self.addEventListener("fetch", (event) => {
  const { request } = event;
  if (request.method !== "POST" || !request.headers.has("X-Leafen-Save")) return;
  const url = new URL(request.url);
  if (url.origin !== self.location.origin || !OFFICE_SAVE.test(url.pathname)) return;
  // The page's request ends with its page: the save goes as the worker's own, its body read at once.
  const sent = request.arrayBuffer().then((body) =>
    fetch(request.url, { method: "POST", headers: request.headers, body, credentials: "same-origin", cache: "no-store" }));
  const name = request.headers.get("X-Leafen-Save");
  const done = sent.then(() => undefined, () => undefined);
  carried.set(name, done);
  void done.then(() => carried.get(name) === done && carried.delete(name));
  event.respondWith(sent);
  event.waitUntil(done);
});

// A save asked of by its name: answered at once whether it is carried, and again once it is done.
self.addEventListener("message", (event) => {
  if (event.data?.type !== "leafen-office-save-carried" || !event.ports[0]) return;
  const [port] = event.ports;
  const done = carried.get(event.data.name);
  port.postMessage({ carried: Boolean(done) });
  if (done) event.waitUntil(done.then(() => port.postMessage({ done: true })));
});

// What an office page asks as it goes (leafen-office/office-web/src/lastWords.ts): letting go of the file's lock, and that a file made
// new be let go of as it was made. A page left while this worker is still busy with its files takes along what it asked
// for last, so it has the worker ask it too.
const LAST_WORDS = [/^\/office\/wopi\/files\/[^/]+$/, /^\/drive\/v3\/files\/[^/]+\/editor\/untouched$/];
self.addEventListener("message", (event) => {
  if (event.data?.type !== "leafen-office-last-words") return;
  const { url, headers, body } = event.data;
  const { origin, pathname } = new URL(url, self.location.origin);
  if (origin !== self.location.origin || !LAST_WORDS.some((one) => one.test(pathname))) return;
  event.waitUntil(fetch(url, { method: "POST", headers, body, credentials: "same-origin" }).catch(() => undefined));
});
