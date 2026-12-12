// A reload the app asks for — a new build's "새로고침", one made at rest —
// comes back where the person was: what is open over the page (the settings
// window and its section) tells this before the page goes, and opens again
// once it is back (2026-11-05: the settings window closed and left the person
// on the last page). A reload of the person's own is left as the browser's.
// The app's files that failed in this page are fetched first, or a new load
// may meet them failed still (failedAppFiles.ts).
import { fetchFailedAppFilesAgain } from "./failedAppFiles";

const KEEP_EVENT = "leafen:keep-place-through-reload";
const KEPT_KEY = "leafen.keptPlace";

/** Reloads the page, keeping what is open over it. */
export function reloadKeepingPlace() {
  void fetchFailedAppFilesAgain().then(() => {
    window.dispatchEvent(new Event(KEEP_EVENT));
    window.location.reload();
  });
}

/**
 * Keeps what is open over the page as the app leaves it to come back on its
 * own — signing out of another account goes to that account's page, here or
 * on its server, and returns — so the page comes back as a reload the app
 * asks for does: pressed in the settings window, the settings open again.
 * What it kept is answered, for a trip to another site to carry back
 * (tripRecord.ts, putBackKeptPlace).
 */
export function keepPlaceThroughLeave(): Record<string, unknown> | null {
  window.dispatchEvent(new Event(KEEP_EVENT));
  try {
    return JSON.parse(window.sessionStorage.getItem(KEPT_KEY) ?? "null") as Record<string, unknown> | null;
  } catch {
    return null;
  }
}

/**
 * Puts back what was open over the page when it left for another site, as
 * that trip carried it: the page comes back with that, not with what the
 * tab's session storage may show of an earlier leave.
 */
export function putBackKeptPlace(kept: Record<string, unknown> | null | undefined): void {
  try {
    if (kept && typeof kept === "object" && Object.keys(kept).length) window.sessionStorage.setItem(KEPT_KEY, JSON.stringify(kept));
    else window.sessionStorage.removeItem(KEPT_KEY);
  } catch {
    // No session storage: the page comes back as a reload's would.
  }
}

/** Keeps a value under a name while the app reloads itself. */
export function onReloadKeepingPlace(name: string, value: () => unknown): () => void {
  const keep = () => {
    const current = value();
    if (current === null || current === undefined) return;
    try {
      const kept = JSON.parse(window.sessionStorage.getItem(KEPT_KEY) ?? "{}") as Record<string, unknown>;
      kept[name] = current;
      window.sessionStorage.setItem(KEPT_KEY, JSON.stringify(kept));
    } catch {
      // No session storage: the page comes back as a reload's would.
    }
  };
  window.addEventListener(KEEP_EVENT, keep);
  return () => window.removeEventListener(KEEP_EVENT, keep);
}

/** Takes what was kept under a name through the last reload, once. */
export function takeKeptPlace<T>(name: string): T | null {
  try {
    const kept = JSON.parse(window.sessionStorage.getItem(KEPT_KEY) ?? "{}") as Record<string, unknown>;
    if (!(name in kept)) return null;
    const value = kept[name] as T;
    delete kept[name];
    if (Object.keys(kept).length) window.sessionStorage.setItem(KEPT_KEY, JSON.stringify(kept));
    else window.sessionStorage.removeItem(KEPT_KEY);
    return value;
  } catch {
    return null;
  }
}
