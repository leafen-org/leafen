"use client";

// Boot-time unlock dialog for the local data lock (passphrase key custody).
// Shown only when this account's own mode on this device is "passphrase",
// its passphrase box is here, and this session has not unlocked yet: an
// account with no box of its own here — another account's lock, or one kept
// for the whole address by an earlier version — opens unasked with the
// device's key (localLock.ts). Skipping keeps the session network-only: the
// outbox and record cache stay disabled, so locked data is neither read nor
// written.

import { useEffect, useId, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";

import {
  askLocalLockAgain, localLockOnlineOnly, localLockPending, onLocalEncryptionModeChange, primeUnlockedGate, settleLockWithoutBox,
  skipLocalLock, unlockLocalData,
} from "@/lib/localLock";
import { useServerAwayHere } from "@/lib/serverAwayHere";
import { readHeldKey } from "@/lib/localLockHold";
import { restoreLocalSecretBoxSession } from "@/lib/localSecretBox";
import { useAttemptNotice } from "@/lib/useNoticeFor";
import { useOverlayLayer } from "@/lib/overlayLayer";
import { thisWindowKey } from "@/lib/thisWindowWords";

import styles from "./LocalLockGate.module.css";
import { fieldEnter } from "@/lib/fieldKeyBoundary";

export default function LocalLockGate({
  userId,
  onUnlocked,
  onSettled,
  onAskedAgain,
}: {
  userId: string;
  /** Unlocked as the tab opened: the product, which couldn't read its copies before, opens anew. */
  onUnlocked?: () => void;
  /** The lock is out of the way: unlocked, held from before, or skipped. */
  onSettled?: () => void;
  /** Asked again in a tab already open, the lock turned on in another tab of this device. */
  onAskedAgain?: () => void;
}) {
  const [pending, setPending] = useState(() => localLockPending(userId));
  // Asked as the tab opened, or again later; only the first opens the product anew.
  const [asksAgain, setAsksAgain] = useState(false);
  // A reload finds what this tab unlocked (localLockHold.ts), and an account
  // with no box here isn't asked at all: nothing is asked until that is known.
  const [looking, setLooking] = useState(pending);
  useEffect(() => {
    if (!pending) onSettled?.();
    // Each time it settles, with the callback of that time.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [pending]);
  // The lock turned on in another tab of this device leaves this one's
  // copies waiting for its passphrase: it asks here too, over the page as it
  // stands, and once answered they open with it — nothing this tab shows is
  // read again. Unasked, its pages stood on their placeholder and what it
  // took went nowhere, gone with a reload. Turned off there, a
  // question still open here goes. Looked at once the change in this tab
  // settled: the tab that turns it on holds it unlocked right after.
  const pendingNow = useRef(pending);
  pendingNow.current = pending;
  const askedAgain = useRef(onAskedAgain);
  askedAgain.current = onAskedAgain;
  useEffect(() => onLocalEncryptionModeChange(() => {
    queueMicrotask(() => {
      const now = localLockPending(userId);
      if (now === pendingNow.current) return;
      pendingNow.current = now;
      if (now) {
        setAsksAgain(true);
        setLooking(true);
        askedAgain.current?.();
      }
      setPending(now);
    });
  }), [userId]);
  const [passphrase, setPassphrase] = useState("");
  const [busy, setBusy] = useState(false);
  // A wrong passphrase is about the one typed, and goes once it changes; a
  // browser that can't unlock stays said.
  const [unsupported, setUnsupported] = useState(false);
  const [wrongPassphrase, setWrongPassphrase] = useAttemptNotice<boolean>(passphrase);
  const error = unsupported ? "unsupported" : wrongPassphrase ? "wrong-passphrase" : "";
  const { t } = useTranslation(["localLockGate", "common"]);
  // The server out of reach: asked, the lock says online only opens nothing
  // then; chosen, the tab says so where its pages would be, with the lock to
  // open again (2026-12-09: it showed "워크스페이스 없음" over an empty page,
  // and only a new tab asked again).
  const asking = pending && !looking;
  const away = useServerAwayHere(asking);
  const dialogRef = useRef<HTMLDivElement>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  const titleId = useId();
  const descriptionId = useId();

  // A modal layer with no Escape: the data stays locked until unlocked or
  // skipped; the page stays still and the focus goes back after. It stays
  // above windows opened after it, such as settings opened by its address.
  const { zIndex } = useOverlayLayer(pending && !looking, { kind: "dialog", ref: dialogRef, above: true, modalOwned: () => [dialogRef.current] });

  useEffect(() => {
    if (!pending || looking) return;

    const frame = window.requestAnimationFrame(() => inputRef.current?.focus());
    return () => {
      window.cancelAnimationFrame(frame);

    };
  }, [pending, looking]);

  useEffect(() => {
    if (!looking) return undefined;
    let live = true;
    // What this tab held is looked for as the gate opens; asked again, it
    // holds nothing of a lock turned on elsewhere.
    const held = asksAgain ? Promise.resolve(null) : readHeldKey(userId);
    void held.then(async (snapshot) => {
      if (!live) return;
      const box = restoreLocalSecretBoxSession(snapshot);
      // Not one turned off meanwhile in another tab.
      if (box && localLockPending(userId)) {
        primeUnlockedGate(userId, box);
        setPending(false);
        onUnlocked?.();
        setLooking(false);
        return;
      }
      const noLock = await settleLockWithoutBox(userId);
      if (!live) return;
      if (noLock) setPending(false);
      setLooking(false);
    });
    return () => { live = false; };
    // Each time the gate comes to ask.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [looking]);

  // Online only by its choice, what this device keeps isn't read here: with
  // the server away nothing shows, and the lock opens it again from here,
  // asking as the tab opens anew — the stores this tab opened without it
  // stay so until then (unlocked in place, the page stayed empty).
  function askAgain() {
    if (askLocalLockAgain(userId)) window.location.reload();
  }

  if (!pending && away && localLockOnlineOnly(userId)) {
    const card = (
      <div className={styles.awayCard} role="status" data-testid="local-lock-online-only">
        <strong className={styles.title}>{t("localLockGate:onlineOnlyAwayTitle")}</strong>
        <p className={styles.desc}>{t("localLockGate:onlineOnlyAway")}</p>
        <div className={styles.actions}>
          <button type="button" className={styles.primary} data-testid="local-lock-ask-again" onClick={askAgain}>
            {t("localLockGate:unlock")}
          </button>
        </div>
      </div>
    );
    return typeof document === "undefined" ? card : createPortal(card, document.body);
  }
  if (!pending || looking) return null;

  async function unlock() {
    if (!passphrase || busy) return;
    setBusy(true);
    setUnsupported(false);
    setWrongPassphrase(null);
    const result = await unlockLocalData(userId, passphrase);
    setBusy(false);
    // No lock left to open — turned off meanwhile — opens as unlocked does, with the device's key.
    if (result === "ok" || result === "no-lock") {
      setPending(false);
      setPassphrase("");
      if (!asksAgain && result === "ok") onUnlocked?.();
      setAsksAgain(false);
      return;
    }
    if (result === "wrong-passphrase") setWrongPassphrase(true);
    else setUnsupported(true);
  }

  function skip() {
    skipLocalLock(userId);
    setPending(false);
    setPassphrase("");
    setAsksAgain(false);
  }

  const dialog = (
    <div
      ref={dialogRef}
      className={styles.backdrop}
      style={{ zIndex }}
      data-testid="local-lock-gate"
      role="dialog"
      aria-modal="true"
      aria-labelledby={titleId}
      aria-describedby={descriptionId}
      tabIndex={-1}
    >
      <div className={styles.card}>
        <strong id={titleId} className={styles.title}>{t("localLockGate:title")}</strong>
        <p id={descriptionId} className={styles.desc}>{t("localLockGate:description")}</p>
        {away ? <p className={styles.desc} data-testid="local-lock-away-hint">{t("localLockGate:awayHint")}</p> : null}
        <input
          ref={inputRef}
          type="password"
          className={styles.input}
          data-testid="local-lock-passphrase"
          aria-label={t("localLockGate:passphrasePlaceholder")}
          placeholder={t("localLockGate:passphrasePlaceholder")}
          value={passphrase}
          onChange={(e) => setPassphrase(e.target.value)}
          onKeyDown={(e) => {
            if (fieldEnter(e)) void unlock();
          }}
        />
        {error ? (
          <p className={styles.error} data-testid="local-lock-error" role="alert">
            {error === "wrong-passphrase"
              ? t("localLockGate:wrongPassphrase")
              // "이 브라우저에서는" or, in Leafen's own app window, "이 앱에서는" (thisWindowWords.ts).
              : t(thisWindowKey("localLockGate:unsupportedBrowser", "localLockGate:unsupportedBrowserApp"))}
          </p>
        ) : null}
        {error === "wrong-passphrase" ? (
          <p className={styles.desc} data-testid="local-lock-continue-hint">
            {t("localLockGate:continueOnlineHint")}
          </p>
        ) : null}
        <div className={styles.actions}>
          <button
            type="button"
            className={styles.primary}
            data-testid="local-lock-unlock"
            disabled={busy || !passphrase}
            onClick={() => void unlock()}
          >
            {t("localLockGate:unlock")}
          </button>
          <button
            type="button"
            className={styles.secondary}
            data-testid="local-lock-skip"
            onClick={skip}
          >
            {t("localLockGate:continueOnline")}
          </button>
        </div>
      </div>
    </div>
  );

  return typeof document === "undefined" ? dialog : createPortal(dialog, document.body);
}
