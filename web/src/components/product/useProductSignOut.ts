import { useEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import { clearSessionIfCurrent, loadSession, otherSessions, sameSessionSignIn } from "@/lib/authSessionStore";
import { leaveDesktopPush } from "@/lib/desktopPush";
import { countOutboxOf, forgetAccountOnDevice } from "@/lib/accountDeviceCopies";
import { countChangesLeavingDevice } from "@/lib/deviceSignOutData";
import { tellFilesNotComing } from "@/lib/filesNotComing";
import { letGoOfChanges } from "../../../../shared-web/src/changesLetGo";
import { unsentInServices } from "../../../../shared-web/src/keptByServices";
import { keepSignInEnding } from "../../../../shared-web/src/signInsEnding";
import { forgetKeptBefore } from "../../../../shared-web/src/writtenHere";
import { openInTab, underTabs, unsentInTabs } from "@/lib/windowTab";
import type { NativePageMutationBrowser } from "@/lib/nativePageMutationBrowser";
import {
  accountNamed,
  createProductSignOut,
  forgetOpenSessionNotice,
  keepOpenSessionNotice,
  revokeCurrentServerSession,
  type PendingSignOut,
  type PendingSignOutPrompt,
} from "@/lib/productSignOut";
import { useProductToast } from "@/lib/productToast";
import { applyProfileList, LOCAL_PROFILE_ID } from "@/lib/profileRegistry";
import { serverIdentity } from "@/lib/serverOrigin";
import { leaveOpenPages } from "@/lib/pageLeft";
import { endListKeysGivenHere, keptRemoteSignOutBack, markSignOutHere, SIGN_OUT_HERE_EVENT, takeRemoteSignOutRequest, takeSignOutHere } from "@/lib/remoteSignOut";
import { forgetServerAccount, openOtherAccount, serverAccountPath } from "@/lib/serverAccounts";
import { isServicePlace, openServicePlace, signInAddress } from "@/components/auth/commonSignIn";
import { signOutAsks } from "@/lib/signOutWayBack";
import { forgetReauthReturnPathForSignOut } from "@/lib/reauthReturnPath";
import { goBackToAccount, type SignOutFrom } from "@/lib/signOutFrom";
import { markSignedOutByHand } from "@/lib/signOutMarks";
import { markOwnServerSignedOut } from "@/lib/ownServerSignOut";
import { goOnSigningOut, stopSigningOut } from "@/lib/signOutTurns";
import { noteStillSignedIn, tellStillSignedIn } from "@/lib/stillSignedIn";
import { PAGES_PATH, replaceRoute } from "@/lib/router";
import { forgetCarriedLanguage } from "@/lib/firstRunLanguage";
import { logProductError } from "@/lib/safeErrorLog";
import type { Session } from "@/types";

// How long a sign-out that goes on to another page waits for the server to
// revoke the session first: leaving at once cut its request off, and the
// session stayed open on the server.
const LEAVE_AFTER_SERVER_MS = 5_000;

/** Whether the server's part of the sign-out ended the session there, in that time. */
function endedInTime(server: Promise<unknown>): Promise<boolean> {
  return Promise.race([
    server.then(() => true, () => false),
    new Promise<boolean>((resolve) => { window.setTimeout(() => resolve(false), LEAVE_AFTER_SERVER_MS); }),
  ]);
}

/** Goes on once the server's part of the sign-out settled, or after a while. */
function leaveOnceSettled(server: Promise<unknown> | undefined, go: () => void): void {
  void Promise.race([server?.catch(() => undefined), new Promise((resolve) => { window.setTimeout(resolve, LEAVE_AFTER_SERVER_MS); })]).then(go);
}

// Sign-out from the workspace menu, and every other way an account's sign-in
// ends here (another account's "로그아웃" or Settings' "제거", here or from
// another server's page, "모든 계정에서 로그아웃", a service's screen by the
// sign-out's own address, components/auth/SignOutPage.tsx): it asks before dropping
// unsynced changes or ending an account with no way back in without this
// window, revokes this server session, and reports a session the server kept
// open.
export function useProductSignOut<TResult>({
  flushPending,
  mutationOutbox,
  onSession,
  resetBootstrap,
  session,
}: {
  flushPending(): Promise<void>;
  mutationOutbox: NativePageMutationBrowser<TResult>;
  onSession(session: Session | null): void;
  resetBootstrap(): void;
  session: Session;
}) {
  const { t } = useTranslation("sidebar");
  const { notify, dismissMessage } = useProductToast();
  const [pending, setPending] = useState<PendingSignOut | null>(null);
  // What follows a sign-out that ends, such as going back to this device,
  // given the server's part of it.
  const afterSignOut = useRef<((server?: Promise<unknown>) => void) | null>(null);
  // The page whose request this sign-out answers, whose list key ends with it.
  const listKeyHolder = useRef("");
  // Every account here is signing out, one after another.
  const signingOutAll = useRef(false);
  // The place on this server a service's sign-out comes back to: its
  // sign-in's, or the account's signed in here beside the one that left.
  const comesBackTo = useRef<string | null>(null);
  // Where a sign-out asked from elsewhere goes when the person keeps the
  // account: the account it came from, or the asking server's page.
  const keptGoesBack = useRef<(() => void) | null>(null);
  const local = useRef({ onSession, resetBootstrap });
  local.current = { onSession, resetBootstrap };
  const currentSession = useRef(session);
  currentSession.current = session;
  // The files put in a page that go with this sign-out, read before any is taken off.
  const filesRead = useRef<Promise<unknown>>(Promise.resolve());
  const flow = useMemo(() => createProductSignOut({
    // What the account changed in the services here, unsent, goes with it too (accountDeviceCopies.ts).
    readPendingCount: async () => (await Promise.all([countChangesLeavingDevice(session, mutationOutbox), unsentInServices(session.user.id),
      unsentInTabs(session.user.id)])).reduce((all, some) => all + some, 0),
    // However the sign-in ends, an account with no way back in says so first (lib/signOutWayBack.ts).
    readWayBack: () => signOutAsks(session, session.user.email),
    async discardPending(told) {
      // Named before any of it goes: a store that doesn't answer lets go of it as it does (shared-web changesLetGo.ts).
      if (told) (letGoOfChanges(session.user.id), forgetKeptBefore(session.user.id));
      await filesRead.current;
      return mutationOutbox.discardAll();
    },
    // Push delivery is forgotten with the token that registered it — a
    // browser's subscription, and the address a phone's app gave the server
    // for this account; an app's notices switch stays the person's — the
    // pages open are left while it still answers (pageLeft.ts), the blocks that
    // wait for a file only this device has are told it isn't coming, and the list
    // keys it gave other servers' pages in this browser end with it. What
    // ends the sign-in on the server is kept first, the page leaving before
    // its revoke goes (productSignOut.ts revokeCurrentServerSession).
    beforeRevoke() {
      keepSignInEnding(session);
      const files = tellFilesNotComing(session);
      filesRead.current = files.read;
      return Promise.all([leaveDesktopPush(session), leaveOpenPages(session), files.told, endListKeysGivenHere(session, listKeyHolder.current)]);
    },
    revokeServerSession: () => revokeCurrentServerSession(api, session),
    async endLocalSession(server) {
      // Asked for, it keeps no place: the next sign-in opens the start page,
      // and the person's other tabs that held this sign-in learn it was asked for.
      forgetReauthReturnPathForSignOut();
      markSignedOutByHand(session);
      // Nor does the app's own window sign its owner back in by itself (ownServerSignOut.ts).
      markOwnServerSignedOut();
      await clearSessionIfCurrent(session);
      const replacement = loadSession();
      const nextAccount = replacement && replacement.user.id !== session.user.id ? replacement : null;
      if (!replacement || nextAccount) {
        forgetServerAccount(session.user.id);
        forgetAccountOnDevice(session.user.id);
      }
      // The last account here signed out: the server stays in the app's
      // menu and its settings' server accounts as one to sign in to again,
      // named by the server alone, with no account, workspaces or apps of
      // its own — not as the account that just left. A browser's list keeps
      // none of it either: the next person at it may be someone else.
      if (!replacement && serverIdentity() !== LOCAL_PROFILE_ID) {
        applyProfileList(serverIdentity(), { account: { name: "", email: "", avatar: "" }, workspaces: [], apps: [] });
      }
      const after = afterSignOut.current;
      afterSignOut.current = null;
      const place = comesBackTo.current;
      comesBackTo.current = null;
      if (!sameSessionSignIn(currentSession.current, session)) return;
      // Signed out from a service's screen, the account beside this one goes
      // on at that service, a page of its own (commonSignIn.ts), once this
      // sign-in ended on the server: left open there, the pages open and say
      // so with the way to try again, which would go with this page. A window
      // with tabs opens none: the sign-out closed the account's own tabs,
      // and the others' are where they were.
      if (nextAccount && place && isServicePlace(place) && !underTabs() && await endedInTime(server)) {
        openServicePlace(place, true);
        return;
      }
      // Another account signed in here goes on where it was — under a
      // window's tabs, at its start screen —, or signs out in its turn at the
      // pages' entrance, where the pages ask it (lib/pagesEntrance.ts).
      if (nextAccount) {
        if (signingOutAll.current) markSignOutHere("all");
        replaceRoute(signingOutAll.current ? PAGES_PATH : underTabs() ? "/" : serverAccountPath(nextAccount.user.id));
      }
      // The next person at the device meets its language, which the sign-in
      // page returns to as it opens (authGateStart.ts), not what someone
      // signed out was adding an account in.
      if (!replacement) forgetCarriedLanguage();
      local.current.onSession(replacement);
      if (nextAccount && !signingOutAll.current) after?.(server);
      if (replacement) return;
      local.current.resetBootstrap();
      replaceRoute(place ? signInAddress(place) : "/");
      if (signingOutAll.current) tellStillSignedIn();
      after?.(server);
    },
    onPending: setPending,
    onDiscardFailed(error) {
      logProductError("warn", "outbox.persistence", error, { causeStage: "outbox.signOutDiscard" });
    },
    onServerSessionOpen(retry) {
      const message = t("sidebar:remoteSignOutUnresolved");
      keepOpenSessionNotice(message, session.user.id);
      notify(message, "error", {
        label: t("sidebar:retryRemoteSignOut"),
        autoDismissMs: null,
        onClick: retry,
      });
    },
    onServerSessionClosed() {
      forgetOpenSessionNotice(session.user.id);
      dismissMessage(t("sidebar:remoteSignOutUnresolved"));
    },
  }), [dismissMessage, mutationOutbox, notify, session, t]);

  // A sign-in the server ends reads what this outbox keeps before the app
  // closes, and leaves the device as a sign-out does but what may still have
  // to be sent (App.tsx, accountDeviceCopies.ts endedSignInLeaves).
  useEffect(() => countOutboxOf(session.user.id, () => mutationOutbox.readHeldCount()), [mutationOutbox, session.user.id]);

  // Signing out asked from elsewhere (remoteSignOut.ts): another server's
  // page asking this one, which then goes back there, or this page's own
  // "모든 계정에서 로그아웃" once its other accounts are done. Each asks once.
  useEffect(() => {
    void takeRemoteSignOutRequest().then((request) => {
      if (!request) return;
      if (!request.real) {
        window.location.assign(request.back);
        return;
      }
      listKeyHolder.current = request.from;
      afterSignOut.current = (server) => leaveOnceSettled(server, () => window.location.assign(request.back));
      keptGoesBack.current = () => window.location.assign(keptRemoteSignOutBack(request));
      void flow.request();
    });
    const here = () => {
      const asked = takeSignOutHere();
      if (!asked) return;
      signingOutAll.current = asked.which === "all";
      const from = asked.which === "one" ? asked.from : "";
      keptGoesBack.current = from ? () => void openOtherAccount(from, "", "", false, "back") : null;
      void flow.request();
    };
    here();
    window.addEventListener(SIGN_OUT_HERE_EVENT, here);
    return () => window.removeEventListener(SIGN_OUT_HERE_EVENT, here);
  }, [flow]);

  const pendingSignOut: PendingSignOutPrompt | null = pending && {
    ...pending,
    onCancel() {
      // Keeping the changes means waiting for them: nudge the sync now. Asked
      // from elsewhere, the kept account then goes back where it was asked.
      const back = keptGoesBack.current;
      keptGoesBack.current = null;
      // Kept in the turn of "모든 계정에서 로그아웃", it ends that: this account and those after it stay, and it says so.
      if (signingOutAll.current) {
        signingOutAll.current = false;
        noteStillSignedIn({ stays: [session, ...otherSessions()].map(({ user }) => accountNamed(user)) });
        tellStillSignedIn();
      }
      afterSignOut.current = null;
      listKeyHolder.current = "";
      comesBackTo.current = null;
      setPending(null);
      const flushed = flushPending().catch(() => undefined);
      if (back) leaveOnceSettled(flushed, back);
    },
    onDiscard() {
      keptGoesBack.current = null;
      setPending(null);
      void flow.discardAndSignOut();
    },
  };
  return {
    pendingSignOut,
    requestSignOut(after?: () => void) {
      signingOutAll.current = false;
      afterSignOut.current = after ?? null;
      keptGoesBack.current = null;
      void flow.request();
    },
    /** Signs out for a page of another account's in the app, the next account's turn coming once this one is out (lib/signOutTurns.ts). */
    requestSignOutInTurn() {
      comesBackTo.current = null;
      afterSignOut.current = (server) => void endedInTime(server ?? Promise.resolve()).then(goOnSigningOut);
      keptGoesBack.current = () => void stopSigningOut();
      void flow.request(false);
    },
    /**
     * Signs out for the sign-out's own address, which then signs in again to
     * `place`; with `ask` it asks whether to at all. Keeping the account goes
     * back to where it was asked (`stays`, in the app's `tab`), or to the start; asked by a tab of
     * another account than the window's (`from`), the window is back in its own either way.
     */
    requestSignOutComingBackTo(place: string | null, ask: boolean, stays: string | null, tab: string, from: SignOutFrom | null) {
      comesBackTo.current = from ? null : place;
      if (from) afterSignOut.current = (server) => leaveOnceSettled(server, () => goBackToAccount(from));
      keptGoesBack.current = () => {
        if (!from && !tab) return replaceRoute(stays ?? "/");
        void (stays ? openInTab(stays, tab).catch(() => undefined) : Promise.resolve()).then(() => (from ? goBackToAccount(from) : replaceRoute("/")));
      };
      void flow.request(ask);
    },
  };
}
