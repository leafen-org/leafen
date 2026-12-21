import { departForProvider, placeAndTrip, PROVIDER_PLACE_PARAM, PROVIDER_RETURN_PATHS, providerReturnLoad } from "./providerTabStorage";
import { isPublicAnonymousPath, isPublicFormPath } from "./router";
import { isSignInAddress, isSignOutAddress, isSignUpAddress, nextNamedAt, STAYS_PARAM, STAYS_TAB_PARAM } from "@/components/auth/commonSignIn";

const REAUTH_RETURN_PATH_KEY = "leafen:auth:reauth-return-to";

interface ReauthReturnPathRecord {
  userId: string;
  path: string;
}

function privateRelativePath(value: unknown): string | null {
  if (typeof value !== "string" || !value.startsWith("/")) return null;
  if (value.startsWith("//") || value.startsWith("/\\")) return null;
  try {
    const parsed = new URL(value, "https://leafen.invalid");
    if (parsed.origin !== "https://leafen.invalid") return null;
    if (parsed.pathname.startsWith("/auth/")) return null;
    // The sign-in side's own addresses are no place to come back to (commonSignIn.ts).
    if (isSignInAddress(parsed.pathname) || isSignUpAddress(parsed.pathname) || isSignOutAddress(parsed.pathname)) return null;
    // The root alone is the service chooser, no place of its own. Its query
    // names one of the pages — a workspace (lib/workspaceAddress.ts), a
    // teamspace's settings, a peeked page — which opens at the pages'
    // entrance (lib/pagesEntrance.ts) and a link opened signed out keeps through the sign-in, as a
    // page's address does (2026-12-02: the "added you to a workspace" email
    // and notice opened the workspace last shown). What comes after "#" on
    // the root is a sign-in's own (an invitation, a handoff), not a place.
    if (parsed.pathname === "/") return parsed.search ? `/${parsed.search}` : null;
    // A form's link is a place to come back to: signed in, it opens as a page of the app.
    if (isPublicAnonymousPath(parsed.pathname) && !isPublicFormPath(parsed.pathname)) return null;
    return `${parsed.pathname}${parsed.search}${parsed.hash}`;
  } catch {
    return null;
  }
}

// The place the screen shows: an app's address the sign-in shows over, or
// the one the sign-in side's own address names after "next" (commonSignIn.ts).
function shownPlace() {
  const { pathname, search, hash } = window.location;
  const next = nextNamedAt(pathname, search);
  if (next !== undefined) return next ? privateRelativePath(next) : null;
  return privateRelativePath(`${pathname}${search}${hash}`);
}

/**
 * Where a signed-in visit to the sign-in side's own address goes on: the
 * place it names after "next", else the root (the service chooser in a
 * browser); null at any other address.
 */
export function signedInSignInAddressGoesTo(): string | null {
  if (typeof window === "undefined") return null;
  const { pathname, search } = window.location;
  const next = nextNamedAt(pathname, search);
  if (next === undefined) return null;
  return (next ? privateRelativePath(next) : null) ?? "/";
}

/** The place the sign-out's own address names to come back to, when it is one of this server's, else null (SignOutPage.tsx). */
export function signOutComesBackTo(): string | null {
  const { pathname, search } = window.location;
  const next = isSignOutAddress(pathname) ? nextNamedAt(pathname, search) : undefined;
  return next ? privateRelativePath(next) : null;
}

/** The place the sign-out's own address names for an account kept after all, one of this server's: where it was asked, else where it comes back to. */
export function signOutStaysAt(): string | null {
  const { pathname, search } = window.location;
  const stays = isSignOutAddress(pathname) ? new URLSearchParams(search).get(STAYS_PARAM) : null;
  return (stays ? privateRelativePath(stays) : null) ?? signOutComesBackTo();
}

/** The tab of the app's window the sign-out was asked in, by its id; "" for none. */
export function signOutAskedIn(): string {
  const { pathname, search } = window.location;
  return isSignOutAddress(pathname) ? new URLSearchParams(search).get(STAYS_TAB_PARAM) ?? "" : "";
}

// A sign-in through a provider (Google, OIDC, a company's SAML) leaves this
// page for the provider's and comes back at its own return address: the
// place the sign-in screen showed goes over that one round trip twice — with
// the sign-in's request to the server, which hands it back on the return
// address as "place" (internal/app/auth_provider_place.go), and with this
// tab. The server's copy outlasts a return to another of its addresses: one
// started at localhost or a LAN address comes back to the public address,
// whose tab storage is another's; the tab's copy covers a refusal that comes
// back before the server found the request. It is taken as the page loads
// and kept only by a load that is the provider's return — a sign-in given up
// on (the browser's Back, another address typed) leaves nothing for a later
// one.
const PROVIDER_DEPARTURE_KEY = "leafen:auth:provider-departure";

/** The return address shows no place of its own once read. */
function dropPlaceFromAddress() {
  const { pathname, search, hash } = window.location;
  if (!PROVIDER_RETURN_PATHS.has(pathname)) return;
  const query = new URLSearchParams(search);
  if (!query.has(PROVIDER_PLACE_PARAM)) return;
  query.delete(PROVIDER_PLACE_PARAM);
  const rest = query.toString();
  try {
    window.history.replaceState(window.history.state, "", `${pathname}${rest ? `?${rest}` : ""}${hash}`);
  } catch {
    // The address keeps it; the place was read all the same.
  }
}

