/**
 * Leafen's sign-in side, one for every app on the server — the pages today,
 * the messenger and the drive later. The server holds the people and how they
 * sign in; an app holds everything else, so it never draws a sign-in of its
 * own:
 *
 * - Signing in, signing up, a forgotten password, 2-step verification and a
 *   company's single sign-on are one screen (AuthGate), drawn before any app
 *   (web/src/App.tsx). A documents address opened signed out shows it in
 *   place, and signing in opens that address (web/src/lib/reauthReturnPath.ts
 *   signInReturnPath).
 * - An app that sends someone to sign in from elsewhere — another screen, a
 *   program, a mail — sends them to signInAddress(place), or to
 *   signUpAddress(place) where sign-up is open: the sign-in comes back to
 *   that place, as a device code's link comes back to the page it names. A
 *   sign-in the server ended is signed in anew there: the address asks the
 *   server before it goes on to a service as whoever is signed in here
 *   (web/src/components/auth/signInGoesOn.ts). An app's page goes there by
 *   itself with leaveForSignIn, and once the server no longer takes its
 *   sign-in, or holds it to its first steps, with signInAnewOnceEnded
 *   (signedInRequests.ts). Those steps — a password to choose, 2-step
 *   verification — are the sign-in side's too: it shows them before it goes
 *   on to a service (web/src/components/auth/useFirstSteps.tsx).
 * - The account's own page (ACCOUNT_PAGE_PATH) holds the account's profile,
 *   security, devices, deletion and app passwords for every app; an app's own
 *   account menu leads there or shows the same content, never a second one.
 * - An app may ask more of a sign-in before letting it in (2-step
 *   verification, say) but adds no way to sign in: it asks at the server's
 *   one entry check (internal/app/app_entry_check.go).
 * - Signing out is one way too, the documents' own: an app that shows
 *   "Log out" sends the press to openSignOut(place). The documents ask about
 *   what isn't sent yet, end the server's session and this device's copies,
 *   push and list keys of the account (web/src/components/auth/SignOutPage.tsx),
 *   and go on to the sign-in that comes back to `place` — or, where another
 *   account is signed in here, to `place` as that account.
 * - The accounts signed in on this device, on this server and others, are
 *   one list every app reads (web/src/lib/deviceAccounts.ts); each app draws its own
 *   switcher from it.
 * - A sign-in that comes back to a service's place (SERVICE_PATHS) — the
 *   messenger's, the drive's — opens it as a page of its own
 *   (openServicePlace): the documents, which drew the sign-in, draw nothing
 *   there.
 */

import { loadSession } from "./authSessionStore";
import { serverChosenForPage, serverPath } from "./serverOrigin";

/** The sign-in screen's own address. */
export const SIGN_IN_PATH = "/login";

/** The sign-up step's own address (signupAddress.ts). */
export const SIGNUP_PATH = "/signup";

/** The sign-out's own address: opened, it signs this browser's account out, asking first unless pressed in an app here (openSignOut). */
export const SIGN_OUT_PATH = "/logout";

/** The account's own page, beside the settings an app keeps of it. */
export const ACCOUNT_PAGE_PATH = "/account";

/** The language on it, which every service speaks: where one with no choice of its own leads. */
export const ACCOUNT_LANGUAGE_PLACE = `${ACCOUNT_PAGE_PATH}#language`;

/** The query name the sign-in side's addresses carry the place to come back to by. */
export const NEXT_PARAM = "next";

/** The query name the sign-out's address carries the place to go back to by where the account is kept after all: the tab of the app's window it was asked in (desktop/window_tab_signs_out.go). */
export const STAYS_PARAM = "stays";

/** The query name it carries that tab itself by, as the same place may be open in two. */
export const STAYS_TAB_PARAM = "tab";

const trimmed = (pathname: string) => pathname.length > 1 && pathname.endsWith("/") ? pathname.slice(0, -1) : pathname;

/** Whether a path is the sign-in screen's own address. */
export function isSignInAddress(pathname: string): boolean {
  return trimmed(pathname) === SIGN_IN_PATH;
}

