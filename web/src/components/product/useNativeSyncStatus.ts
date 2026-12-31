import type { ProductStatusSink } from "@/lib/productStatus";
import { i18next } from "@/i18n";
import { useEffect, useMemo, useRef, useState } from "react";

import type { NativePageMutationBrowser } from "@/lib/nativePageMutationBrowser";
import { nativePageMutationFailure } from "@/lib/nativePageMutationFailure";
import { createNativePageMutationRecovery } from "@/lib/nativePageMutationRecovery";
import { isDeviceStoreLockWaitExceeded, isDeviceStoreOut } from "@/lib/deviceStoreLock";
import { retryWhenServerMayAnswer } from "@/lib/serverReach";
import { askServer, onServerAnswersAgain, onServerAway, serverAway, serverHealthOrSilence } from "@/lib/serverAnswers";
import { onServerWentOn } from "@/lib/dataEpoch";
import { sendKeptPageText } from "@/lib/keptPageTextSend";
import { holdWhileStoreKeeps } from "@/lib/pageSending";
import { sendKeptTemplateDrafts } from "@/lib/templateDraftSend";
import { onFileKeptElsewhere } from "@/lib/filesToSendStore";
import { takeUpKeptFiles } from "@/lib/keptFilesTakeUp";
import {
  createNativeSyncStatusService,
  NATIVE_SYNC_STATUS_BOUNDS,
} from "@/lib/nativeSyncStatusService";
import type { Session } from "@/types";

import { useCommittedResourceDisposal } from "./useCommittedResourceDisposal";

// Offline to the badge is the server not answering the app (serverAnswers.ts).
const serverConnectivity = {
  away: serverAway,
  subscribe(handlers: { onOnline(): void; onOffline(): void }) {
    const stopAway = onServerAway(handlers.onOffline);
    const stopAnswers = onServerAnswersAgain(() => handlers.onOnline());
    return () => {
      stopAway();
      stopAnswers();
    };
  },
};

// What sending the changes kept here last met: nothing, the connection lost,
// or this device's store failed, which loses no connection.
type SendingTrouble = "" | "connection" | "store";

// Another tab's turn drops what the server refused a round trip apart: read back once.
const REFUSALS_SETTLE_MS = 300;

