import { X } from "@/icons/leafen";
"use client";

import { startTransition, useCallback, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";

import {
  admitSyncPendingCount,
  admitSyncStatusUserId,
  syncStatusFailureMessage,
  type SyncStatusBounds,
  type SyncStatusFailureStage,
  type SyncStatusService,
} from "@/lib/syncStatusView";

import { isDeviceStoreLockWaitExceeded } from "@/lib/deviceStoreLock";
import { askAboutRestoredServer, onRestoredQuestionShown, onServerRestored, restoredQuestionShown, serverWasRestored } from "@/lib/dataEpoch";
import styles from "./SyncStatusBadge.module.css";
import { troubleLastedAlready } from "@/lib/connectionQuiet";
import { serverAwayBeforeAnsweredMs } from "@/lib/serverAnswers";
import { showOfflinePill, useOfflineShownInPlace } from "@/lib/offlinePill";
import { toastPlacementTarget } from "@/lib/toastStackView";
import { useOfflineNoticeRoom } from "@/lib/offlineNoticeRoom";
import { usePhoneToolsRoom } from "@/lib/phoneToolsRoom";
import { useAddressNotLeafen } from "@/lib/addressNotLeafen";
import { dlpHeldNoticeWords, type DLPHeldPage } from "@/lib/dlpHeldText";
import { useToastMessageShown } from "@/lib/productToast";

// Connection trouble shows only once it has lasted this long; a blip that
// heals sooner shows nothing. Once shown it stays a moment, so it doesn't
// flicker. Changes are kept on this device meanwhile, so waiting loses
// nothing.
const WATCH_MS = 10_000;
const MIN_SHOWN_MS = 3_000;

/**
 * One calm notice for a lost connection, whether the browser is offline, the
 * server can't be reached, live editing dropped or sending kept failing. A
 * lost connection shows as "오프라인" in the top bar (offlinePill.ts),
 * where the toasts at the window's foot never cover it (2026-11-12: one over
 * a window covered this notice there); with no bar drawn, and for what only
 * Leafen says (a send failing with the connection up, a server restored,
 * moved or paused), it is a notice at the window's foot: the changes waiting
 * here, "다시 시도" and a close button. Closed, it stays away until the
 * connection comes back and is lost again. On a phone it stands over every
 * window and sheet, which keep its room at their foot (offlineNoticeRoom.ts).
 * A page whose text waits for a term the organization blocks says so in the
 * bar ("저장 안 됨"); with no bar drawn — a phone's — it says so here while
 * the page's own notice is closed, and pressed says that notice again.
 */
export default function SyncStatusBadge({
  bounds,
  degraded,
  held = null,
  realtimeLost,
  readOnly = false,
  serverRefuses = null,
  service,
  userId,
}: {
  bounds: SyncStatusBounds;
  degraded: boolean;
  /** The page's text waits here for a term the organization blocks: no lost connection, the bar says why. */
  held?: DLPHeldPage | null;
  realtimeLost: boolean;
  /** The page shown can only be read here: there is nothing of its to send. */
  readOnly?: boolean;
  /** The server answers but takes no changes, as the band above says: this is no lost connection. */
  serverRefuses?: "moved" | "paused" | "standby" | null;
  service: SyncStatusService;
  userId: string | null;
}) {
  const { t } = useTranslation(["syncStatusBadge", "common"]);
  const [offline, setOffline] = useState(() => service.initialOffline());
  const [pending, setPending] = useState(0);
  const [failure, setFailure] = useState("");
  const [shown, setShown] = useState(false);
  const [dismissed, setDismissed] = useState(false);
  const [retrying, setRetrying] = useState(false);
  const shownAt = useRef(0);
  // What it is drawn as, for the room kept for it at the screen's foot and for the toasts keeping clear of it.
  const [drawn, setDrawn] = useState<HTMLDivElement | null>(null);
  const place = useCallback((element: HTMLDivElement | null) => {
    toastPlacementTarget(element);
    setDrawn(element);
  }, []);
  useOfflineNoticeRoom(drawn);
  usePhoneToolsRoom(drawn);
  // A server whose data was replaced refuses this device's changes on
  // purpose (dataEpoch.ts): what stopped is said as that, not as a lost
  // connection (2026-10-16: both showed while the server was up), and the
  // notice put off can be brought back from here.
  const [restored, setRestored] = useState(() => serverWasRestored(userId));
  useEffect(() => userId ? onServerRestored(userId, () => setRestored(true)) : undefined, [userId]);
  // While the question about it is on screen the notice waits behind it.
  const [questionShown, setQuestionShown] = useState(restoredQuestionShown);
  useEffect(() => onRestoredQuestionShown(setQuestionShown), []);
  const connectionLost = offline || degraded || realtimeLost;
  // A server that was restored refuses this device's changes everywhere, not
  // only where a page's live connection is refused: the notice stays on home
  // and in settings too (2026-11-06: after "나중에" it went once off the page).
  const trouble = connectionLost || Boolean(failure) || restored;

  const reportFailure = useCallback((
    error: unknown,
    stage: SyncStatusFailureStage,
  ) => {
    // Another tab holding this device's store is no failure here: it sends
    // what it keeps, and this tab's changes go straight to the server.
    if (isDeviceStoreLockWaitExceeded(error)) return;
    setFailure(syncStatusFailureMessage(
      error,
      stage,
    ));
  }, [t]);

  // Only trouble seen counts: a tab in the background whose connection
  // dropped there and comes back on its own once it is in front again says
  // nothing. It waits its time once seen.
  const [visible, setVisible] = useState(() => typeof document === "undefined" || document.visibilityState !== "hidden");
  useEffect(() => {
    const update = () => setVisible(document.visibilityState !== "hidden");
    document.addEventListener("visibilitychange", update);
    return () => document.removeEventListener("visibilitychange", update);
  }, []);

  // When the trouble on now began, as seen here; 0 with none, or while hidden.
  const troubleBegan = useRef(0);
  useEffect(() => {
    if (trouble) {
      if (!visible) troubleBegan.current = 0;
      if (shown || !visible) return;
      const now = Date.now();
      if (!troubleBegan.current) troubleBegan.current = now - troubleLastedAlready(now);
      // A server this window has had no answer from, known not to answer
      // for a while — found so before it opened, or by the server accounts'
      // check — has had its quiet time already (serverAwayMemory.ts).
      if (offline) troubleBegan.current = Math.min(troubleBegan.current, now - serverAwayBeforeAnsweredMs(now));
      const timer = setTimeout(() => {
        shownAt.current = Date.now();
        setShown(true);
      }, Math.max(0, WATCH_MS - (now - troubleBegan.current)));
      return () => clearTimeout(timer);
    }
    troubleBegan.current = 0;
    setDismissed(false);
    if (!shown) return;
    // One put away stays away: it doesn't come back for its moment.
    if (dismissed) {
      setShown(false);
      return;
    }
    const timer = setTimeout(() => setShown(false), Math.max(0, shownAt.current + MIN_SHOWN_MS - Date.now()));
    return () => clearTimeout(timer);
  }, [dismissed, offline, shown, trouble, visible]);

  useEffect(() => service.subscribeConnectivity({
    onOnline: () => {
      setOffline(false);
      void service.flushAllPending()
        .then(() => setFailure(""))
        .catch((error: unknown) => reportFailure(error, "flush"));
    },
    onOffline: () => setOffline(true),
  }), [reportFailure, service]);

  useEffect(() => {
    if (!userId) {
      setPending(0);
      return;
    }
    let activeUserId: string;
    try {
      activeUserId = admitSyncStatusUserId(userId, bounds);
    } catch (error) {
      reportFailure(error, "pending.read");
      return;
    }
    let mounted = true;
    let dirty = true;
    let trailing = false;
    let inFlight: Promise<void> | null = null;
    const isVisible = () => {
      try {
        return service.isVisible();
      } catch (error) {
        reportFailure(error, "pending.read");
        return false;
      }
    };
    const reconcile = () => {
      if (!mounted) return;
      if (!isVisible()) {
        dirty = true;
        return;
      }
      if (inFlight) {
        trailing = true;
        return;
      }
      dirty = false;
      const current = service.readPendingCount(activeUserId)
        .then((count) => {
          if (!mounted) return;
          // Drawn after the frame that shows what was changed (below).
          startTransition(() => { setPending(admitSyncPendingCount(count, bounds)); setFailure(""); });
        })
        .catch((error: unknown) => {
          if (mounted) reportFailure(error, "pending.read");
        });
      inFlight = current;
      void current.finally(() => {
        if (inFlight !== current) return;
        inFlight = null;
        if (!mounted || (!trailing && !dirty)) return;
        trailing = false;
        reconcile();
      });
    };
    const requestReconcile = () => {
      if (!isVisible()) {
        dirty = true;
        return;
      }
      reconcile();
    };
    const unsubscribePending = service.subscribePending((
      changedUserId,
      pendingCount,
    ) => {
      if (!mounted || changedUserId !== activeUserId) return;
      try {
        const admittedPending = admitSyncPendingCount(pendingCount, bounds);
        if (!isVisible()) {
          dirty = true;
          return;
        }
        // A count told inside a press (a row made, a line typed) is drawn after
        // the frame that shows the press, not in it as the press's own: three
        // more drawings in a table's "+ 새 페이지".
        startTransition(() => setPending(admittedPending));
        requestReconcile();
      } catch (error) {
        reportFailure(error, "pending.read");
      }
    });
    const unsubscribeChanges = service.subscribeChanges(requestReconcile);
    const unsubscribeVisibility = service.subscribeVisibility(() => {
      if (isVisible()) requestReconcile();
      else dirty = true;
    });
    requestReconcile();
    return () => {
      mounted = false;
      unsubscribePending();
      unsubscribeChanges();
      unsubscribeVisibility();
    };
  }, [bounds, reportFailure, service, userId]);

  const retry = useCallback(() => {
    setFailure("");
    setRetrying(true);
    // Long enough to be seen: the notice reads the same when it fails.
    const shortest = new Promise((resolve) => { window.setTimeout(resolve, 800); });
    void Promise.all([service.retrySyncHealth().catch((error: unknown) => reportFailure(error, "retry")), shortest])
      .finally(() => setRetrying(false));
  }, [reportFailure, service]);

  // The band says what stopped; here only what that means for changes waiting.
  const refused = !offline && !restored ? serverRefuses : null;
  // A connection lost, not a refusal, a restored server or a failure with
  // the connection up: the bar's "오프라인" says it where a bar shows it, as
  // a phone's open drawer does with its cloud.
  const lostOnly = connectionLost && !(restored && !offline) && !refused;
  // The trouble over, what was shown stays its moment (MIN_SHOWN_MS) as it
  // was, where it was: the bar's "오프라인" was drawn for those last frames
  // as the notice at the window's foot, which flashed as the connection came
  // back (2026-11-19: up to 0.9 s, the bar's mark gone; and as a row's peek
  // opened, whose page's room ended a trouble that was only the room's).
  const [lostAsShown, setLostAsShown] = useState(false);
  useEffect(() => { if (trouble) setLostAsShown(lostOnly); }, [lostOnly, trouble]);
  const lostMark = trouble ? lostOnly : lostAsShown;
  const inBar = useOfflineShownInPlace();
  const pillShown = shown && !dismissed && lostMark;
  // Put away with ×, the connection is still known lost (offlineShown); its
  // mark staying its moment says nothing of it.
  const knownLost = shown && lostOnly;
  // An address that no longer reaches Leafen (a quick tunnel's, gone as Leafen started again at another)
  // never connects again: the changes go once the new address is entered in the band at the top. Every
  // place that says the connection is lost says so — the bar's "오프라인" and the sidebar's cloud too,
  // which a desktop page shows in place of this notice.
  const addressGone = useAddressNotLeafen();
  // A page whose text waits for a term the organization blocks says so in
  // the same place, at once, as long as nothing else is wrong: why it waits
  // and, pressed, its notice again — not "offline" (the hold once read as a
  // lost connection, promising to sync once back).
  const heldMark = held && !trouble ? held : null;
  useEffect(() => {
    showOfflinePill(pillShown ? { pending, readOnly, addressGone, retrying, retry }
      : heldMark ? { pending, readOnly, addressGone: false, held: { line: heldMark.line }, retrying: false, retry: heldMark.sayAgain } : null, knownLost);
  }, [addressGone, heldMark, knownLost, pending, pillShown, readOnly, retry, retrying]);
  useEffect(() => () => showOfflinePill(null), []);
  // With no bar to say it (a phone's has no "저장 안 됨"), the held page says
  // so here once its notice is closed: it stays until the term is out, with
  // no ×, as the bar's does (2026-12-09: on a phone the notice closed left
  // nothing saying the page wasn't saved until the next edit was held).
  const heldNoticeShown = useToastMessageShown(heldMark ? dlpHeldNoticeWords(heldMark.line) : "");

  if (heldMark && !inBar) {
    if (heldNoticeShown) return null;
    return (
      <div ref={place} className={styles.badge} data-testid="sync-status-badge" data-sync-status-held data-react-aria-top-layer="true" role="status">
        <span aria-hidden className={styles.dot} />
        <span className={styles.label} data-sync-status-label>{t("syncStatusBadge:heldNotice")}</span>
        <button type="button" className={styles.retry} onClick={heldMark.sayAgain}>{t("syncStatusBadge:heldShowNotice")}</button>
      </div>
    );
  }
  if (!shown || dismissed) return null;
  if (restored && !offline && questionShown) return null;
  if (lostMark && inBar) return null;
  if (refused && pending === 0) return null;
  // A failure to read or send what waits here, with the connection up, says
  // what failed; otherwise the notice is the one for a lost connection, which
  // promises to send changes only where this screen can make them (2026-10-26:
  // a guest who could only read was told changes would be sent).
  const text = restored && !offline ? t("syncStatusBadge:restoredPaused")
    : refused === "moved" ? t("syncStatusBadge:serverMovedPending", { count: pending })
    : refused === "paused" ? t("syncStatusBadge:serverPausedPending", { count: pending })
    : refused === "standby" ? t("syncStatusBadge:serverStandbyPending", { count: pending })
    : failure && !connectionLost ? failure
    : addressGone ? t(readOnly ? "syncStatusBadge:addressGoneReadOnly" : "syncStatusBadge:addressGone")
    : pending > 0
    ? t("syncStatusBadge:disconnectedPending", { count: pending })
    : t(readOnly ? "syncStatusBadge:disconnectedReadOnly" : "syncStatusBadge:disconnected");
  return (
    <div ref={place} className={styles.badge} data-testid="sync-status-badge" data-react-aria-top-layer="true" role="status">
      <span aria-hidden className={styles.dot} />
      <span className={styles.label} data-sync-status-label>{text}</span>
      {restored && !offline ? <button
        type="button"
        className={styles.retry}
        onClick={() => { if (userId) askAboutRestoredServer(userId); }}
      >
        {t("syncStatusBadge:restored.take")}
      </button> : refused === "moved" || refused === "standby" ? null : <button
        type="button"
        className={styles.retry}
        disabled={retrying}
        onClick={retry}
      >
        {t(retrying ? "syncStatusBadge:retrying" : "syncStatusBadge:retry")}
      </button>}
      <button
        type="button"
        className={styles.close}
        aria-label={t("syncStatusBadge:dismiss")}
        onClick={() => setDismissed(true)}
      >
        <X size="small" aria-hidden="true" />
      </button>
    </div>
  );
}
