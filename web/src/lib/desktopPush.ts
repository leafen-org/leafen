import { useEffect } from "react";
import { api } from "@/api";
import type { Session } from "@/types";
import {
  browserPushSupported,
  keepBrowserPushWithSignIn,
  readBrowserPushState,
  turnBrowserPushOff,
  turnBrowserPushOn,
  type BrowserPushPlace,
  type BrowserPushState,
} from "../../../shared-web/src/desktopPush";
import { appComputerMark } from "./appComputerMark";
import {
  desktopNoticesHere,
  leavePhonePush,
  phoneNoticesHere,
  readDesktopNoticeState,
  turnDesktopNoticesOff,
  turnDesktopNoticesOn,
} from "./desktopNotices";

/**
 * Desktop push is turned on per browser: the browser allows notifications,
 * subscribes with the server's key, and the server keeps the subscription
 * for whoever is signed in — the one way every app on the server does it
 * (shared-web/src/desktopPush.ts). Signing out or turning it off forgets it.
 * In the packaged apps the switch is the person's choice on this device,
 * which signing out leaves as it is (leaveDesktopPush).
 */
export type DesktopPushState = BrowserPushState;

/**
 * The documents' push: their service worker, at the root, shows every
 * service's pushes, so the subscription names no service; it goes with the
 * desktop app's mark when the app opened this browser (appComputerMark.ts),
 * and its calls go through the documents' own requests as `session`.
 */
function documentsPush(session: Session): BrowserPushPlace {
  return {
    scope: "/",
    computer: appComputerMark(),
    server: {
      publicKey: () => api.readWebPushState(session).then((state) => state.publicKey),
      save: (subscription) => api.saveWebPushSubscription(session, subscription),
      forget: (endpoint) => api.deleteWebPushSubscription(session, endpoint),
    },
  };
}

/**
 * Whether this is an iPhone's or iPad's browser, where web push comes only
 * to Leafen added to the home screen (iOS 16.4 or later); the settings say
 * so instead of "this browser can't".
 */
export function iosBrowserWithoutPush(): boolean {
  if (typeof window === "undefined" || browserPushSupported()) return false;
  const ios = /iPhone|iPad|iPod/u.test(navigator.userAgent) || (/Macintosh/u.test(navigator.userAgent) && navigator.maxTouchPoints > 1);
  const standalone = (navigator as Navigator & { standalone?: boolean }).standalone === true
    || window.matchMedia?.("(display-mode: standalone)").matches === true;
  return ios && !standalone && !phoneNoticesHere();
}

/** The app shows notifications itself here: a desktop's, or a phone's by its push and background refresh. */
function appNoticesHere() {
  return desktopNoticesHere() || phoneNoticesHere();
}

/** A phone or a tablet (an iPad's Safari names itself a Mac, one with touch). */
function mobileDevice() {
  const agent = navigator.userAgent;
  return /Android|iPhone|iPad|iPod/u.test(agent) || (/Macintosh/u.test(agent) && navigator.maxTouchPoints > 1);
}

/**
 * The push row's name and description where it shows: the phone app's own,
 * the desktop app's, and in a browser or a home-screen Leafen the device's,
 * a phone's or tablet's being "mobile" ("Mobile push notifications"), not
 * "desktop". The settings'
 * search finds the row by the same.
 */
export function pushSettingKeys(): { title: string; description: string } {
  if (phoneNoticesHere()) return { title: "notificationsPhoneApp", description: "notificationsPhoneAppDesc" };
  if (desktopNoticesHere()) return { title: "notificationsDesktopPush", description: "notificationsDesktopAppDesc" };
  if (typeof window !== "undefined" && mobileDevice()) return { title: "notificationsMobilePush", description: "notificationsMobilePushDesc" };
  return { title: "notificationsDesktopPush", description: "notificationsDesktopPushDesc" };
}

/**
 * A browser that holds a push subscription keeps it with the sign-in it is
 * in now, as that sign-in starts here (keepBrowserPushWithSignIn), so a
 * browser signed in again goes on being pushed as before; the apps show
 * notifications themselves.
 */
export function useBrowserPushWithSignIn(session: Session) {
  useEffect(() => {
    if (appNoticesHere()) return;
    void keepBrowserPushWithSignIn(documentsPush(session)).catch(() => undefined);
  }, [session]);
}

/**
 * Reads this browser's state and keeps an existing subscription with the
 * signed-in person (readBrowserPushState). The desktop app shows
 * notifications itself instead. A first visit whose offline worker hasn't
 * registered yet (serviceWorker.ts) reads as off, not "unsupported".
 */
export async function readDesktopPushState(session: Session): Promise<DesktopPushState> {
  if (appNoticesHere()) return readDesktopNoticeState(session);
  return readBrowserPushState(documentsPush(session));
}

/**
 * What turning push on or off waits on at each of its steps (`waitsOn`): the
 * browser — its permission ask, its offline worker, its push service — the
 * system an app asks, or the server; the switch says the server isn't
 * answering only while it waits on the server (lib/switchTurns.ts).
 */
export type PushWait = "browser" | "device" | "server";

export async function turnDesktopPushOn(session: Session, waitsOn: (on: PushWait) => void = () => {}): Promise<DesktopPushState> {
  if (appNoticesHere()) { waitsOn("device"); return turnDesktopNoticesOn(session); }
  return turnBrowserPushOn(documentsPush(session), waitsOn);
}

export async function turnDesktopPushOff(session: Session, waitsOn: (on: PushWait) => void = () => {}): Promise<DesktopPushState> {
  if (appNoticesHere()) { waitsOn("device"); return turnDesktopNoticesOff(session); }
  return turnBrowserPushOff(documentsPush(session), waitsOn);
}

/**
 * What signing out here forgets of push, with the token that gave it, while
 * it still holds: a browser's subscription — the browser's push goes off, to
 * be turned on again — and the address a phone's app gave the server for the
 * account. An app's switch is the person's choice on this device and stays
 * as they left it, for when they sign in again: the desktop's menu bar asks
 * for no account signed out, and a phone's app gives the server an address
 * again as the account signs in, unless the switch is off.
 */
export async function leaveDesktopPush(session: Session): Promise<void> {
  if (appNoticesHere()) return leavePhonePush(session);
  await turnDesktopPushOff(session);
}
