import { useEffect, useId, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { displayDateTime } from "@/lib/displayDate";
import { countText } from "@/lib/i18n";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import type { Session } from "@/types";
import { ReadFailed } from "../ReadFailed";
import { readPlatformCalls, type PlatformApp, type PlatformCalls } from "./platformAppsApi";
import { platformRefusalText } from "./platformRefusals";
import styles from "./AdministratorApps.module.css";
import own from "./PlatformAppRows.module.css";

/**
 * An app on the app platform's calls to the server's services, as the
 * platform keeps them, the latest first: when, as whom, what was asked and
 * how it was answered (a call whose answer never came shows none). "더 보기"
 * goes on to the first one kept, and where older ones were dropped it says so.
 */
export function PlatformAppCallsDialog({ session, app, onClose }: { session: Session; app: PlatformApp; onClose(): void }) {
  const { t } = useTranslation(["serverConsole", "common"]);
  const titleId = useId();
  const overlayRef = useRef<HTMLDivElement>(null);
  const dialogRef = useRef<HTMLElement>(null);
  const closeRef = useRef<HTMLButtonElement>(null);
  const [read, setRead] = useState<PlatformCalls | null>(null);
  const [error, setError] = useState("");
  const [turn, setTurn] = useState(0);
  // The next window on its way, and why it didn't come: the calls read stay.
  const [reading, setReading] = useState(false);
  const [moreFailed, setMoreFailed] = useState("");
  const { zIndex } = useOverlayLayer(true, {
    kind: "dialog", ref: dialogRef, modalOwned: () => [overlayRef.current], onEscape: onClose, initialFocus: closeRef,
  });
  useEffect(() => {
    const controller = new AbortController();
    setError("");
    readPlatformCalls(session, app.id, undefined, controller.signal).then(setRead, (failure: unknown) => {
      if (!controller.signal.aborted) setError(platformRefusalText(failure, t, t("apps.platform.callsFailed")));
    });
    return () => controller.abort();
  }, [app.id, session, t, turn]);

  async function more(before: number) {
    setReading(true);
    setMoreFailed("");
    try {
      const next = await readPlatformCalls(session, app.id, before);
      setRead((current) => current && { ...next, calls: [...current.calls, ...next.calls] });
    } catch (failure) {
      setMoreFailed(platformRefusalText(failure, t, t("apps.platform.callsFailed")));
    } finally {
      setReading(false);
    }
  }

  return createPortal(
    <div ref={overlayRef} className={styles.overlay} style={{ zIndex }} data-platform-app-calls>
      <Backdrop className={styles.backdrop} onClick={onClose} />
      <section ref={dialogRef} className={styles.dialog} role="dialog" aria-modal="true" aria-labelledby={titleId} aria-busy={read === null && !error || reading || undefined}>
        <h2 id={titleId} className={styles.dialogTitle}>{t("apps.platform.callsTitle", { name: app.name })}</h2>
        {error ? <ReadFailed message={error} onRetry={() => setTurn((value) => value + 1)} />
          : read && !read.calls.length ? <p className={styles.note}>{t("apps.platform.noCalls")}</p>
            : read ? (
              <div className={own.callsScroll}>
                <table className={own.calls}>
                  <thead>
                    <tr><th>{t("apps.platform.callAt")}</th><th>{t("apps.platform.callBy")}</th><th>{t("apps.platform.callWhat")}</th><th>{t("apps.platform.callAnswer")}</th></tr>
                  </thead>
                  <tbody>
                    {read.calls.map((call) => (
                      <tr key={call.id}>
                        <td>{displayDateTime(call.at)}</td>
                        <td>{call.byName ? t(call.userName ? "apps.platform.links.callBy" : "apps.platform.links.callByApp", { app: call.byName, name: call.userName }) : call.userName || "—"}</td>
                        <td>{`${call.method} ${call.path}`}</td>
                        <td>{call.status ? String(call.status) : "—"}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
                {moreFailed ? <p className={styles.error} role="alert">{moreFailed}</p> : null}
                {read.next ? (
                  <button type="button" className={`${styles.secondary} ${styles.listMore}`} disabled={reading} data-platform-app-calls-more
                    onClick={() => void more(read.next ?? 0)}>{t("apps.more")}</button>
                ) : read.calls.length >= read.keeps ? (
                  <p className={styles.note} data-platform-app-calls-kept>{t("apps.platform.callsKept", { number: countText(read.keeps) })}</p>
                ) : null}
              </div>
            ) : null}
        <div className={styles.dialogActions}>
          <button ref={closeRef} type="button" className={styles.secondary} onClick={onClose}>{t("common:actions.close")}</button>
        </div>
      </section>
    </div>,
    document.body,
  );
}
