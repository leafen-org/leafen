// A reload the app asks for — a new build's "새로고침", one made at rest —
// comes back where the person was: what is open over the page (the settings
// window and its section) tells this before the page goes, and opens again
// once it is back (2026-11-05: the settings window closed and left the person
// on the last page). A reload of the person's own is left as the browser's.
// The app's files that failed in this page are fetched first, or a new load
// may meet them failed still (failedAppFiles.ts).
//
// A place is one account's: another account's page opened meanwhile — signing
// out of it asks there and comes back — leaves it where it is, for the account
// it was kept for to take. Taken by the page it only passed through, the
// settings window opened there as that account's own, over the question asked
// there when its code came after the question.
import { loadSession } from "./authSessionStore";
import { fetchFailedAppFilesAgain } from "./failedAppFiles";

const KEEP_EVENT = "leafen:keep-place-through-reload";
const KEPT_KEY = "leafen.keptPlace";
// The account a place was kept for, beside what was kept ("" on the sign-in screen).
const KEPT_FOR = "account";

// Whose place is being kept, while what is open tells it.
let keptFor = "";

function tellToKeep(account: string) {
  keptFor = account;
  window.dispatchEvent(new Event(KEEP_EVENT));
}

function keptPlace(): Record<string, unknown> {
  return (JSON.parse(window.sessionStorage.getItem(KEPT_KEY) ?? "null") ?? {}) as Record<string, unknown>;
}

const accountHere = () => loadSession()?.user.id ?? "";

/** Reloads the page, keeping what is open over it. */
export function reloadKeepingPlace() {
  void fetchFailedAppFilesAgain().then(() => {
    tellToKeep(accountHere());
    window.location.reload();
  });
}

/**
 * Keeps what is open over the page as the app leaves it to come back on its
 * own — signing out of another account goes to that account's page, here or
 * on its server, and returns — so the page comes back as a reload the app
 * asks for does: pressed in the settings window, the settings open again.
 * It is kept for `account`, the one signed in here unless said.
 * What it kept is answered, for a trip to another site to carry back
 * (tripRecord.ts, putBackKeptPlace).
 */
export function keepPlaceThroughLeave(account = accountHere()): Record<string, unknown> | null {
  tellToKeep(account);
  try {
    return JSON.parse(window.sessionStorage.getItem(KEPT_KEY) ?? "null") as Record<string, unknown> | null;
  } catch {
    return null;
  }
}

/**
 * Puts back what was open over the page when it left for another site, as
 * that trip carried it: the page comes back with that, not with what the
 * tab's session storage may show of an earlier leave. With nothing given, a
 * place still kept is let go.
 */
export function putBackKeptPlace(kept: Record<string, unknown> | null | undefined): void {
  try {
    if (kept && typeof kept === "object" && Object.keys(kept).length) window.sessionStorage.setItem(KEPT_KEY, JSON.stringify(kept));
    else window.sessionStorage.removeItem(KEPT_KEY);
  } catch {
    // No session storage: the page comes back as a reload's would.
  }
}

/**
 * What is open over the page and where it is read, by the session storage name it comes back by, for the app's window to
 * keep as its tab rests (components/auth/useTabRests.ts); null for nothing.
 */
export function placeToComeBack(): Record<string, string> | null {
  tellToKeep(accountHere());
  const kept = window.sessionStorage.getItem(KEPT_KEY);
  return kept === null ? null : { [KEPT_KEY]: kept };
}

/** Keeps a value under a name while the app reloads itself. */
export function onReloadKeepingPlace(name: string, value: () => unknown): () => void {
  const keep = () => {
    const current = value();
    if (current === null || current === undefined) return;
    try {
      const before = keptPlace();
      const kept: Record<string, unknown> = before[KEPT_FOR] === keptFor ? before : { [KEPT_FOR]: keptFor };
      kept[name] = current;
      window.sessionStorage.setItem(KEPT_KEY, JSON.stringify(kept));
    } catch {
      // No session storage: the page comes back as a reload's would.
    }
  };
  window.addEventListener(KEEP_EVENT, keep);
  return () => window.removeEventListener(KEEP_EVENT, keep);
}

/** Takes what was kept under a name through the last reload, once; another account's place is left for it. */
export function takeKeptPlace<T>(name: string): T | null {
  try {
    const kept = keptPlace(), account = accountHere();
    if (!(name in kept) || (account && kept[KEPT_FOR] && kept[KEPT_FOR] !== account)) return null;
    const value = kept[name] as T;
    delete kept[name];
    if (Object.keys(kept).some((other) => other !== KEPT_FOR)) window.sessionStorage.setItem(KEPT_KEY, JSON.stringify(kept));
    else window.sessionStorage.removeItem(KEPT_KEY);
    return value;
  } catch {
    return null;
  }
}
