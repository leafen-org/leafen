import type { Session } from "@/types";
import { otherSessionsIn, sessionFromStored } from "./authSessionStore";

// The sign-ins the app keeps for one server, as one value: the account used
// there last, with the others signed in beside it, the one used before it at
// their end (authSessionStore.ts). These read such a value and say what it
// becomes when another account there is opened or signed out of from
// another server's window (profileSwitch.ts); a value they leave alone is
// undefined.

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

/**
 * One account there signed out of: the others stay, the one used before it
 * taking its place where it was the one used; null for none left.
 */
export function keptWithout(now: string | undefined, userId: string): {
  value: string | null | undefined; ended: Session | null; next: Session | null;
} {
  const held = sessionFromStored(now);
  if (!held) return { value: undefined, ended: null, next: null };
  const all = [...otherSessionsIn(held), { ...held, otherSessions: undefined }];
  const ended = all.find((session) => session.user.id === userId) ?? null;
  if (!ended) return { value: undefined, ended: null, next: null };
  const rest = all.filter((session) => session !== ended);
  const first = rest.at(-1) ?? null;
  const next = held.user.id === userId ? first : null;
  if (!first) return { value: null, ended, next };
  const beside = rest.slice(0, -1);
  return { value: JSON.stringify(beside.length ? { ...first, otherSessions: beside } : first), ended, next };
}
