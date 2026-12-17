// The messenger's own service worker (scope /messenger/): it shows the
// messenger's pushes — a mention, a direct message, a reply in a thread —
// and opens the message clicked, in an open messenger tab or a new one. It
// keeps nothing for offline use. The documents keep their own worker at the
// root; a browser subscribed through this one is pushed the messenger's
// alone (shared-web/desktopPush.ts, service "messenger").
self.addEventListener("install", () => self.skipWaiting());
self.addEventListener("activate", (event) => event.waitUntil(self.clients.claim()));

self.addEventListener("push", (event) => {
  let payload = {};
  try {
    payload = event.data ? event.data.json() : {};
  } catch {
    payload = {};
  }
  const title = typeof payload.title === "string" && payload.title ? payload.title : "Leafen";
  const url = typeof payload.url === "string" && payload.url.startsWith("/messenger/") ? payload.url : "/messenger/";
  event.waitUntil(self.registration.showNotification(title, {
    body: typeof payload.body === "string" ? payload.body : "",
    // Muted in the preferences, it shows without a sound.
    silent: payload.silent === true,
    tag: typeof payload.tag === "string" ? payload.tag : undefined,
    icon: "/service-icons/messenger-192.png",
    data: { url },
  }));
});

self.addEventListener("notificationclick", (event) => {
  event.notification.close();
  const target = new URL(event.notification.data?.url || "/messenger/", self.location.origin).href;
  event.waitUntil(self.clients.matchAll({ type: "window", includeUncontrolled: true }).then((clients) => {
    const open = clients.find((client) => new URL(client.url).pathname.startsWith("/messenger/"));
    if (!open) return self.clients.openWindow(target);
    // The tab goes there itself, keeping what is in its boxes; one that
    // doesn't answer (loaded before this) is taken there.
    return open.focus().then((client) => new Promise((done) => {
      const channel = new MessageChannel();
      const late = setTimeout(() => done(client.navigate(target)), 1500);
      channel.port1.onmessage = () => (clearTimeout(late), done(undefined));
      client.postMessage({ type: "leafen-open", url: target }, [channel.port2]);
    }));
  }));
});