export function useNativeSyncStatus<TResult>({
  blocked,
  mutationOutbox,
  onStatus,
  refresh,
  session,
}: {
  blocked: boolean;
  mutationOutbox: NativePageMutationBrowser<TResult>;
  onStatus: ProductStatusSink;
  refresh(activeSession?: Session): Promise<unknown>;
  session: Session;
}) {
  const [sendingTrouble, setSendingTrouble] = useState({
    sessionToken: session.token,
    userId: session.user.id,
    value: "" as SendingTrouble,
  });
  // How many of the entries kept here wait for no server: a newer app's, which this one can't read.
  const [unsendable, setUnsendable] = useState(0);
  const refreshRef = useRef(refresh);
  const statusRef = useRef(onStatus);
  const currentRef = useRef({
    mutationOutbox: mutationOutbox as NativePageMutationBrowser<TResult> | null,
    sessionToken: session.token,
    userId: session.user.id,
  });
  refreshRef.current = refresh;
  statusRef.current = onStatus;
  currentRef.current = {
    mutationOutbox,
    sessionToken: session.token,
    userId: session.user.id,
  };
  useEffect(() => {
    const context = { mutationOutbox, sessionToken: session.token, userId: session.user.id };
    currentRef.current = context;
    return () => {
      if (
        currentRef.current.mutationOutbox === context.mutationOutbox
        && currentRef.current.sessionToken === context.sessionToken
        && currentRef.current.userId === context.userId
      ) {
        currentRef.current = { mutationOutbox: null, sessionToken: "", userId: "" };
      }
    };
  }, [mutationOutbox, session.token, session.user.id]);

  const recovery = useMemo(() => {
    const context = {
      mutationOutbox,
      sessionToken: session.token,
      userId: session.user.id,
    };
    const isCurrent = () => (
      currentRef.current.mutationOutbox === context.mutationOutbox
      && currentRef.current.sessionToken === context.sessionToken
      && currentRef.current.userId === context.userId
    );
    // Each word on it, so a waiting turn's question to the server (onDeferred) heard after a later one says nothing.
    let said = 0;
    const publishTrouble = (value: SendingTrouble) => {
      said += 1;
      setSendingTrouble((current) => (current.value === value && current.sessionToken === context.sessionToken
        && current.userId === context.userId ? current : { sessionToken: context.sessionToken, userId: context.userId, value }));
    };
    const turns = createNativePageMutationRecovery({
      isOnline: () => !serverAway(),
      migrateLegacy: () => mutationOutbox.migrateLegacy(),
      async onCommitted() {
        if (!isCurrent()) return;
        await refreshRef.current(session);
        if (isCurrent()) publishTrouble("");
      },
      // Nothing waits here any more, whoever sent it: another tab may have
      // (2026-11-05: tabs that kept changes through a short outage said the
      // connection was lost for good once one of them had sent them). The
      // page text kept here goes after the block changes it was written with,
      // a page's only once none of them is kept (lib/keptPageTextSend.ts).
      onCaughtUp(unreadable) {
        if (!isCurrent()) return;
        publishTrouble("");
        // What is still kept then is what this app can't read.
        void (unreadable ? mutationOutbox.readPendingCount() : Promise.resolve(0)).then((left) => { if (isCurrent()) setUnsendable(left); }, () => undefined);
        sendKeptPageText(session);
        // A database template's changes kept here go too (templateDraftSend.ts).
        sendKeptTemplateDrafts(session);
      },
      // A change that waits for a server still answering — slow, or busy
      // making a big change — is no lost connection: the server is asked,
      // and only one that doesn't answer has the connection said lost, the
      // changes waiting for it; one that answers has it said not lost
      // (2026-12-08, the NAS condition: as the server took 10–15 s for each
      // 1,000-line part of a 60,000-line paste and of its Undo, the turns that
      // gave up waiting for one put "오프라인" up for 26–128 s, every request
      // answered). What waits goes as the server answers it
      // (nativeLaneLateAnswers.ts), and again once the pause after this turn
      // has passed.
      onDeferred() {
        if (!isCurrent()) return;
        const asked = said;
        void serverHealthOrSilence().then((health) => {
          if (!isCurrent() || asked !== said) return;
          if (health === "answers") {
            publishTrouble("");
            return turns.trigger();
          }
          publishTrouble("connection");
          statusRef.current(i18next.t("syncStatusBadge:status.offlineRetryPending"));
        });
      },
      onError(error, stage) {
        // Another tab holding this device's store is no failure here: it
        // sends what it keeps, and this turn is taken again.
        if (!isCurrent() || isDeviceStoreLockWaitExceeded(error)) return;
        // The store itself failed: what is changed here goes straight to the
        // server, and what the store may hold is tried again as after a lost
        // connection, which this isn't (SyncStatusBadge.tsx says the store's).
        if (isDeviceStoreOut(error)) return publishTrouble("store");
        publishTrouble("connection");
        const contextName = stage === "legacy"
          ? "pageMutation.legacy"
          : stage === "refresh"
            ? "pageMutation.refresh"
            : "pageMutation.replay";
        statusRef.current(nativePageMutationFailure(error, contextName));
      },
      replay: () => mutationOutbox.replay(),
    });
    return turns;
  }, [mutationOutbox, session]);
  useCommittedResourceDisposal(recovery);
  // A page change kept because the server couldn't be reached, though the
  // browser is online: try the outbox once, which shows the changes waiting.
  // One kept nowhere (no room on the device while another tab keeps its
  // store) is said so: it is on screen only, sent again until it lands. What
  // the server refused and another tab's turn dropped is read back, as after a turn here.
  useEffect(() => {
    let readingBack = 0;
    const stop = mutationOutbox.subscribeGraphLane((event) => {
      if (event.kind === "kept" && !serverAway()) recovery.trigger();
      if (event.kind === "rejected" && event.elsewhere) {
        window.clearTimeout(readingBack);
        readingBack = window.setTimeout(() => void refreshRef.current(session).catch(() => undefined), REFUSALS_SETTLE_MS);
      }
      if (event.kind === "unsaved") statusRef.current(i18next.t("syncStatusBadge:unsavedChanges"), "error");
    });
    return () => { stop(); window.clearTimeout(readingBack); };
  }, [mutationOutbox, recovery, session]);

  const service = useMemo(() => createNativeSyncStatusService({
    bounds: NATIVE_SYNC_STATUS_BOUNDS,
    connectivity: serverConnectivity,
    sources: [{
      flushAllPending: () => recovery.flush(),
      readPendingCount: () => mutationOutbox.readPendingCount(),
      // The badge's "다시 시도" goes at once, past the pause (retryPacing.ts); while a request last found the server
      // away nothing is sent, so it is asked first.
      retrySyncHealth: async () => {
        if (serverAway()) await askServer();
        await recovery.flush(true);
      },
      nextTryIn: () => recovery.dueIn(),
      subscribeChanges: (listener) => mutationOutbox.subscribeChanges(listener),
      subscribePending: (listener) => mutationOutbox.subscribePending(listener),
    }],
    userId: session.user.id,
  }), [mutationOutbox, recovery, session.user.id]);

  useEffect(() => {
    if (blocked) return;
    let current = true;
    void (async () => {
      try {
        await refreshRef.current(session);
      } catch (error) {
        if (current) statusRef.current(nativePageMutationFailure(error, "page.bootstrap"));
        return;
      }
      if (!current) return;
      await recovery.flush().catch(() => undefined);
    })();
    return () => { current = false; };
  }, [blocked, recovery, session]);

  const trouble = sendingTrouble.sessionToken === session.token
    && sendingTrouble.userId === session.user.id
    && sendingTrouble.value;
  const degraded = trouble === "connection";
  // What waits for the server goes once it may answer, without anyone asking,
  // and once it answers again what another tab kept goes too.
  useEffect(() => {
    if (!trouble) return;
    return retryWhenServerMayAnswer(() => recovery.trigger());
  }, [trouble, recovery]);
  useEffect(() => onServerAnswersAgain(() => recovery.trigger()), [recovery]);
  // A server that took over may lack page text the one before held (lib/answeredLately.ts).
  useEffect(() => onServerWentOn(session.user.id, () => sendKeptPageText(session)), [session]);
  // The files put in a page that this device keeps for the server show on their way in it, server or none, and go from
  // here once the tab they were put in is gone (lib/keptFilesTakeUp.ts).
  useEffect(() => {
    if (blocked) return undefined;
    const takeUp = () => { void takeUpKeptFiles(session); };
    takeUp();
    return onFileKeptElsewhere(takeUp);
  }, [blocked, session]);
  // While the store keeps a change, the Mac app keeps this page going though no window shows it (lib/pageSending.ts).
  useEffect(() => holdWhileStoreKeeps(mutationOutbox), [mutationOutbox]);
  return { bounds: NATIVE_SYNC_STATUS_BOUNDS, degraded, service, unsendable };
}