/** Whether a path is the sign-up step's own address. */
export function isSignUpAddress(pathname: string): boolean {
  return trimmed(pathname) === SIGNUP_PATH;
}

/** Whether a path is the sign-out's own address. */
export function isSignOutAddress(pathname: string): boolean {
  return trimmed(pathname) === SIGN_OUT_PATH;
}

/** Whether a path is the account's own page. */
export function isAccountPageAddress(pathname: string): boolean {
  return trimmed(pathname) === ACCOUNT_PAGE_PATH;
}

function withNext(path: string, place: string | undefined): string {
  return place && place !== "/" ? `${path}?${NEXT_PARAM}=${encodeURIComponent(place)}` : path;
}

/** The sign-in screen's address that comes back to `place` (an address on this server) once signed in. */
export function signInAddress(place?: string): string {
  return withNext(SIGN_IN_PATH, place);
}

// The sign-in this page left for the sign-in screen with, "" for nobody's.
let leftAs: string | null = null;
if (typeof window !== "undefined") window.addEventListener("pageshow", ({ persisted }) => { if (persisted) leftAs = null; });

/**
 * Whether the page has gone to sign in anew, its sign-in ended, and nobody has
 * since: nothing it holds goes to the server any more, so what this device
 * keeps of it needs no question before it goes.
 */
export function signInEnded(): boolean {
  const now = loadSession()?.token ?? "";
  return leftAs !== null && (now === "" || now === leftAs);
}

/**
 * Takes an app's page to the sign-in screen, which comes back to the place the
 * page shows, in place of the page: nobody is signed in here, or the server no
 * longer takes the sign-in, or not before its first steps
 * (signInAnewOnceEnded), so Back goes to what was before it rather than to
 * the page that would only leave again. However many requests are refused for
 * one sign-in, the page goes once: it may ask first, over what only it holds,
 * and a person who stays isn't asked again till they press for it (`pressed`).
 */
export function leaveForSignIn(pressed = false): void {
  if (!pressed && signInEnded()) return;
  leftAs = loadSession()?.token ?? "";
  const { pathname, search, hash } = window.location;
  window.location.replace(serverPath(signInAddress(`${pathname}${search}${hash}`)));
}

/**
 * Takes the page to sign in at the server that answers at this address now,
 * another than its sign-in's (serverHere.ts), as the person pressed for it:
 * the sign-in side lets go of that one first (web/src/lib/anotherServer.ts).
 */
export function goOnWithServerHere(): void {
  leftAs = loadSession()?.token ?? "";
  window.location.assign(signInAddress());
}

/** The sign-up step's address that comes back to `place` once the account is made. */
export function signUpAddress(place?: string): string {
  return withNext(SIGNUP_PATH, place);
}

// The press in an app of this server that opened the sign-out's address: a
// word of its own, kept for this tab and carried after the address's "#".
// Only a page of this server can keep it there, so a link or a frame on
// another site, a link someone wrote in a message or a page, and the address
// typed or opened again all come without it, and are asked about first.
const PRESSED_KEY = "leafen:v2:sign-out-pressed";
const PRESSED_PARAM = "pressed";

/** The sign-out's address, which signs in again to `place` (an address on this server) after; opened by itself it asks first. */
export function signOutAddress(place?: string): string {
  return withNext(SIGN_OUT_PATH, place);
}

/**
 * Signs this browser's account out, for a press of "Log out" on an app's
 * screen: the documents' own sign-out, asking only what it asks — what isn't
 * sent yet, an account with no way back in — and then the sign-in that comes
 * back to `place`. Called from the press alone, never as a screen opens or
 * for a link's address; an app holding something unsent of its own asks about
 * that before it. The Leafen app's own page, which works with a server it
 * isn't served by, signs out at its own address: its account is the one it
 * keeps itself, and the server's address would take the press out of the
 * page — in a window of tabs, into a tab of its own that knew nothing of it.
 */
