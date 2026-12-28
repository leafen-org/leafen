// Opens a page of an app's endpoint with the line down (endpoint_keeps.go),
// as the server sent it last. One is registered for the endpoint's own address
// and one for the short address the administrator gave it, and each sees the
// opening of a page there and nothing else of Leafen's. The server is always
// asked first: what it says of the endpoint holds, and the page kept is for
// when nothing comes, or only the word of something in front of it.
const scope = new URL(self.registration.scope).pathname;
const isShort = !scope.startsWith(ENDPOINTS);
/** How many of an endpoint's pages are kept. */
const MOST_PAGES = 5;

self.addEventListener("install", () => self.skipWaiting());
self.addEventListener("activate", (event) => event.waitUntil(self.clients.claim()));

const bare = (address) => address.split("#")[0];
const keepPage = async (address, answer) => {
  const cache = await caches.open(KEEPS);
  await cache.delete(address);
  await cache.put(address, answer);
  const pages = await pagesUnder(cache, scope);
  for (const old of pages.slice(0, Math.max(0, pages.length - MOST_PAGES))) await cache.delete(old);
};
const pageKept = async (address) => {
  if (!await caches.has(KEEPS)) return undefined;
  const cache = await caches.open(KEEPS);
  return await cache.match(address) || cache.match(address, { ignoreSearch: true });
};
const isPage = (answer) => answer.status === 200 && Boolean(answer.headers.get(SAYS));
const ends = async () => { await letGo(scope); await self.registration.unregister(); };

const opens = async (event) => {
  const address = bare(event.request.url), here = await pageKept(address).catch(() => undefined);
  const asked = fetch(event.request).then((answer) => {
    if (isPage(answer)) event.waitUntil(keepPage(address, answer.clone()).catch(() => undefined));
    return answer;
  });
  if (!here) return asked;
  const heard = asked.catch(() => null);
  event.waitUntil(heard);
  const answer = await Promise.race([heard, past()]);
  if (!answer) return here;
  // The app's page, or somewhere the server leads on to.
  if (answer.type === "opaqueredirect" || answer.ok) return answer;
  const stands = await standing(scope);
  if (stands === "shut") { await ends(); return answer; }
  return answer.status === 429 || answer.status >= 500 ? here : answer;
};

const leadsOn = async (event, rest) => {
  const cache = await caches.open(KEEPS), lead = await cache.match(LEADS + scope);
  const answer = await Promise.race([fetch(event.request).catch(() => null), past()]);
  if (answer && answer.type === "opaqueredirect") return answer;
  // The name leads nowhere any more: it is Leafen's again, or no one's.
  if (answer && answer.status < 500) { await cache.delete(LEADS + scope); await self.registration.unregister(); return answer; }
  return lead ? Response.redirect(await lead.text() + rest, 302) : answer || Response.error();
};

self.addEventListener("fetch", (event) => {
  if (event.request.mode !== "navigate" || event.request.method !== "GET") return;
  const { pathname, search } = new URL(event.request.url);
  if (!isShort) event.respondWith(opens(event));
  // A scope is where an address begins: /tv is /tvs' too.
  else if (pathname === scope || pathname.startsWith(`${scope}/`)) event.respondWith(leadsOn(event, pathname.slice(scope.length + 1) + search));
});

// The page says it is open: the first time it was, this wasn't there to see it come.
self.addEventListener("message", (event) => {
  const { keeps, stamp } = event.data || {}, from = event.source && event.source.url;
  if (typeof keeps !== "string" || typeof from !== "string" || bare(from) !== keeps) return;
  const { origin, pathname } = new URL(keeps), folder = (/^\/a\/_platform\/endpoints\/[^/]+\/[^/]+\//.exec(pathname) || [])[0];
  if (origin !== self.location.origin || !folder) return;
  event.waitUntil((async () => {
    if (isShort) { await (await caches.open(KEEPS)).put(LEADS + scope, new Response(folder)); return; }
    const here = await pageKept(keeps);
    if (here && here.headers.get(`${SAYS}-Stamp`) === stamp) return;
    const answer = await fetch(keeps, { credentials: "omit", cache: "no-cache", redirect: "error" });
    if (isPage(answer)) await keepPage(keeps, answer);
  })().catch(() => undefined));
});
