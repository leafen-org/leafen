import { PAGES_PATH } from "@/lib/pagesEntrance";
import { isSignInAddress, isSignUpAddress, servicePathOf } from "../../../../shared-web/src/commonSignIn";

// Which app an address is of, by the path it answers under: a service's, an installed app's own under the platform's, a
// screen the server keeps beside its apps, the pages' for any other. No app is named here, so one to come is told apart
// the same way.

// What the server has beside its apps, which none of the apps' icons opens: its management page, the account's, and a
// file at its root, as the notices of the software it is made with.
const BESIDE_THE_APPS = /^\/(?:(?:server|account)(?=\/|$)|[^/]+\.[a-z]+$)/u;

const pathOf = (address: string) => new URL(address).pathname;
const trimmed = (path: string) => (path.length > 1 && path.endsWith("/") ? path.slice(0, -1) : path);

/** The path an address's app answers under: "/drive/", "/a/quiz/", the pages', the server's management page's. */
export function appOf(address: string): string {
  const path = pathOf(address), service = servicePathOf(path);
  return service === "/a/" ? `/a/${path.split("/")[2] ?? ""}/` : service || BESIDE_THE_APPS.exec(path)?.[0] || PAGES_PATH;
}

/**
 * Whether an address is the window's own page's to show, over its start screen, not a tab's: the server's root, and a
 * sign-in's own steps — a device's link, a setup's, the sign-in —, which end at the start screen once somebody is signed
 * in. In a tab, what such a link has to say stayed behind there while the window went home. A device's link that names
 * the place to go on at is that place's.
 */
export function shownAtHome(address: string): boolean {
  const { pathname, searchParams } = new URL(address);
  return pathname === "/" || trimmed(pathname) === "/setup" || isSignInAddress(pathname) || isSignUpAddress(pathname)
    || (pathname.startsWith("/device/") && !searchParams.has("next"));
}

/**
 * Whether an address is its app's own entrance, as its icon on the start screen opens it, and no place within it: one that
 * asks for something there — a program's request to answer, a workspace to open — is a place.
 */
export function isEntrance(address: string): boolean {
  const { search, hash } = new URL(address);
  return !search && !hash && trimmed(pathOf(address)) === trimmed(appOf(address));
}
