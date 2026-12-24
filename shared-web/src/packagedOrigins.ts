// The origins of Leafen's packaged client's own page (Wails' asset server):
// a custom scheme on macOS and iOS, a reserved local host name on Windows and
// Android. The phone app draws the pages there, and a service's screen this
// server serves in a frame of such a page talks to it across the two origins.
// The same list as the server's (internal/app/packaged_client.go).
export const PACKAGED_ORIGINS = ["wails://localhost", "http://wails.localhost", "https://wails.localhost"];

/**
 * Whether this page is the packaged client's own — the one mark the web
 * reads for "this is Leafen's own app window" (the pages' lib/packagedClient.ts passes it on).
 */
export function isPackagedClient(): boolean {
  return typeof window !== "undefined" && PACKAGED_ORIGINS.includes(window.location.origin);
}

/**
 * Whether this page is Leafen's phone app — an iPhone's, an iPad's or an
 * Android device's — the one mark the web reads for it: the packaged page on
 * such a device (an iPad's names itself a Mac, one that takes touches). The
 * phone app follows its device (its language, its keyboards) and shows
 * nothing that only fits a computer: no install, no keys a phone's keyboard
 * lacks, no "this computer" Leafen runs on. Known as the page starts, so a
 * first screen draws as the phone's at once.
 */
export function isPhoneApp(): boolean {
  return isPackagedClient() && onPhone();
}

/**
 * Whether this page is seen in the phone app: its own page, or a screen of
 * this server's in a frame on it — a place an app draws in a page. What the
 * person sees as one screen follows the device in every part.
 */
export function inPhoneApp(): boolean {
  if (typeof window === "undefined" || isPhoneApp()) return isPhoneApp();
  // The outermost page's, last of those the browser says frame this one.
  const framing = window.location.ancestorOrigins;
  return Boolean(framing?.length) && PACKAGED_ORIGINS.includes(framing[framing.length - 1]) && onPhone();
}

/**
 * Whether this page is a frame on one of the packaged client's own pages, on a
 * computer or a phone: a place an app draws in a page of the documents there.
 */
export function framedByPackagedClient(): boolean {
  if (typeof window === "undefined") return false;
  return [...(window.location.ancestorOrigins ?? [])].some((origin) => PACKAGED_ORIGINS.includes(origin));
}

function onPhone(): boolean {
  if (typeof navigator === "undefined") return false;
  const agent = navigator.userAgent;
  return /Android|iPhone|iPad|iPod/u.test(agent) || (/Macintosh/u.test(agent) && navigator.maxTouchPoints > 1);
}
