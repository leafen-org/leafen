import { useEffect, useId, useLayoutEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { displayDateTime } from "@/lib/displayDate";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import { listed } from "@/lib/sentenceGap";
import { ownWords } from "@/lib/textDirection";
import type { Session } from "@/types";
import { ReadFailed } from "../ReadFailed";
import type { PlatformApp } from "./platformAppsApi";
import { readPlatformManaged, type PlatformManagedLine } from "./platformManagersApi";
import { platformRefusalText } from "./platformRefusals";
import styles from "./AdministratorApps.module.css";
import own from "./PlatformAppManagers.module.css";

/** What a line says was done; one of a newer server's this screen doesn't know says only who and when. */
function saying(line: PlatformManagedLine, t: (key: string, values?: Record<string, unknown>) => string): string {
  const did = line.did === "address" && line.dropped ? "addressDropped" : line.managers ? { stayed: "restoredStayed", backup: "restoredBackup", unknown: "restoredUnknown" }[line.managers] : line.did;
  return t(`apps.platform.managers.log.${did}`, { people: listed(line.people ?? []), version: line.version ?? "", app: line.app ?? "", defaultValue: "" });
}

/** Who managed an app, and what was done with it meanwhile: the same lines whoever manages it reads. */
export function PlatformAppManagedLog({ session, app, onClose }: { session: Session; app: Pick<PlatformApp, "id" | "name">; onClose(): void }) {
  const { t } = useTranslation(["serverConsole", "common"]);
  const titleId = useId();
  const overlayRef = useRef<HTMLDivElement>(null);
  const dialogRef = useRef<HTMLElement>(null);
  const closeRef = useRef<HTMLButtonElement>(null);
  const listRef = useRef<HTMLUListElement>(null);
  // Where the keyboard goes on once what a press read is drawn: a button that reads can't have it meanwhile.
  const goesOn = useRef<(() => void) | null>(null);
  const [lines, setLines] = useState<PlatformManagedLine[] | null>(null);
  const [next, setNext] = useState<number | undefined>();
  const [failed, setFailed] = useState("");
  const [turn, setTurn] = useState(0);
  const [reading, setReading] = useState(false);
  const { zIndex } = useOverlayLayer(true, { kind: "dialog", ref: dialogRef, modalOwned: () => [overlayRef.current], onEscape: onClose, initialFocus: closeRef });
  useEffect(() => {
    const controller = new AbortController();
    setFailed("");
    readPlatformManaged(session, app.id, undefined, controller.signal).then((read) => { setLines(read.lines); setNext(read.next); }, (failure: unknown) => {
      if (!controller.signal.aborted) setFailed(platformRefusalText(failure, t, t("apps.platform.managers.logFailed")));
    });
    return () => controller.abort();
  }, [app.id, session, t, turn]);
  useLayoutEffect(() => {
    if (reading) return;
    goesOn.current?.();
    goesOn.current = null;
  }, [reading]);
  async function more(pressed: HTMLButtonElement) {
    // The button goes with the last of them, and stands under what came before: the keyboard goes on from the first of these.
    const held = pressed === document.activeElement, had = lines?.length ?? 0;
    setReading(true);
    setFailed("");
    try {
      const read = await readPlatformManaged(session, app.id, next);
      setLines((current) => [...(current ?? []), ...read.lines]);
      setNext(read.next);
      if (held) goesOn.current = () => (listRef.current?.children.item(had) as HTMLElement | null)?.focus();
    } catch (failure) {
      if (held) goesOn.current = () => pressed.focus();
      setFailed(platformRefusalText(failure, t, t("apps.platform.managers.logFailed")));
    } finally {
      setReading(false);
    }
  }
  return createPortal(
    <div ref={overlayRef} className={styles.overlay} style={{ zIndex }} data-platform-app-managed-log>
      <Backdrop className={styles.backdrop} onClick={onClose} />
      <section ref={dialogRef} className={styles.dialog} role="dialog" aria-modal="true" aria-labelledby={titleId}>
        <h2 id={titleId} className={styles.dialogTitle}>{t("apps.platform.managers.logTitle", { name: app.name })}</h2>
        <p className={styles.note}>{t("apps.platform.managers.logLead")}</p>
        {lines?.length ? (
          <ul ref={listRef} className={own.log}>
            {lines.map((line) => (
              <li key={line.id} tabIndex={-1} data-platform-app-managed-line={line.did}>
                <span>{saying(line, t)}</span>
                <span className={own.when}><span {...ownWords()}>{line.by || t("apps.platform.managers.log.server")}</span>{" · "}{displayDateTime(line.at)}</span>
              </li>
            ))}
          </ul>
        ) : lines ? <p className={styles.note}>{t("apps.platform.managers.logNone")}</p> : null}
        {failed ? <ReadFailed message={failed} onRetry={() => setTurn((value) => value + 1)} /> : null}
        <div className={styles.dialogActions}>
          {next ? <button type="button" className={styles.cancel} disabled={reading} onClick={(event) => void more(event.currentTarget)}>{t("apps.platform.managers.logMore")}</button> : null}
          <button ref={closeRef} type="button" className={styles.primary} onClick={onClose}>{t("common:actions.close")}</button>
        </div>
      </section>
    </div>,
    document.body,
  );
}
