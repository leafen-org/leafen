import { useEffect, useLayoutEffect, useRef } from "react";
import { ProductLoadingScreen } from "@/components/loading/ProductLoadingScreen";
import { useNativeSyncStatus } from "@/components/product/useNativeSyncStatus";
import { useProductSignOut } from "@/components/product/useProductSignOut";
import { SidebarPendingSignOut } from "@/components/sidebar/SidebarPendingSignOut";
import { readUnsyncedDeviceChangeCount } from "@/lib/deviceSignOutData";
import { resetDocumentChrome } from "@/lib/documentChrome";
import type { NativePageMutationBrowser } from "@/lib/nativePageMutationBrowser";
import { signOutAskedIn, signOutComesBackTo, signOutStaysAt } from "@/lib/reauthReturnPath";
import { serverAway } from "@/lib/serverAnswers";
import { takeSignOutFrom, type SignOutFrom } from "@/lib/signOutFrom";
import { signingOutInTurn } from "@/lib/signOutTurns";
import type { Session } from "@/types";
import { takeSignOutPressed } from "./commonSignIn";
import { accountNamed } from "@/lib/productSignOut";
import { diskWaitsFor } from "../../../../shared-web/src/writtenHere";

// How long what waits on this device is given to go to the server before the
// sign-out counts it.
const SEND_FIRST_MS = 5_000;
const COUNT_AGAIN_MS = 400;
// A disk that kept this page waiting its whole while for the sign-ins says no sooner what waits to be sent.
const DISK_ANSWERS_MS = 1_000;

const wait = (ms: number) => new Promise<void>((resolve) => { window.setTimeout(resolve, ms); });
const nothingToRefresh = async () => undefined;
// No control here opened the question, so none takes the focus back.
const noOpener = { current: null };

/**
 * The sign-out's own address (/logout, commonSignIn.ts), where every app
 * beside the documents signs this browser's account out: the documents' own
 * sign-out (useProductSignOut.ts), the one a press of their menu's
 * "로그아웃" is, with nothing of the pages drawn. It goes at once when the
 * press was made in an app here; opened any other way — a link on another
 * site or in someone's message, the address typed or opened again — it asks
 * first, naming the account. What waits here unsent goes to the server
 * first, as it would while the pages are open, so a change only this fresh
 * page had no time to send isn't asked about; what still waits is, and so
 * is what a browser that doesn't answer can't tell.
 */
export function SignOutPage({ session, onSession, outbox }: {
  session: Session;
  onSession(session: Session | null): void;
  outbox: NativePageMutationBrowser<unknown>;
}) {
  useLayoutEffect(() => resetDocumentChrome(), []);
  const { service } = useNativeSyncStatus({ blocked: false, mutationOutbox: outbox, onStatus: () => undefined, refresh: nothingToRefresh, session });
  const { pendingSignOut, requestSignOutComingBackTo, requestSignOutInTurn } = useProductSignOut({
    flushPending: () => service.flushAllPending(), mutationOutbox: outbox, onSession, resetBootstrap: () => undefined, session,
  });
  const requestSignOut = useRef(requestSignOutComingBackTo);
  requestSignOut.current = requestSignOutComingBackTo;
  const inTurn = useRef(requestSignOutInTurn);
  inTurn.current = requestSignOutInTurn;
  const asked = useRef<{ turn: boolean; press: boolean; place: string | null; stays: string | null; tab: string; from: SignOutFrom | null } | null>(null);
  // Asked as the address opens, and again for the session taken anew with a
  // changed name (useSessionProfileSync.ts), whose outbox takes this one's place.
  useEffect(() => {
    asked.current ??= { turn: signingOutInTurn(), press: takeSignOutPressed(), place: signOutComesBackTo(), stays: signOutStaysAt(), tab: signOutAskedIn(), from: takeSignOutFrom() };
    const { turn, press, place, stays, tab, from } = asked.current;
    const until = Date.now() + SEND_FIRST_MS;
    let current = true;
    const waits = async () => await outbox.readPendingCount() > 0 || await readUnsyncedDeviceChangeCount(session, { unseenOnly: true }) > 0;
    const sendFirst = async () => {
      await service.flushAllPending().catch(() => undefined);
      while (current && Date.now() < until && !serverAway() && await waits().catch(() => false)) await wait(COUNT_AGAIN_MS);
    };
    void (async () => {
      if (diskWaitsFor() > DISK_ANSWERS_MS) await Promise.race([sendFirst(), wait(SEND_FIRST_MS)]);
      if (!current) return;
      if (turn && press) inTurn.current();
      else requestSignOut.current(place, !press, stays, tab, from);
    })();
    return () => { current = false; };
  }, [outbox, service, session]);
  return <>
    <ProductLoadingScreen source="workspace" />
    {pendingSignOut ? <SidebarPendingSignOut besidePages pending={pendingSignOut} account={accountNamed(session.user)} returnFocusRef={noOpener} /> : null}
  </>;
}
