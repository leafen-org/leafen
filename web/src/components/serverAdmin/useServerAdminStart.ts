import { useCallback, useEffect, useState } from "react";
import type { useAdministratorAccess } from "@/components/product/useAdministratorAccess";
import { retryWhenServerMayAnswer } from "@/lib/serverReach";
import { onServerSettingsChanged } from "@/lib/serverSettingsEvents";
import type { Session } from "@/types";

// How long the page's frame waits for what it needs to know before it says
// the server hasn't answered, with a way to ask again — as the settings
// window's list waited for its server sections before it opened without them.
export const SERVER_ADMIN_START_WAIT_MS = 3_000;

// A read whose server couldn't be reached, said as such (lib/settingsErrors.ts isServerUnreachable).
const UNREACHED = { code: "LEAFEN_TRANSPORT_UNAVAILABLE" };

/**
 * What the server management page reads before it knows its sections: the
 * account's administration (useAdministratorAccess) and, for one who isn't
 * its administrator, whether they keep an SSO connection. A read that fails
 * is no answer: it doesn't read as "not yours" (2026-12-12: the page waited on its empty
 * frame for good, and a connection's administrator whose first read failed
 * found no page until they signed in again). The page says the failure, or,
 * a few seconds on, that the server hasn't answered, with a way to read again
 * (retry), which reads at once what failed or still waits.
 */
export function useServerAdminStart(session: Session, administrator: ReturnType<typeof useAdministratorAccess>,
  serverSignInReach: ((session: Session, again?: boolean) => Promise<boolean>) | undefined) {
  const [attempt, setAttempt] = useState(0);
  // One who administers an SSO connection, not the server, has its section
  // and its managed people here: asked once the server says they aren't its administrator.
  const [ssoAdministrator, setSSOAdministrator] = useState<boolean | null>(null);
  const [ssoFailure, setSSOFailure] = useState<unknown>(null);
  useEffect(() => {
    if (!administrator.known || administrator.settings || !serverSignInReach || ssoAdministrator !== null) return undefined;
    let live = true;
    serverSignInReach(session).then((reached) => { if (live) { setSSOFailure(null); setSSOAdministrator(reached); } },
      (cause: unknown) => { if (live) setSSOFailure(cause ?? UNREACHED); });
    return () => { live = false; };
  }, [administrator.known, administrator.settings, serverSignInReach, session, attempt, ssoAdministrator]);
  // It is asked again as the server's settings change elsewhere — another
  // administrator made them a connection's administrator or no longer one,
  // which their change socket says too (server_settings_follow.go) — and the
  // page shows or drops the section; a read that fails keeps what it shows.
  const asksAgain = administrator.known && !administrator.settings && serverSignInReach !== undefined;
  useEffect(() => {
    if (!asksAgain || !serverSignInReach) return undefined;
    let live = true;
    const stop = onServerSettingsChanged(() => {
      serverSignInReach(session, true).then((reached) => { if (live) setSSOAdministrator(reached); }, () => undefined);
    });
    return () => { live = false; stop(); };
  }, [asksAgain, serverSignInReach, session]);

  // What failed is read again once the server may answer, as the account's
  // administration is (useAdministratorAccess): the failure's words promise it.
  const reReadable = ssoFailure !== null;
  useEffect(() => reReadable ? retryWhenServerMayAnswer(() => setAttempt((current) => current + 1)) : undefined, [reReadable]);

  // The wait is counted from the page's opening, and again from each press
  // to read again, which turns the page back to its waiting frame at once.
  const [asked, setAsked] = useState(0);
  const [waitOver, setWaitOver] = useState(false);
  useEffect(() => {
    setWaitOver(false);
    const timer = window.setTimeout(() => setWaitOver(true), SERVER_ADMIN_START_WAIT_MS);
    return () => window.clearTimeout(timer);
  }, [asked]);

  const ready = administrator.known && (administrator.settings !== null || !serverSignInReach || ssoAdministrator !== null);
  const failure = ready ? null : administrator.failure ?? ssoFailure;
  const retry = useCallback(() => {
    administrator.retry();
    setSSOFailure(null);
    setAsked((current) => current + 1);
    setAttempt((current) => current + 1);
  }, [administrator]);
  return { ready, ssoAdministrator, failure, unanswered: !ready && failure === null && waitOver, retry };
}
