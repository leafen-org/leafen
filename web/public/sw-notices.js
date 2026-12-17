// The documents' service worker's notices (sw.js loads this file as it
// starts). The server sends each unread personal notification once,
// encrypted for this browser; clicking it opens its page in an open tab or
// window, or a new one (windowForNotice).

// The address each app's window is held to here, /apps/<slug> or
// /pages/apps/<slug>, and, at that app's "?window", that it was opened in a
// window of its own, kept by the screens (lib/installedAppWindow.ts).
const APP_ADDRESSES = "leafen-app-addresses";
const WINDOW_APP_MESSAGE = "leafen:window-app";
// How long a window is waited for to say which app's it is. One that can't,
// asleep behind others or opened before this build, goes by its address.
const WINDOW_ANSWER_MS = 300;

self.addEventListener("push", (event) => {
  let payload = {};
  try { payload = event.data?.json() ?? {}; } catch { /* not JSON: a plain notice */ }
  const title = typeof payload.title === "string" && payload.title ? payload.title : "Leafen";
  const url = typeof payload.url === "string" && payload.url.startsWith("/") && !payload.url.startsWith("//")
    ? payload.url : "/";
  event.waitUntil(self.registration.showNotification(title, {
    body: typeof payload.body === "string" ? payload.body : "",
    tag: typeof payload.tag === "string" ? payload.tag : undefined,
    icon: "/icon-192.png",
    data: { url },
  }));
});

// An app's notice names its place at /apps/<slug>/…. An app installed from
// the browser opens it in its own window only within the range that window is
// held to, so it opens at the address kept for the app; where none is, the
// app was added at /apps/<slug>/ and not opened since, or is no app of this
// browser's, whose tab goes on to /pages/apps/<slug>/ by itself.
async function noticeAddress(url) {
  const app = /^\/apps\/[^/?#]+/.exec(url)?.[0];
  const kept = app && await caches.match(app, { cacheName: APP_ADDRESSES }).catch(() => undefined);
  return kept ? `${await kept.text()}${url.slice(app.length)}` : url;
}

// Whose an address is: an app's, "/apps/<slug>", one of the services' or the
// server's own pages (sw.js serverPage), "/drive" or "/a/<slug>", or "", the
// pages'.
function placeAt(address) {
  const { pathname } = new URL(address, self.location.origin);
  const app = /^(?:\/pages)?(\/apps\/[^/]+)/.exec(pathname)?.[1];
  if (app) return app;
  return serverPage(pathname) ? /^(?:\/a)?\/[^/]*/.exec(pathname)[0] : "";
}

// Whose a window is. One installed as an app is that app's whatever it shows,
// and a tab showing an app is the pages' as any other: the window says which
// it is (lib/installedAppWindow.ts).
function placeOfWindow(client) {
  const place = placeAt(client.url);
  if (serverPage(new URL(client.url).pathname)) return place;
  return new Promise((resolve) => {
    const answer = new MessageChannel();
    const timer = setTimeout(() => resolve(place), WINDOW_ANSWER_MS);
    answer.port1.onmessage = (event) => {
      clearTimeout(timer);
      resolve(event.data);
    };
    client.postMessage({ type: WINDOW_APP_MESSAGE }, [answer.port2]);
  });
}

// The open window a notice shows in: its own app's or service's, or, where
// that has none, the pages'. Another's is left alone: an app's window that
// took another app's notice, or a page's, lost what it showed and had the
// browser's address over it. An app known to have a window of its own here
// opens in it again (none is returned). Only windows this worker serves count,
// as no other can be taken anywhere.
async function windowForNotice(url) {
  const place = placeAt(url);
  const windows = (await self.clients.matchAll({ type: "window" })).filter((client) => client.frameType !== "nested");
  const places = await Promise.all(windows.map(placeOfWindow));
  const own = windows[places.indexOf(place)];
  if (own || await caches.match(`${place}?window`, { cacheName: APP_ADDRESSES }).catch(() => undefined)) return own;
  return windows[places.indexOf("")];
}

async function openTarget(url) {
  const target = new URL(await noticeAddress(url || "/"), self.location.origin).href;
  const open = await windowForNotice(target);
  return open ? open.focus().then((client) => client.navigate(target)) : self.clients.openWindow(target);
}

self.addEventListener("notificationclick", (event) => {
  event.notification.close();
  event.waitUntil(openTarget(event.notification.data?.url));
});
