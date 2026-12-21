// Whose a piece of work is. Every app and tab of this browser shares one
// sign-in, which another tab may change while this page is in the middle of
// something: files going up, many items moved, what was changed without the
// server being sent. What one person began goes to the drive as them or not
// at all: the work keeps who began it, and each request of it takes the
// sign-in to go with from here, which is refused once it is someone else's.
import type { Session } from "@leafen/shared-web/authWire.generated";
import { loadSession } from "@leafen/shared-web/authSessionStore";
import { ApiError } from "./refusals";

const CHANGED = "signInChanged";

/** The account signed in now, "" for none: who begins what is begun here. */
export const personNow = (): string => loadSession()?.user.id ?? "";

/** The sign-in to send a request of a person's work with, its token as it is held now; someone else signed in, the request doesn't go. */
export function signInOf(person: string): Session {
  const session = loadSession();
  if (!session || session.user.id !== person) throw new ApiError(401, CHANGED, "Someone else is signed in by now.");
  return session;
}

/** Whether work stopped as someone else signed in. */
export const signInChanged = (error: unknown): boolean => error instanceof ApiError && error.reason === CHANGED;

/** What of someone's work stopped as another signed in: files not uploaded, items an action left as they were. */
export type Stopped = { files: number; items: number };

// How much stopped, till it is told; and who hears it, on whose screen.
const stopped: Stopped = { files: 0, items: 0 };
let hears: { person: string; told: (what: Stopped) => void } | null = null;

function tellStopped() {
  if (!(stopped.files || stopped.items) || document.hidden || !hears || hears.person !== personNow()) return;
  const what = { ...stopped };
  Object.assign(stopped, { files: 0, items: 0 });
  hears.told(what);
}
// Someone else mostly signs in in another tab, over this one: it is told as this one is looked at again.
document.addEventListener("visibilitychange", tellStopped);

/** Counts what stopped as the sign-in changed, told on the next screen of whoever is signed in, with nothing of it but how much. */
export function workStopped(what: Partial<Stopped>): void {
  stopped.files += what.files ?? 0;
  stopped.items += what.items ?? 0;
  tellStopped();
}

/** Has the screen of the person signed in now told how much stopped as the sign-in changed; returns the way to stop. */
export function hearStopped(told: (what: Stopped) => void): () => void {
  const mine = { person: personNow(), told };
  hears = mine;
  tellStopped();
  return () => void (hears === mine && (hears = null));
}
