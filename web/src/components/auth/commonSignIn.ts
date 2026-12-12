/**
 * Leafen's sign-in side, one for every app on the server — the pages today,
 * the messenger and the drive later. The server holds the people and how they
 * sign in; an app holds everything else, so it never draws a sign-in of its
 * own:
 *
 * - Signing in, signing up, a forgotten password, 2-step verification and a
 *   company's single sign-on are one screen (AuthGate), drawn before any app
 *   (App.tsx). An app's address opened signed out shows it in place, and
 *   signing in opens that address (lib/reauthReturnPath.ts signInReturnPath).
 * - An app that sends someone to sign in from elsewhere — another screen, a
 *   program, a mail — sends them to signInAddress(place), or to
 *   signUpAddress(place) where sign-up is open: the sign-in comes back to
 *   that place, as a device code's link comes back to the page it names.
 * - The account's own page (ACCOUNT_PAGE_PATH) holds the account's profile,
 *   security, devices, deletion and app passwords for every app; an app's own
 *   account menu leads there or shows the same content, never a second one.
 * - An app may ask more of a sign-in before letting it in (2-step
 *   verification, say) but adds no way to sign in: it asks at the server's
 *   one entry check (internal/app/app_entry_check.go).
 * - The accounts signed in on this device, on this server and others, are
 *   one list every app reads (lib/deviceAccounts.ts); each app draws its own
 *   switcher from it.
 */

/** The sign-in screen's own address. */
export const SIGN_IN_PATH = "/login";

/** The sign-up step's own address (signupAddress.ts). */
export const SIGNUP_PATH = "/signup";

/** The account's own page, beside the settings an app keeps of it. */
export const ACCOUNT_PAGE_PATH = "/account";

/** The query name the sign-in side's addresses carry the place to come back to by. */
export const NEXT_PARAM = "next";

const trimmed = (pathname: string) => pathname.length > 1 && pathname.endsWith("/") ? pathname.slice(0, -1) : pathname;

/** Whether a path is the sign-in screen's own address. */
export function isSignInAddress(pathname: string): boolean {
  return trimmed(pathname) === SIGN_IN_PATH;
}

/** Whether a path is the sign-up step's own address. */
export function isSignUpAddress(pathname: string): boolean {
  return trimmed(pathname) === SIGNUP_PATH;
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

/** The sign-up step's address that comes back to `place` once the account is made. */
export function signUpAddress(place?: string): string {
  return withNext(SIGNUP_PATH, place);
}

/**
 * The place the sign-in side's own address names to come back to, as it is
 * written: undefined at any other address, "" where it names none. The
 * caller reads it as a place of its own server's (lib/reauthReturnPath.ts).
 */
export function nextNamedAt(pathname: string, search: string): string | undefined {
  if (!isSignInAddress(pathname) && !isSignUpAddress(pathname)) return undefined;
  return new URLSearchParams(search).get(NEXT_PARAM) ?? "";
}
