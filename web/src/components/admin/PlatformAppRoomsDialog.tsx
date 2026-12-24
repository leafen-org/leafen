import { useEffect, useId, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { confirmAction } from "@/components/ConfirmActionDialog";
import { displayDateTime } from "@/lib/displayDate";
import { formatFileSize } from "@/components/database/files";
import { countText } from "@/lib/i18n";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import type { Session } from "@/types";
import { ReadFailed } from "../ReadFailed";
import type { PlatformApp } from "./platformAppsApi";
import { platformRefusalText } from "./platformRefusals";
import { readPlatformRooms, takePlatformRoomBack, type PlatformKeptRoom, type PlatformKeptRooms } from "./platformRoomsApi";
import styles from "./AdministratorApps.module.css";
import own from "./PlatformAppRows.module.css";

/**
 * The rooms an app keeps what people made in, for the server's
 * administrators: each by its name, size and times, never what is in it, with
 * the copies kept of the days it changed. A room is taken back to one of them
 * from here; what it has then is kept as a copy too.
 */
export function PlatformAppRoomsDialog({ session, app, onClose }: { session: Session; app: PlatformApp; onClose(): void }) {
  const { t } = useTranslation(["serverConsole", "common"]);
  const titleId = useId();
  const overlayRef = useRef<HTMLDivElement>(null);
  const dialogRef = useRef<HTMLElement>(null);
  const closeRef = useRef<HTMLButtonElement>(null);
  const [read, setRead] = useState<PlatformKeptRooms | null>(null);
  const [error, setError] = useState("");
  const [turn, setTurn] = useState(0);
  const [words, setWords] = useState("");
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState("");
  const { zIndex } = useOverlayLayer(true, {
    kind: "dialog", ref: dialogRef, modalOwned: () => [overlayRef.current], onEscape: () => { if (!busy) onClose(); }, initialFocus: closeRef,
  });
  useEffect(() => {
    const controller = new AbortController();
    const wait = window.setTimeout(() => {
      setError("");
      readPlatformRooms(session, app.id, words.trim(), controller.signal).then(setRead, (failure: unknown) => {
        if (!controller.signal.aborted) setError(platformRefusalText(failure, t, t("apps.platform.rooms.failed")));
      });
    }, words ? 200 : 0);
    return () => { window.clearTimeout(wait); controller.abort(); };
  }, [app.id, session, t, turn, words]);

  async function takeBack(room: PlatformKeptRoom, at: number) {
    const date = displayDateTime(at);
    if (!await confirmAction({ message: t("apps.platform.rooms.confirm", { room: room.room, date }), detail: t("apps.platform.rooms.confirmDetail"),
      confirmLabel: t("apps.platform.rooms.takeBack") })) return;
    setBusy(true);
    setFailed("");
    try {
      await takePlatformRoomBack(session, app.id, room.room, at);
    } catch (failure) {
      setFailed(platformRefusalText(failure, t, t("apps.platform.rooms.takeBackFailed")));
    } finally {
      setBusy(false);
      setTurn((value) => value + 1);
    }
  }

  return createPortal(
    <div ref={overlayRef} className={styles.overlay} style={{ zIndex }} data-platform-app-rooms>
      <Backdrop className={styles.backdrop} disabled={busy} onClick={onClose} />
      <section ref={dialogRef} className={styles.dialog} role="dialog" aria-modal="true" aria-labelledby={titleId} aria-busy={read === null && !error || busy || undefined}>
        <h2 id={titleId} className={styles.dialogTitle}>{t("apps.platform.rooms.dialogTitle", { name: app.name })}</h2>
        <p className={styles.note}>{t("apps.platform.rooms.body")}</p>
        {read && (read.more || words) ? (
          <input type="search" className={own.find} value={words} aria-label={t("apps.platform.rooms.find")} placeholder={t("apps.platform.rooms.find")}
            data-platform-app-rooms-find onChange={(event) => setWords(event.target.value)} />
        ) : null}
        {error ? <ReadFailed message={error} onRetry={() => setTurn((value) => value + 1)} />
          : read && !read.rooms.length ? <p className={styles.note}>{t(words ? "apps.platform.rooms.noneFound" : "apps.platform.rooms.none")}</p>
            : read ? (
              <div className={own.callsScroll}>
                {read.rooms.map((room) => (
                  <div key={room.room} className={own.room} data-platform-app-room={room.room}>
                    <strong>{room.room}</strong>
                    <span>{[formatFileSize(room.bytes), t("apps.platform.rooms.changed", { date: displayDateTime(room.changed) }), ...(room.open ? [t("apps.platform.rooms.open")] : [])].join(" · ")}</span>
                    {room.copies.length ? (
                      <ul aria-label={t("apps.platform.rooms.copies", { room: room.room })}>
                        {room.copies.map((copy) => (
                          <li key={copy.at} data-platform-app-room-copy={copy.at}>
                            <span>{t(copy.day ? "apps.platform.rooms.copyDay" : "apps.platform.rooms.copyBefore", { date: displayDateTime(copy.at) })} · {formatFileSize(copy.bytes)}</span>
                            <button type="button" className={styles.secondary} disabled={busy} data-platform-app-room-take-back
                              aria-label={t("apps.platform.rooms.takeBackLabel", { room: room.room, date: displayDateTime(copy.at) })}
                              onClick={() => void takeBack(room, copy.at)}>{t("apps.platform.rooms.takeBack")}</button>
                          </li>
                        ))}
                      </ul>
                    ) : <span>{t("apps.platform.rooms.noCopies")}</span>}
                  </div>
                ))}
                {read.more ? <p className={styles.note}>{t("apps.platform.rooms.shown", { count: read.shows, number: countText(read.shows) })}</p> : null}
              </div>
            ) : null}
        {failed ? <p className={styles.error} role="alert">{failed}</p> : null}
        <div className={styles.dialogActions}>
          <button ref={closeRef} type="button" className={styles.secondary} disabled={busy} onClick={onClose}>{t("common:actions.close")}</button>
        </div>
      </section>
    </div>,
    document.body,
  );
}
