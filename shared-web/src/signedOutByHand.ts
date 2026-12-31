// A sign-out the person asked for, in this tab or another of theirs, told from
// a sign-in that ended by itself — the server no longer takes it, the device
// was signed out from another. Another tab learns the sign-out was asked for
// from this mark, as its session goes with it.
//
// Each mark names the sign-in that ended and is read only for it: a new
// sign-in the server ends seconds after a sign-out by hand ended the one
// before is said and keeps its place (2026-11-21: another device ended a
// sign-in made 1.5 s after signing out by hand, and the sign-in screen said
// nothing and opened the start page).
import type { Session } from "./authWire.generated";
import { tokenSessionId } from "./signInTokens";

const SIGNED_OUT_BY_HAND_KEY = "leafen:auth:signed-out-by-hand";
const MARK_MS = 10_000;

/** The sign-in a mark names: the person and their server sign-in, which a renewed token keeps. */
function signInOf(session: Session) {
  return { userId: session.user.id.trim(), signIn: tokenSessionId(session.token) || session.sessionId || "" };
}

/** Marks a sign-in as ended, for the person's other tabs that held it. */
export function markSignIn(key: string, session: Session, more: Record<string, unknown> = {}) {
  if (typeof window === "undefined") return;
  try {
    window.localStorage.setItem(key, JSON.stringify({ ...signInOf(session), ...more, at: Date.now() }));
  } catch {
    // Without storage the other tabs go to the sign-in screen as for a sign-in that ended by itself, or without the reason.
  }
}

export type SignInMark = { userId?: unknown; signIn?: unknown; at?: unknown; dataChanged?: unknown };

/** The mark of this very sign-in, where one was made just now. */
export function markedSignIn(key: string, session: Session): SignInMark | null {
  if (typeof window === "undefined") return null;
  try {
    const kept = JSON.parse(window.localStorage.getItem(key) ?? "null") as SignInMark | null;
    const { userId, signIn } = signInOf(session);
    return kept?.userId === userId && (kept.signIn ?? "") === signIn && typeof kept.at === "number" && Date.now() - kept.at < MARK_MS
      ? kept : null;
  } catch {
    return null;
  }
}

/** The person signed out of this sign-in on purpose, which their other tabs that held it learn. */
export function markSignedOutByHand(session: Session) {
  markSignIn(SIGNED_OUT_BY_HAND_KEY, session);
}

/** Whether the person just signed out of this sign-in on purpose, in this tab or another. */
export function signedOutByHand(session: Session): boolean {
  return markedSignIn(SIGNED_OUT_BY_HAND_KEY, session) !== null;
}
