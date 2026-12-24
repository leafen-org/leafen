// Push to a browser, turned on and off the one way every app on the server
// does it: the browser allows notifications, the service worker that shows
// them subscribes with the server's key, and the server keeps the
// subscription for whoever is signed in. Signing out or turning it off
// forgets it. The documents' settings, their address notice and their
// sign-out take it from here (web/src/lib/desktopPush.ts, which also holds
// the desktop and phone apps' own notices and the push row's words); a
// service's screens take it with the scope of their own service worker and,
// if they want their own pushes alone, their service's name.
import type { Session } from "./authWire.generated";
import { API_ROOT, fetchSignedIn } from "./signedInRequests";
import { within } from "./withinTime";

export type BrowserPushState = "unsupported" | "denied" | "on" | "off";

/**
 * What turning push on or off waits on at each of its steps (`waitsOn`): the
 * browser — its permission ask, its offline worker, its push service — or the
 * server; a switch says the server isn't answering only while it waits on
 * the server.
 */
export type BrowserPushWait = "browser" | "server";

/** Where the server gives the key browsers subscribe with. */
export const WEB_PUSH_PATH = "/account/web-push";
/** Where the server keeps (PUT) and forgets (DELETE) a browser's subscription. */
export const WEB_PUSH_SUBSCRIPTION_PATH = "/account/web-push/subscription";

/** The key a browser subscribes to push with. */
export type WebPushState = {
  available: boolean;
  publicKey: string;
};

export type WebPushSubscriptionInput = {
  endpoint: string;
  keys: { p256dh: string; auth: string };
  /** The mark of the desktop app on the browser's computer, when the app opened it (the documents' lib/appComputerMark.ts). */
  computer?: string;
  /** The service whose pushes alone the subscription takes; none takes every service's. */
  service?: string;
};

/** The three calls push makes to the server, as the person signed in. */
export type BrowserPushServer = {
  /** The server's key to subscribe with. */
  publicKey: () => Promise<string>;
  /** Keeps a subscription for the person signed in, in that sign-in. */
  save: (subscription: WebPushSubscriptionInput) => Promise<unknown>;
  /** Forgets a subscription by its push service address. */
  forget: (endpoint: string) => Promise<unknown>;
};

/** Where push to this browser is turned on and off, and for what. */
export type BrowserPushPlace = {
  /**
   * The scope of the service worker that shows the pushes: the documents'
   * "/", a service's own path when it registers a worker of its own. Push
   * here is that worker's alone: while it isn't there yet, this browser's
   * push for the place is off, whatever another worker holds, and turning it
   * on waits for it.
   */
  scope: string;
  /**
   * The service whose pushes alone this browser takes; none for every
   * service's, as the documents ask. The server keeps one subscription per
   * worker's push address, the last name given with it: a service whose
   * pages the documents' worker serves (scope "/") names none, or that
   * browser would be pushed its service's alone.
   */
  service?: string;
  /** The desktop app's mark on this computer, "" or none for a browser the app never opened. */
  computer?: string;
  /** How the calls reach the server: signedInPushServer, or an app's own requests. */
  server: BrowserPushServer;
};

async function answerOrThrow(response: Response, what: string): Promise<Response> {
  if (response.ok) return response;
  throw new Error(`${what} (${response.status})`);
}

/**
 * The server calls as every app's signed-in requests send them
 * (signedInRequests.ts): as `session`, or as the person signed in here now. A
 * refusal throws, so a switch shows it didn't turn.
 */
export function signedInPushServer(session: Session | null = null): BrowserPushServer {
  const send = (path: string, init: RequestInit = {}) => fetchSignedIn(`${API_ROOT}${path}`, init, session ?? undefined);
  const json = { "Content-Type": "application/json" };
  return {
    publicKey: async () => {
      const response = await answerOrThrow(await send(WEB_PUSH_PATH), "Couldn't read the push key.");
      return ((await response.json()) as WebPushState).publicKey;
    },
    save: async (subscription) => answerOrThrow(await send(WEB_PUSH_SUBSCRIPTION_PATH, {
      method: "PUT", headers: json, body: JSON.stringify(subscription),
    }), "Couldn't keep the push subscription."),
    forget: async (endpoint) => answerOrThrow(await send(WEB_PUSH_SUBSCRIPTION_PATH, {
      method: "DELETE", headers: json, body: JSON.stringify({ endpoint }),
    }), "Couldn't forget the push subscription."),
  };
}

/** Whether this browser can be pushed at all: a service worker, a push service and notifications. */
export function browserPushSupported(): boolean {
  return typeof window !== "undefined" && "serviceWorker" in navigator
    && "PushManager" in window && "Notification" in window;
}

function applicationServerKey(publicKey: string) {
  const padded = `${publicKey}${"=".repeat((4 - (publicKey.length % 4)) % 4)}`
    .replaceAll("-", "+").replaceAll("_", "/");
  return Uint8Array.from(atob(padded), (character) => character.charCodeAt(0));
}

const scopeOf = (registration: ServiceWorkerRegistration) => new URL(registration.scope).pathname;

/**
 * The registration of the worker at `scope` itself, if it is registered.
 * getRegistration answers with whichever registration serves the address, the
 * documents' "/" for a service whose own worker isn't there yet: read as the
 * service's, the documents' subscription was said to be on for it and kept
 * again for its pushes alone, and the documents' stopped coming unsaid.
 */
async function registrationAt(scope: string) {
  const registrations = await within(navigator.serviceWorker.getRegistrations(), 10_000, "The service worker didn't answer.");
  return registrations.find((registration) => scopeOf(registration) === scope) ?? null;
}