export function openSignOut(place?: string): void {
  const address = signOutAddress(place);
  window.location.assign(signOutPressedHere(serverChosenForPage() ? address : serverPath(address)));
}

/**
 * The sign-out's address as a press of "Log out" in this tab opens it, its
 * word kept here: openSignOut's, or, in the Leafen app's window, that of a
 * press the app saw in one of its tabs (desktop/window_tab_signs_out.go).
 */
export function signOutPressedHere(address: string): string {
  const word = Array.from(crypto.getRandomValues(new Uint8Array(18)), (byte) => byte.toString(16).padStart(2, "0")).join("");
  try {
    window.sessionStorage.setItem(PRESSED_KEY, word);
  } catch {
    // Without storage the address asks first.
  }
  return `${address}#${PRESSED_PARAM}=${word}`;
}

/**
 * Whether the sign-out's address this tab shows was opened by a press in an
 * app here (openSignOut): true once, the word leaving the address and the
 * tab as it is read, so the address opened again asks.
 */
export function takeSignOutPressed(): boolean {
  const { pathname, search, hash } = window.location;
  const carried = new URLSearchParams(hash.replace(/^#/u, "")).get(PRESSED_PARAM) ?? "";
  let kept = "";
  try {
    kept = window.sessionStorage.getItem(PRESSED_KEY) ?? "";
    window.sessionStorage.removeItem(PRESSED_KEY);
  } catch {
    // Nothing kept: it asks.
  }
  if (carried) window.history.replaceState(window.history.state, "", `${pathname}${search}`);
  return carried !== "" && carried === kept;
}

/**
 * The place the sign-in side's own address names to come back to, as it is
 * written: undefined at any other address, "" where it names none. The
 * caller reads it as a place of its own server's (lib/reauthReturnPath.ts).
 */
export function nextNamedAt(pathname: string, search: string): string | undefined {
  if (!isSignInAddress(pathname) && !isSignUpAddress(pathname) && !isSignOutAddress(pathname)) return undefined;
  return new URLSearchParams(search).get(NEXT_PARAM) ?? "";
}

/**
 * The paths kept on the server for the services beside the documents, the
 * server's own list (servicePrefixes in internal/app/service_routes.go, which
 * scripts/check-web-app-boundaries.mjs holds this one to). A place under one,
 * or naming one without its last slash, is that service's page, never the
 * documents'.
 */
export const SERVICE_PATHS = ["/chat/", "/messenger/", "/drive/", "/office/", "/upload/drive/", "/batch/drive/", "/mail/", "/calendar/", "/contacts/", "/crm/", "/a/"] as const;

/** The service's path (SERVICE_PATHS) a place on this server — a path, with its query and hash or without — is under, or "" for one that is no service's. */
export function servicePathOf(place: string): string {
  let pathname: string;
  try {
    pathname = new URL(place, "https://leafen.invalid").pathname;
  } catch {
    return "";
  }
  return SERVICE_PATHS.find((prefix) => pathname.startsWith(prefix) || pathname === prefix.slice(0, -1)) ?? "";
}

/** Whether a place on this server is a service's. */
export function isServicePlace(place: string): boolean {
  return servicePathOf(place) !== "";
}

/**
 * Opens a service's place on the active server as a page of its own, in
 * place of this one (`replace`, as a sign-in coming back does) or after it:
 * an app's router, which reads every address as one of its own screens, never
 * draws it.
 */
export function openServicePlace(place: string, replace: boolean): void {
  const address = new URL(serverPath(place), window.location.href), here = new URL(window.location.href);
  // Where only what follows the # differs, or nothing does, a browser stays on
  // the page it has: at an invitation's address a device link already left
  // here (/a/<app>/_/guest#…), that is this page, which draws nothing there.
  if (address.hash && address.href.split("#")[0] === here.href.split("#")[0]) {
    window.history[replace ? "replaceState" : "pushState"](null, "", address);
    window.location.reload();
    return;
  }
  if (replace) window.location.replace(address);
  else window.location.assign(address);
}
