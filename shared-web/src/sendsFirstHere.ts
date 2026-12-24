// The cookie by which the server's earlier address answers this browser as
// before while it sends what it keeps there (sendsFirst.ts;
// internal/app/address_handoff_sends_first.go reads and writes it too): it
// names the address, as one name's cookies go to its every port.
import { inAppWindow } from "./appWindow";

const COOKIE = "leafen-sends-first";
const GOES = "go";
// How long after a page last said so; each look at what is left says it anew.
const SAYS_FOR_S = 30 * 60;
const GOES_FOR_S = 60;

const says = (value: string, seconds: number) => {
  document.cookie = `${COOKIE}=${value};path=/;samesite=strict;max-age=${seconds}${window.location.protocol === "https:" ? ";secure" : ""}`;
};

/** Has the earlier address answer this browser there, whole, for a while. */
export const answersHere = (): void => says(encodeURIComponent(window.location.origin), SAYS_FOR_S);

/** Has the page opened next go on to the new address, whatever is still here. */
export const goesOnNow = (): void => says(GOES, GOES_FOR_S);

/** Whether the earlier address answers this browser there now. */
export function sendsFirstHere(): boolean {
  return typeof document !== "undefined" && !inAppWindow()
    && document.cookie.split("; ").includes(`${COOKIE}=${encodeURIComponent(window.location.origin)}`);
}

/** What the page that sends a browser on from an earlier address noted that it left there: whose, by their IDs; or the Leafen app, of what it couldn't bring along itself (writtenCarried.ts). */
export type LeftNote = { from: string; users: string[]; app: boolean };
export const LEFT_NOTE = "leafen:left-at-earlier";

export function leftNoted(): LeftNote | null {
  try {
    const note = JSON.parse(window.localStorage.getItem(LEFT_NOTE) ?? "null") as Partial<LeftNote> | null;
    return typeof note?.from === "string" && Array.isArray(note.users) && note.users.length ? { from: note.from, users: note.users.map(String), app: note.app === true } : null;
  } catch {
    return null;
  }
}

/** Forgets it, as its person put the line away. */
export function forgetLeft(): void {
  try {
    window.localStorage.removeItem(LEFT_NOTE);
  } catch {
    // Nothing was kept.
  }
}
