// The names a page keeps its sign-ins under (authSessionStore.ts), and the sign-in a packaged client keeps in the page's
// storage for another server profile.
import type { Session } from "./authWire.generated";
import { serverScopedNameFor } from "./serverOrigin";
import { signInsOffDisk } from "./signInsOnDisk";

export const SESSION_KEY = "leafen:v2:session";
export const OTHER_SESSIONS_KEY = "leafen:v2:other-sessions";

/**
 * Another server profile's sign-in a packaged client keeps in the page's
 * storage, as that server's own page would, or null.
 */
export function storedSessionOf(identity: string): Session | null {
  try {
    const value = localStorage.getItem(serverScopedNameFor(SESSION_KEY, identity));
    return value ? (JSON.parse(value) as Session) : null;
  } catch {
    return null;
  }
}

/** Forgets another server profile's sign-in kept in the page's storage. */
export function forgetSessionOf(identity: string): void {
  try {
    localStorage.removeItem(serverScopedNameFor(SESSION_KEY, identity));
  } catch {
    // Nothing kept there to forget.
  }
  void signInsOffDisk(serverScopedNameFor(SESSION_KEY, identity));
}