async function currentSubscription(scope: string) {
  const registration = await registrationAt(scope);
  return registration
    ? { registration, subscription: await within(registration.pushManager.getSubscription(), 10_000, "The push subscription didn't answer.") }
    : null;
}

/**
 * The registration at `scope` once its worker runs, which subscribing needs.
 * The page's `ready` is another worker's while a wider one serves the page
 * until its own has started; then its own is waited for here.
 */
async function runningRegistration(scope: string) {
  const ready = await navigator.serviceWorker.ready;
  if (scopeOf(ready) === scope) return ready;
  const own = await registrationAt(scope);
  if (!own) throw new Error("This page's own service worker isn't registered.");
  await new Promise<void>((resolve) => {
    // No worker while its script is still coming, then one that starts.
    const look = () => {
      if (own.active) resolve();
      else (own.installing ?? own.waiting)?.addEventListener("statechange", look);
    };
    own.addEventListener("updatefound", look);
    look();
  });
  return own;
}

// With the mark of the desktop app on this computer, when the app opened this
// browser: the server leaves to that app what it shows. With a service's
// name, the server pushes this browser that service's alone.
function subscriptionInput(place: BrowserPushPlace, subscription: PushSubscription): WebPushSubscriptionInput {
  const json = subscription.toJSON();
  return {
    endpoint: subscription.endpoint, keys: { p256dh: json.keys?.p256dh ?? "", auth: json.keys?.auth ?? "" },
    ...(place.computer ? { computer: place.computer } : {}),
    ...(place.service ? { service: place.service } : {}),
  };
}

/**
 * What the person let the browser do with notifications, asked without
 * holding the page: Notification.permission waits for the browser's own
 * process, and a page asked it as it started, while that was busiest — in a
 * test browser on a busy computer the page stood still for 0.2 to 1.1 s.
 */
async function notificationPermission(): Promise<NotificationPermission> {
  try {
    const { state } = await within(navigator.permissions.query({ name: "notifications" }), 3_000, "The browser didn't say what is allowed.");
    return state === "prompt" ? "default" : state;
  } catch {
    return Notification.permission;
  }
}

/**
 * A browser that holds a push subscription keeps it with the sign-in it is
 * in now, as that sign-in starts here: the server keeps a subscription with
 * the sign-in that gave it and forgets it once that sign-in ends — signed out
 * elsewhere, expired, cut off — so a browser signed in again goes on being
 * pushed as before, with no switch to turn on again. One the desktop app
 * opened keeps the app's mark with it too, so a subscription made before the
 * app first opened it is left to the app from then on. Turned off, or signed
 * out here, the browser holds none.
 */
export async function keepBrowserPushWithSignIn(place: BrowserPushPlace): Promise<void> {
  if (!browserPushSupported() || await notificationPermission() !== "granted") return;
  const current = await currentSubscription(place.scope);
  if (current?.subscription) await place.server.save(subscriptionInput(place, current.subscription));
}

/**
 * Reads this browser's state and keeps an existing subscription with the
 * signed-in person. "unsupported" is a browser without push alone: one whose
 * offline worker hasn't registered yet — a first visit before its start has
 * settled — holds no subscription, so its push is off, and turning it on
 * waits for the worker (2026-11-18: a phone's settings opened in that moment
 * said this browser couldn't, and went on saying so once the worker ran).
 */
export async function readBrowserPushState(place: BrowserPushPlace): Promise<BrowserPushState> {
  if (!browserPushSupported()) return "unsupported";
  if (await notificationPermission() === "denied") return "denied";
  const current = await currentSubscription(place.scope);
  if (!current?.subscription) return "off";
  // Kept with the person behind the switch, which shows what this browser
  // holds without waiting on the server (2026-11-21: an iPhone's settings
  // showed the switch grey a while as they opened).
  void place.server.save(subscriptionInput(place, current.subscription)).catch(() => undefined);
  return "on";
}

export async function turnBrowserPushOn(
  place: BrowserPushPlace, waitsOn: (on: BrowserPushWait) => void = () => {},
): Promise<BrowserPushState> {
  if (!browserPushSupported()) return "unsupported";
  waitsOn("browser");
  // The ask waits on the person too, so it has longer. One closed without an
  // answer ("default") can be asked again: push stays off and the switch
  // free; only a refusal is left to the browser's settings (2026-11-21: a
  // prompt that went away said this site was blocked there).
  const permission = await within(Notification.requestPermission(), 60_000, "The permission ask didn't end.");
  if (permission !== "granted") return permission === "denied" ? "denied" : "off";
  waitsOn("server");
  const publicKey = await place.server.publicKey();
  waitsOn("browser");
  const registration = await within(runningRegistration(place.scope), 10_000, "The service worker isn't ready.");
  const subscription = await within((async () => await registration.pushManager.getSubscription()
    ?? await registration.pushManager.subscribe({
      userVisibleOnly: true, applicationServerKey: applicationServerKey(publicKey),
    }))(), 10_000, "The push subscription didn't end.");
  waitsOn("server");
  await place.server.save(subscriptionInput(place, subscription));
  return "on";
}

export async function turnBrowserPushOff(
  place: BrowserPushPlace, waitsOn: (on: BrowserPushWait) => void = () => {},
): Promise<BrowserPushState> {
  if (!browserPushSupported()) return "unsupported";
  waitsOn("browser");
  const current = await currentSubscription(place.scope);
  if (current?.subscription) {
    waitsOn("server");
    await place.server.forget(current.subscription.endpoint);
    waitsOn("browser");
    await within(current.subscription.unsubscribe(), 10_000, "The push subscription didn't end.");
  }
  return "off";
}
