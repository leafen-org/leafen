import type { Session } from "@/types";
import { markedSignIn, markSignIn, signedOutByHand } from "../../../shared-web/src/signedOutByHand";
import { serverDataChangedFor } from "./dataEpoch";

export { markSignedOutByHand, signedOutByHand } from "../../../shared-web/src/signedOutByHand";

// A sign-out the person asked for keeps no place to come back to
// (reauthReturnPath.ts; shared-web signedOutByHand.ts has its mark). A sign-in
// that ended by itself comes back where it was, as the sign-in screen says.
//
// A sign-in the server no longer takes is said on the sign-in screen of every
// tab that held it, not only the one whose request learned it: that tab marks
// it as the stored sign-in goes, and the tabs following the stored sign-in
// away read the mark (App.tsx). A sign-out asked for, here or in another tab,
// says nothing, as above.
const SIGNED_OUT_BY_SERVER_KEY = "leafen:auth:signed-out-by-server";

/** The server ended this sign-in: the person's other tabs that held it say so as they follow it away. */
export function markSignedOutByServer(session: Session, dataChanged = false) {
  markSignIn(SIGNED_OUT_BY_SERVER_KEY, session, dataChanged ? { dataChanged: true } : {});
}

/**
 * How the server ended a sign-in, as the sign-in screen says it: the account
 * it was, which the screen names with its server (EndedSignInPlace.tsx), and
 * whether it ended with the server's data (`restored`, lib/dataEpoch.ts
 * serverDataChangedFor); false when it didn't end by itself.
 */
export type SessionEndedBy = false | { restored: boolean; name: string; email: string };

/** A sign-in the server ended, as the sign-in screen names it. */
export function endedSignIn(session: Session, restored = false): SessionEndedBy {
  return { restored, name: session.user.name ?? "", email: session.user.email ?? "" };
}

/** How the server just ended this sign-in, seen from this tab or another, the person not signing out of it themselves. */
export function signedOutByServer(session: Session): SessionEndedBy {
  const kept = signedOutByHand(session) ? null : markedSignIn(SIGNED_OUT_BY_SERVER_KEY, session);
  return kept ? endedSignIn(session, kept.dataChanged === true) : false;
}

/**
 * Marks a sign-in the server no longer takes as ended by it, with whether
 * the server's data changed with it, and answers how the sign-in screen says
 * so — every screen that holds a sign-in the server may end says it alike.
 */
export async function markEndedByServer(session: Session): Promise<SessionEndedBy> {
  const dataChanged = await serverDataChangedFor(session.user.id);
  markSignedOutByServer(session, dataChanged);
  return endedSignIn(session, dataChanged);
}
