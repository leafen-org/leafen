import { addressReach } from "../../../../shared-web/src/addressReach";
import { openInAppLink } from "@/lib/openInApp";
import { loadSession } from "@/lib/authSessionStore";

// Taking what a link gives starts at the taker's own Leafen, which this page doesn't know: they write its address, and it
// opens with the link after a "#", which no server on the way is told (docs of the link: internal/app/take_links.go).

const KEPT = "leafen:take-to";

/** A Leafen's address as someone writes it, "leafen.example.com" or "10.0.0.5:8090", as an origin; "" for what is none. */
export function leafenOrigin(typed: string): string {
  const said = typed.trim();
  if (!said || /\s/u.test(said)) return "";
  const named = /^[a-z][a-z0-9+.-]*:\/\//iu.test(said);
  try {
    // One this computer or this network alone opens has no certificate, mostly.
    const at = new URL(named ? said : `https://${said}`), near = !named && addressReach(at.origin) !== "" && !at.hostname.endsWith(".ts.net");
    if (!/^https?:$/u.test(at.protocol) || !at.hostname) return "";
    return near ? new URL(`http://${said}`).origin : at.origin;
  } catch {
    return "";
  }
}

/** Where a Leafen at an address brings the link in. */
export const bringAddress = (origin: string, link: string) => `${origin}/#bring=${encodeURIComponent(link)}`;
/** The same in the Leafen app. */
export const bringInApp = (origin: string, link: string) => openInAppLink(bringAddress(origin, link));

/** The address remembered in this browser, else this server's own for someone signed in here, but where another is asked for. */
export function knownLeafen(elsewhere: boolean): string {
  try {
    const kept = window.localStorage.getItem(KEPT);
    if (kept) return kept;
  } catch {
    // Nothing is remembered where the browser keeps nothing.
  }
  return !elsewhere && loadSession() ? window.location.origin : "";
}

/** Whether one is remembered. */
export function leafenKept(): boolean {
  try {
    return Boolean(window.localStorage.getItem(KEPT));
  } catch {
    return false;
  }
}

/** Remembers an address in this browser, or, "", forgets it. */
export function keepLeafen(origin: string): void {
  try {
    if (origin) window.localStorage.setItem(KEPT, origin);
    else window.localStorage.removeItem(KEPT);
  } catch {
    // Asked again the next time.
  }
}
