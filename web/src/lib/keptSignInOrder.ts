import { otherSessionsIn, sessionFromStored } from "./authSessionStore";

// The sign-ins the app keeps for one server, as one value: the account used
// there last, with the others signed in beside it, the one used before it at
// their end (authSessionStore.ts). This reads such a value and says what it
// becomes when another account there is opened from another server's window
// (profileSwitch.ts); a value it leaves alone is undefined.

/** Another account there made the one used: it comes first, the one before it at the end beside it. */
export function keptWithActive(now: string | undefined, userId: string): { value: string | undefined; found: boolean; usedLast: boolean } {
  const held = sessionFromStored(now);
  if (!held) return { value: undefined, found: false, usedLast: false };
  if (held.user.id === userId) return { value: undefined, found: true, usedLast: true };
  const others = otherSessionsIn(held);
  const target = others.find((other) => other.user.id === userId);
  if (!target) return { value: undefined, found: false, usedLast: false };
  const beside = [...others.filter((other) => other !== target), { ...held, otherSessions: undefined }];
  return { value: JSON.stringify({ ...target, otherSessions: beside }), found: true, usedLast: false };
}
