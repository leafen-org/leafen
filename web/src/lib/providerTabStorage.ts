import { keepForTrip, takeFromTrip } from "./tripRecord";

// A sign-in through a provider (Google, OIDC, a company's SAML) is a trip to
// another site and back, and Chrome may open the page coming back with this
// tab's session storage as another of the tab's pages last saw it
// (tripRecord.ts): what the sign-in screen kept for after the sign-in —
// another server's page asking to see this one's list, an account being
// added, the language carried for it — was not there (2026-12-11, B's
// sign-in screen through a provider on a third site: at two returns of
// five another server's request was gone, and the person signed in to no
// question). The tab's storage as the page leaves goes with the trip, under
// a state the sign-in's place carries there and back (the server hands the
// place back on the return address, internal/app/auth_provider_place.go),
// and the page that comes back puts it back before anything reads it:
// public/theme-init.js, which every page runs before any of the app's code,
// reads the record this keeps, by its name, its state and its hour.

export const PROVIDER_RETURN_PATHS = new Set(["/auth/callback", "/auth/saml/callback"]);
export const PROVIDER_PLACE_PARAM = "place";

// The record's kind, which public/theme-init.js reads back by.
const TRIP = "provider-sign-in";
const TRIP_PARAM = "trip";
// The trip's state at the end of the place's query, put there by placeWithTrip (and read so by public/theme-init.js).
const TRIP_AT_END = /[?&]trip=([0-9a-f]{36})$/u;
// The longest place the server keeps (auth_provider_place.go): a longer one goes as it is, with no trip.
const MAX_PLACE_BYTES = 1024;

function tabStorage(): Storage | null {
  try {
    return globalThis.sessionStorage ?? null;
  } catch {
    return null;
  }
}

/** The address this load came to when it is a provider's return, else null. */
export function providerReturnLoad(): URL | null {
  if (typeof window === "undefined") return null;
  // Where the page loaded, which a refused return has already left (initialAuthEntry.ts).
  let loaded: URL | null = null;
  try {
    const entry = window.performance?.getEntriesByType?.("navigation")[0];
    if (entry?.name) loaded = new URL(entry.name);
  } catch {
    loaded = null;
  }
  try {
    // The address bar's, then.
    loaded ??= new URL(`${window.location.pathname}${window.location.search}`, "https://leafen.invalid");
  } catch {
    return null;
  }
  return PROVIDER_RETURN_PATHS.has(loaded.pathname) ? loaded : null;
}

/** A place as the sign-in's return hands it back: the place itself, and the trip's state it carried ("" if none). */
export function placeAndTrip(value: string | null | undefined): { place: string | null; trip: string } {
  if (typeof value !== "string") return { place: null, trip: "" };
  const hashAt = value.indexOf("#");
  const address = hashAt < 0 ? value : value.slice(0, hashAt);
  const found = TRIP_AT_END.exec(address);
  if (!found) return { place: value, trip: "" };
  return { place: `${address.slice(0, found.index)}${hashAt < 0 ? "" : value.slice(hashAt)}`, trip: found[1] ?? "" };
}

function placeWithTrip(place: string, state: string): string {
  const hashAt = place.indexOf("#");
  const address = hashAt < 0 ? place : place.slice(0, hashAt);
  return `${address}${address.includes("?") ? "&" : "?"}${TRIP_PARAM}=${state}${hashAt < 0 ? "" : place.slice(hashAt)}`;
}

function snapshotOf(storage: Storage): Record<string, string> {
  const kept: Record<string, string> = {};
  for (let index = 0; index < storage.length; index += 1) {
    const name = storage.key(index);
    const value = name === null ? null : storage.getItem(name);
    if (name !== null && value !== null) kept[name] = value;
  }
  return kept;
}

/**
 * Keeps this tab's storage for a provider's sign-in about to leave from
 * `place` (null: the sign-in screen names none), and gives the place to send
 * with it, the trip's state in it. `drop` forgets what was kept: the person
 * came back from the provider's page by the browser's Back, to this page as
 * it was.
 */
export function departForProvider(place: string | null): { place: string | null; drop: () => void } {
  const storage = tabStorage();
  const bytes = crypto.getRandomValues(new Uint8Array(18));
  const state = Array.from(bytes, (byte) => byte.toString(16).padStart(2, "0")).join("");
  const carried = placeWithTrip(place ?? "/", state);
  let local: Storage | null = null;
  try {
    local = globalThis.localStorage ?? null;
  } catch {
    local = null;
  }
  if (!storage || !local || new TextEncoder().encode(carried).length > MAX_PLACE_BYTES) return { place, drop: () => undefined };
  const keep = () => keepForTrip(TRIP, state, snapshotOf(storage));
  keep();
  // What the page still writes as it goes (its own pagehide work) goes too.
  const listens = typeof window !== "undefined" && typeof window.addEventListener === "function";
  if (listens) window.addEventListener("pagehide", keep);
  return {
    place: carried,
    drop: () => {
      if (listens) window.removeEventListener("pagehide", keep);
      takeFromTrip(TRIP, state);
    },
  };
}