function takeProviderDeparture(): string | null {
  if (typeof window === "undefined") return null;
  const returned = providerReturnLoad();
  // The trip's state the place carried is providerTabStorage.ts's, not the place's.
  const carried = privateRelativePath(placeAndTrip(returned?.searchParams.get(PROVIDER_PLACE_PARAM)).place);
  dropPlaceFromAddress();
  try {
    const kept = window.sessionStorage.getItem(PROVIDER_DEPARTURE_KEY);
    window.sessionStorage.removeItem(PROVIDER_DEPARTURE_KEY);
    return returned ? carried ?? privateRelativePath(kept) : null;
  } catch {
    return carried;
  }
}

/** The provider's start address with the place, for the server to hand back. */
function withProviderPlace(url: string, place: string | null) {
  if (!place) return url;
  const hashAt = url.indexOf("#");
  const address = hashAt < 0 ? url : url.slice(0, hashAt);
  const hash = hashAt < 0 ? "" : url.slice(hashAt);
  return `${address}${address.includes("?") ? "&" : "?"}${PROVIDER_PLACE_PARAM}=${encodeURIComponent(place)}${hash}`;
}

let providerDeparture = takeProviderDeparture();

/**
 * Leaves for a provider's sign-in at `url`, the place this sign-in started
 * from going with its request and with the tab: the place the screen shows,
 * else the one this load came back with (a provider that refused, tried
 * again). A person who goes back from the provider's page — they changed
 * their mind, or it failed to load — gets the screen they left as the
 * browser kept it, still waiting for a sign-in that won't come: `cameBack`
 * gives them its controls again (2026-12-09: the company sign-in's field and
 * buttons stayed dimmed until the page was reloaded).
 */
export function leaveForSignInProvider(url: string, cameBack: () => void) {
  const place = shownPlace() ?? providerDeparture;
  try {
    if (place) window.sessionStorage.setItem(PROVIDER_DEPARTURE_KEY, place);
    else window.sessionStorage.removeItem(PROVIDER_DEPARTURE_KEY);
  } catch {
    // Without storage the server's copy brings the place back.
  }
  // The rest of the tab's storage goes with the trip too, under its state in the place sent (providerTabStorage.ts).
  const trip = departForProvider(place);
  const restored = (event: PageTransitionEvent) => {
    if (!event.persisted) return;
    window.removeEventListener("pageshow", restored);
    trip.drop();
    cameBack();
  };
  if (typeof window.addEventListener === "function") window.addEventListener("pageshow", restored);
  window.location.assign(withProviderPlace(url, trip.place));
}

/**
 * The person signed out on purpose: no place is kept for the next sign-in,
 * which opens the start page, as a first one does (useStartPage); their other
 * tabs learn it was asked for from lib/signOutMarks.ts.
 */
export function forgetReauthReturnPathForSignOut() {
  if (typeof window === "undefined") return;
  providerDeparture = null;
  try {
    window.sessionStorage.removeItem(REAUTH_RETURN_PATH_KEY);
    window.sessionStorage.removeItem(PROVIDER_DEPARTURE_KEY);
  } catch {
    // Without storage the sign-in screen's own address, the root, is the place.
  }
}

export function rememberReauthReturnPath(userId: string) {
  if (typeof window === "undefined") return;
  const normalizedUserId = userId.trim();
  const path = shownPlace();
  try {
    if (!normalizedUserId || !path) {
      window.sessionStorage.removeItem(REAUTH_RETURN_PATH_KEY);
      return;
    }
    const record: ReauthReturnPathRecord = { userId: normalizedUserId, path };
    window.sessionStorage.setItem(REAUTH_RETURN_PATH_KEY, JSON.stringify(record));
  } catch {
    // Restricted storage falls back to the ordinary workspace-home route.
  }
}

/**
 * Where the sign-in under way goes on: a link opened on the sign-in screen
 * names its place, over the place a renewed sign-in left.
 */
export function returnAfterSignInTo(path: string) {
  if (typeof window === "undefined") return;
  const place = privateRelativePath(path);
  if (!place) return;
  window.history.replaceState(null, "", place);
  try {
    const record = JSON.parse(window.sessionStorage.getItem(REAUTH_RETURN_PATH_KEY) ?? "null") as Partial<ReauthReturnPathRecord> | null;
    if (record?.userId) window.sessionStorage.setItem(REAUTH_RETURN_PATH_KEY, JSON.stringify({ userId: record.userId, path: place }));
  } catch {
    // The address the sign-in screen shows keeps the place.
  }
}

function consumeReauthReturnPath(userId: string) {
  if (typeof window === "undefined") return "/";
  let raw: string | null = null;
  try {
    raw = window.sessionStorage.getItem(REAUTH_RETURN_PATH_KEY);
    window.sessionStorage.removeItem(REAUTH_RETURN_PATH_KEY);
  } catch {
    return "/";
  }
  if (!raw) return "/";
  try {
    const record = JSON.parse(raw) as Partial<ReauthReturnPathRecord>;
    if (record.userId !== userId.trim()) return "/";
    return privateRelativePath(record.path) ?? "/";
  } catch {
    return "/";
  }
}

/**
 * Where a sign-in goes on: the place the address opened now names — the one
 * the sign-in side's own address names after "next", the private address the
 * person opened while signed out (a page, an app's place), the page a device
 * code's link names (initialAuthEntry.ts), or the one a provider's sign-in
 * left from, which the screen showed — as a link opened before signing in
 * keeps its place; else the address a renewed sign-in left, else home. The
 * place a renewed sign-in left is read once and goes either way: one the
 * server ended at the messenger took a device link that named a page back to
 * the messenger.
 */
export function signInReturnPath(userId: string) {
  const returned = consumeReauthReturnPath(userId);
  const departed = providerDeparture;
  providerDeparture = null;
  if (typeof window === "undefined") return returned;
  const named = nextNamedAt(window.location.pathname, window.location.search);
  if (named) return privateRelativePath(named) ?? returned;
  return shownPlace() ?? departed ?? returned;
}
