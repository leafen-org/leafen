import { authErrorCodes, type AuthSession } from "@/authWire.generated";
import { onServerAnswersAgain } from "@/lib/serverAnswers";
import type { Session } from "@/types";
import { errorField } from "@/lib/errorField";
import type { SignOutWayBackAsk } from "@/lib/signOutWayBack";
import { keepSignInEnding, signInEndedThere } from "../../../shared-web/src/signInsEnding";
import { within } from "../../../shared-web/src/withinTime";

// How long the sign-in's end on the server waits for what goes before it. All of that ends with the sign-in there too
// (its push, its list keys), so a browser that doesn't answer — a push service, a worker — only goes without the word ahead.
const BEFORE_REVOKE_MS = 2_000;
// How long the sign-out waits for the changes let go of to be gone from this device.
const DISCARD_MS = 2_000;

/**
 * What sign-out asks about: unsynced changes found (a null count means they
 * could not be read), and — present only when it is a question — what the
 * account's way back in says (lib/signOutWayBack.ts). With neither, whether
 * to sign out at all: the sign-out's address opened with no press here
 * (components/auth/SignOutPage.tsx).
 */
export type PendingSignOut = { count: number | null; wayBack?: Exclude<SignOutWayBackAsk, null> };

/** An account as a question names it: by its person, with the address that tells two of one name apart. */
export const accountNamed = ({ name, email }: { name: string; email: string }): string => (name && email && name !== email ? `${name} (${email})` : email || name);

/** The open discard question: keep waiting, or discard and sign out. */
export type PendingSignOutPrompt = PendingSignOut & {
  onCancel(): void;
  onDiscard(): void;
};

export interface ServerSessionTransport {
  listAuthSessions(session: Session): Promise<AuthSession[]>;
  revokeAuthSession(session: Session, sessionId: string): Promise<void>;
}


// The server already refuses this token: the session is revoked, expired or
// its account is closed, so nothing is left open on the server.
function sessionAlreadyClosed(error: unknown): boolean {
  return errorField(error, "status") === 401
    && errorField(error, "code") === authErrorCodes.sessionInvalid;
}

function sessionNotFound(error: unknown): boolean {
  return errorField(error, "status") === 404
    && errorField(error, "code") === authErrorCodes.sessionNotFound;
}

// The notice that an account's server session stayed open (useProductSignOut)
// waits to be retried; another account's sign-in here closes it, as its
// retry is for a session this device no longer shows (2026-10-25: the notice
// stayed under the next account's screens for hours).
let openSessionNotice: { message: string; userId: string } | null = null;

/** Keeps that notice against the account it is about. */
export function keepOpenSessionNotice(message: string, userId: string) {
  openSessionNotice = { message, userId };
}

/** The open session was closed after all: nothing is left to tell. */
export function forgetOpenSessionNotice(userId: string) {
  if (openSessionNotice?.userId === userId) openSessionNotice = null;
}

/** Takes the notice's message when it is about an account other than the one now signed in. */
export function takeOtherAccountSessionNotice(userId: string): string | null {
  if (!openSessionNotice || openSessionNotice.userId === userId) return null;
  const { message } = openSessionNotice;
  openSessionNotice = null;
  return message;
}

/**
 * Revokes the server session this browser token belongs to, through the same
 * point revoke the account console uses. A session the server already refuses
 * counts as closed. Any other failure is thrown: the session may still be open,
 * and what ends it there, and nothing else, stays on this device till it is
 * (shared-web signInsEnding.ts): the next page sends it, the page that asked
 * closed or not.
 */
export async function revokeCurrentServerSession(
  transport: ServerSessionTransport,
  session: Session,
): Promise<void> {
  keepSignInEnding(session);
  await revokeServerSessionOf(transport, session);
  signInEndedThere(session);
}

async function revokeServerSessionOf(transport: ServerSessionTransport, session: Session): Promise<void> {
  const revoke = async (sessionId: string): Promise<boolean> => {
    try {
      await transport.revokeAuthSession(session, sessionId);
      return true;
    } catch (error) {
      if (sessionAlreadyClosed(error)) return true;
      if (sessionNotFound(error)) return false;
      throw error;
    }
  };
  if (session.sessionId && await revoke(session.sessionId)) return;
  // A stored session from before the identifier was returned finds its own
  // row through the list's current marker.
  let sessions: AuthSession[];
  try {
    sessions = await transport.listAuthSessions(session);
  } catch (error) {
    if (sessionAlreadyClosed(error)) return;
    throw error;
  }
  const current = sessions.find((item) => item.current);
  if (!current || !await revoke(current.id)) {
    throw new Error("The current server session could not be revoked.");
  }
}

