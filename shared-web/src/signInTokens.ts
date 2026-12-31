// What a sign-in held here is: one stored read back, its token's claims — the sign-in it belongs to and its
// generation, the next at each renewal — and whether two held are the same sign-in (authSessionStore.ts keeps them).
import type { Session } from "./authWire.generated";

/** A stored sign-in, or null for what isn't one. */
export function sessionFromStored(value: string | null | undefined): Session | null {
  try {
    const session = value ? JSON.parse(value) as Session : null;
    return session && typeof session.token === "string" && typeof session.user?.id === "string" ? session : null;
  } catch {
    return null;
  }
}

// A token's claims: the sign-in it belongs to and its generation, the next at each renewal (0 from before those).
function tokenClaims(token: string | undefined): { sessionId?: unknown; tokenGeneration?: unknown; server?: unknown } {
  try {
    return JSON.parse(atob(((token ?? "").split(".")[1] ?? "").replace(/-/g, "+").replace(/_/g, "/"))) ?? {};
  } catch {
    return {};
  }
}
export const tokenGeneration = (token: string | undefined) => Number(tokenClaims(token).tokenGeneration) || 0;

/** The sign-in a token belongs to (its session claim), or "" for none. */
export function tokenSessionId(token: string | undefined): string {
  const { sessionId } = tokenClaims(token);
  return typeof sessionId === "string" ? sessionId : "";
}

/** The server that gave a token (its mark, internal/app/server_mark.go), or "" for one that names none: from before marks, or no sign-in's. */
export function tokenServer(token: string | undefined): string {
  const { server } = tokenClaims(token);
  return typeof server === "string" ? server : "";
}

export function sameSignIn(next: Partial<Session> | null, session: Session): boolean {
  const signIn = tokenSessionId(session.token);
  return Boolean(next?.token) && next?.user?.id === session.user.id && signIn !== "" && tokenSessionId(next?.token) === signIn;
}

/** Whether two held credentials belong to the same server sign-in. */
export function sameSessionSignIn(left: Session | null, right: Session | null): boolean {
  return Boolean(left && right && left.user.id === right.user.id
    && (left.token === right.token || sameSignIn(left, right)));
}
