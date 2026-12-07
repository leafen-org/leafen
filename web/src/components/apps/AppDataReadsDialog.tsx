import { useEffect, useId, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { request } from "@/apiTransport";
import { appPlatformOperations, type AppDataRead, type AppDataReads } from "@/appPlatformWire.generated";
import { activeDateLocale } from "@/lib/i18n";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import { settingsErrorMessage } from "@/lib/settingsErrors";
import type { Session } from "@/types";
import dialogStyles from "../admin/AdministratorApps.module.css";
import styles from "./AppDataReadsDialog.module.css";
import { displayDate } from "@/lib/displayDate";

/**
 * What this app read of the person's data in the last 30 days
 * (docs/app-platform.md 15): every read in the total, and each thing it read,
 * how often and when last, named where the person can still read it. The
 * things come a window at a time and go on with "더 보기". The counts are
 * grouped as the language writes a count ("모두 1,025번 읽음", countText).
 */
export function AppDataReadsDialog({ session, installId, name, onClose }: {
  session: Session;
  installId: string;
  name: string;
  onClose: () => void;
}) {
  const { t } = useTranslation("common");
  const titleId = useId();
  const overlayRef = useRef<HTMLDivElement>(null);
  const dialogRef = useRef<HTMLElement>(null);
  const closeRef = useRef<HTMLButtonElement>(null);
  const [reads, setReads] = useState<AppDataReads | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const { zIndex } = useOverlayLayer(true, {
    kind: "dialog", ref: dialogRef, modalOwned: () => [overlayRef.current], onEscape: onClose, initialFocus: closeRef,
  });

  // The things read from the cursor on.
  const readsPath = (cursor: string) => `${appPlatformOperations.dataReads.path.replace("{installId}", encodeURIComponent(installId))}${
    cursor ? `?${new URLSearchParams({ cursor })}` : ""}`;
  useEffect(() => {
    let live = true;
    request<AppDataReads>(readsPath(""), { method: appPlatformOperations.dataReads.method }, session).then(
      (read) => { if (live) setReads(read); },
      (failure) => { if (live) setError(settingsErrorMessage(failure, t("appHost.reads.failed"))); },
    );
    return () => { live = false; };
    // The path follows the install listed here.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [installId, session, t]);

  // The next window, after the things already listed. The total is the
  // newest answer's, counting reads made since the list opened; a thing
  // read again meanwhile keeps its place rather than showing twice.
  async function more() {
    if (!reads?.nextCursor) return;
    setBusy(true);
    setError("");
    try {
      const next = await request<AppDataReads>(readsPath(reads.nextCursor), { method: appPlatformOperations.dataReads.method }, session);
      setReads((current) => {
        if (!current) return next;
        const listed = new Set(current.items.map((item) => `${item.kind}/${item.targetId}`));
        return { ...next, items: [...current.items, ...next.items.filter((item) => !listed.has(`${item.kind}/${item.targetId}`))] };
      });
    } catch (failure) {
      setError(settingsErrorMessage(failure, t("appHost.reads.failed")));
    } finally {
      setBusy(false);
    }
  }

  // The last read's day in the reader's own time zone; a row kept before
  // reads kept their moment knows only its UTC day, said as that day.
  const day = (item: AppDataRead) => item.lastAt
    ? displayDate(item.lastAt)
    : new Date(item.lastDay).toLocaleDateString(activeDateLocale(), { timeZone: "UTC" });
  return createPortal(
    <div ref={overlayRef} className={dialogStyles.overlay} style={{ zIndex }} data-app-data-reads>
      <Backdrop className={dialogStyles.backdrop} onClick={onClose} />
      <section ref={dialogRef} className={dialogStyles.dialog} role="dialog" aria-modal="true" aria-labelledby={titleId}>
        <h2 id={titleId} className={dialogStyles.dialogTitle}>{t("appHost.reads.title", { name })}</h2>
        <p className={dialogStyles.note}>{t("appHost.reads.body")}</p>
        {reads ? (
          reads.items.length ? (
            <>
              <p className={dialogStyles.note} data-app-data-reads-total>{t("appHost.reads.total", { count: reads.total })}</p>
              <ul className={styles.list} data-app-data-reads-items>
                {reads.items.map((item) => (
                  <li key={`${item.kind}/${item.targetId}`} data-kind={item.kind}>
                    <span className={styles.what}>
                      <strong>{item.title || t(`appHost.reads.kind.${item.kind}`)}</strong>
                      {item.title ? <span>{t(`appHost.reads.kind.${item.kind}`)}</span> : null}
                    </span>
                    <span className={styles.when}>{t("appHost.reads.count", { count: item.reads, date: day(item) })}</span>
                  </li>
                ))}
              </ul>
              {reads.nextCursor ? (
                <button type="button" className={`${dialogStyles.secondary} ${dialogStyles.listMore}`} disabled={busy} data-app-data-reads-more
                  onClick={() => void more()}>{t("appHost.more")}</button>
              ) : null}
            </>
          ) : <p className={dialogStyles.note} data-app-data-reads-none>{t("appHost.reads.none")}</p>
        ) : null}
        {error ? <div className={dialogStyles.error} role="alert">{error}</div> : null}
        <div className={dialogStyles.dialogActions}>
          <button ref={closeRef} type="button" className={dialogStyles.secondary} onClick={onClose}>{t("actions.close")}</button>
        </div>
      </section>
    </div>,
    document.body,
  );
}