export interface ProductSignOutSteps {
  /** Durable unsynced changes this device holds for the account. */
  readPendingCount(): Promise<number>;
  /**
   * Whether the account has no way back in without this window: every way an
   * account's sign-in ends here asks it, so one with none is never ended
   * without being told. Without this step only what is waiting asks.
   */
  readWayBack?(): Promise<SignOutWayBackAsk>;
  /** Drops those changes; only called after the person chose to discard. One that takes too long goes on behind the sign-out, and `told`, where the question said there were or may be some, what stays then goes later (shared-web changesLetGo.ts). */
  discardPending(told: boolean): Promise<void>;
  /** Server-side work that needs the token before it is revoked, which waits for it a while only. */
  beforeRevoke(): Promise<unknown>;
  revokeServerSession(): Promise<void>;
  /**
   * Forgets the session on this device and leaves the private route; given
   * the server's part, which settles once the session there is revoked or
   * left open, for what goes on to another page to wait on.
   */
  endLocalSession(server: Promise<unknown>): Promise<void> | void;
  onPending(pending: PendingSignOut): void;
  onDiscardFailed(error: unknown): void;
  /** The server session stayed open; retry revokes it again. */
  onServerSessionOpen(retry: () => Promise<void>): void;
  /** A session that stayed open was closed by a later try. */
  onServerSessionClosed?(): void;
}

/**
 * Sign-out asks before discarding durable unsynced changes, starts revoking
 * the server session while this device still holds the token, and then
 * forgets the session locally even when the server cannot be reached, so a
 * shared device is never left signed in. Nothing of it waits for good on what
 * the browser answers. A server session that stays open is reported with a
 * retry.
 */
export function createProductSignOut(steps: ProductSignOutSteps) {
  let settling = false;
  // A session left open is tried again by itself, when the server answers
  // and on a widening wait (2026-11-05: signed out offline, it stayed open
  // after the server was back until the person pressed retry).
  let retryTimer: ReturnType<typeof setTimeout> | undefined;
  let retryIn = 5_000;
  let unlisten: (() => void) | null = null;
  const stopRetrying = () => {
    if (retryTimer) clearTimeout(retryTimer);
    retryTimer = undefined;
    unlisten?.();
    unlisten = null;
    retryIn = 5_000;
  };
  const keepRetrying = () => {
    if (retryTimer) clearTimeout(retryTimer);
    retryTimer = setTimeout(() => void retryRevoke(), retryIn);
    retryIn = Math.min(60_000, retryIn * 2);
    unlisten ??= onServerAnswersAgain(() => void retryRevoke());
  };
  const retryRevoke = async (): Promise<void> => {
    if (retryTimer) clearTimeout(retryTimer);
    retryTimer = undefined;
    try {
      await steps.revokeServerSession();
      stopRetrying();
      steps.onServerSessionClosed?.();
    } catch {
      steps.onServerSessionOpen(retryRevoke);
      keepRetrying();
    }
  };

  // Whether the question asked last said something here would be lost.
  let told = false;
  const signOut = async (discard: boolean) => {
    const server = (async () => {
      await within(steps.beforeRevoke(), BEFORE_REVOKE_MS, "What goes before logging out took too long.").catch(() => undefined);
      await steps.revokeServerSession();
    })();
    void server.catch(() => {
      steps.onServerSessionOpen(retryRevoke);
      keepRetrying();
    });
    if (discard) {
      try {
        await within(steps.discardPending(told), DISCARD_MS, "The changes let go of didn't go in time.");
      } catch (error) {
        steps.onDiscardFailed(error);
      }
    }
    await steps.endLocalSession(server);
  };

  return {
    /**
     * Signs out at once when nothing is waiting and the account has a way
     * back in; otherwise asks first, once, with both. With `ask` it asks
     * either way: nobody pressed "로그아웃" here for it.
     */
    async request(ask = false): Promise<void> {
      if (settling) return;
      settling = true;
      try {
        const [count, wayBack] = await Promise.all([
          // Unknown is never treated as empty.
          steps.readPendingCount().catch(() => null),
          steps.readWayBack?.().catch(() => null) ?? null,
        ]);
        if (count !== 0 || wayBack || ask) {
          told = count !== 0;
          steps.onPending(wayBack ? { count, wayBack } : { count });
          return;
        }
        await signOut(false);
      } finally {
        settling = false;
      }
    },
    /** The person chose to discard the listed changes and sign out. */
    async discardAndSignOut(): Promise<void> {
      if (settling) return;
      settling = true;
      try {
        await signOut(true);
      } finally {
        settling = false;
      }
    },
  };
}
