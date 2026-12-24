import { useEffect, useId, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { ReadFailed } from "@/components/ReadFailed";
import { UploadProgressBar } from "@/components/import/UploadProgressBar";
import { formatFileSize } from "@/components/database/files";
import { triggerBrowserLinkDownload } from "@/lib/browserFileDownload";
import { displayDateTime } from "@/lib/displayDate";
import { countText } from "@/lib/i18n";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import { openOutsidePage } from "@/lib/outsidePage";
import { isPackagedClient } from "@/lib/packagedOrigins";
import { serverPath } from "@/lib/serverOrigin";
import { ownWords } from "@/lib/textDirection";
import type { Session } from "@/types";
import { platformRefusalText } from "./platformRefusals";
import { addressPlatformExport, beginPlatformExport, dropPlatformExport, readPlatformExport, type PlatformExport, type PlatformExportHolds,
  type PlatformExportLine, type PlatformUntaken } from "./platformExportApi";
import styles from "./AdministratorApps.module.css";
import own from "./PlatformAppExport.module.css";

/** How often a bundle is looked at while it is made, or a part of it is on its way to the reader's disk. */
const LOOK_EACH = 1000;

/**
 * "데이터 내보내기" of an app on the app platform, installed or removed with
 * its data kept: all it keeps in one bundle, made on the server with no help
 * of the app's, downloaded here a part at a time. It says what is in it before
 * it is made, and whether the server's disk has room; how far it is, which
 * goes on with the window closed; and, made, its parts to download until it
 * goes. Under it, when the app's data was exported before and by whom.
 */
export function PlatformAppExportDialog({ session, app, onClose }: { session: Session; app: { id: string; name: string }; onClose(): void }) {
  const { t } = useTranslation(["serverConsole", "common"]);
  const titleId = useId();
  const overlayRef = useRef<HTMLDivElement>(null);
  const dialogRef = useRef<HTMLElement>(null);
  const closeRef = useRef<HTMLButtonElement>(null);
  const [read, setRead] = useState<PlatformExport | null>(null);
  const [unread, setUnread] = useState("");
  const [failed, setFailed] = useState("");
  const [busy, setBusy] = useState<"" | "begin" | "drop" | number>("");
  const [turn, setTurn] = useState(0);
  // The parts whose download began here: once whole, the server says so.
  const [begun, setBegun] = useState<readonly number[]>([]);
  const { zIndex } = useOverlayLayer(true, {
    kind: "dialog", ref: dialogRef, modalOwned: () => [overlayRef.current], onEscape: onClose, initialFocus: closeRef,
  });
  const bundle = read?.takeout ?? null;
  const making = bundle?.state === "making";
  const watched = making || bundle?.state === "ready" && begun.some((part) => bundle.parts[part - 1]?.taken !== true);

  useEffect(() => {
    const controller = new AbortController();
    const wait = window.setTimeout(() => {
      readPlatformExport(session, app.id, controller.signal).then((next) => { setRead(next); setUnread(""); }, (failure: unknown) => {
        if (!controller.signal.aborted) setUnread(platformRefusalText(failure, t, t("apps.platform.export.readFailed")));
      }).finally(() => { if (!controller.signal.aborted && watched) setTurn((value) => value + 1); });
    }, watched ? LOOK_EACH : 0);
    return () => { window.clearTimeout(wait); controller.abort(); };
  }, [app.id, watched, session, t, turn]);

  // What was pressed may be gone with the state it was of: the keys go on from the window's close.
  const state = bundle?.state ?? "";
  useEffect(() => {
    if (dialogRef.current && !dialogRef.current.contains(document.activeElement)) closeRef.current?.focus({ preventScroll: true });
  }, [state, busy]);

  async function change(what: "begin" | "drop") {
    setBusy(what);
    setFailed("");
    setBegun([]);
    try {
      setRead(await (what === "begin" ? beginPlatformExport : dropPlatformExport)(session, app.id));
    } catch (failure) {
      setFailed(platformRefusalText(failure, t, t(what === "begin" ? "apps.platform.export.beginFailed" : "apps.platform.export.dropFailed")));
      setTurn((value) => value + 1);
    } finally {
      setBusy("");
    }
  }

  async function download(part: number) {
    setBusy(part);
    setFailed("");
    try {
      const { url } = await addressPlatformExport(session, app.id, part);
      // The app's window would hold gigabytes itself to save them; the browser takes the address, which asks no login, to the disk.
      if (isPackagedClient()) await openOutsidePage(serverPath(url));
      else await triggerBrowserLinkDownload(url, "");
      setBegun((parts) => [...parts, part]);
    } catch (failure) {
      setFailed(platformRefusalText(failure, t, t("apps.platform.export.downloadFailed")));
    } finally {
      setBusy("");
    }
  }

  const holds = (each: PlatformExportHolds) => [
    t("apps.platform.export.tables", { count: each.tables, number: countText(each.tables), rows: t("apps.platform.export.rows", { count: each.rows, number: countText(each.rows) }) }),
    t("apps.platform.export.people", { count: each.people, number: countText(each.people) }),
    ...(each.rooms ? [t("apps.platform.export.rooms", { count: each.rooms, number: countText(each.rooms) })] : []),
    ...(each.files ? [t("apps.platform.export.files", { count: each.files, number: countText(each.files) })] : []),
  ].join(" · ");
  const line = (each: PlatformExportLine) => (each.did === "fetched"
    ? t("apps.platform.export.lineFetched", { size: formatFileSize(each.bytes ?? 0) }) : t("apps.platform.export.lineMade", { holds: holds(each) }));
  const short = read?.room !== undefined && (read.needs ?? 0) > read.room;
  const begin = (label: string) => (
    <button type="button" className={styles.primary} disabled={Boolean(busy) || short} onClick={() => void change("begin")} data-platform-export-begin="">{label}</button>
  );
  return createPortal(
    <div ref={overlayRef} className={styles.overlay} style={{ zIndex }} data-platform-export={state || "none"}>
      <Backdrop className={styles.backdrop} onClick={onClose} />
      <section ref={dialogRef} className={styles.dialog} role="dialog" aria-modal="true" aria-labelledby={titleId} aria-busy={read === null && !unread || busy !== "" || undefined}>
        <h2 id={titleId} className={styles.dialogTitle}>{t("apps.platform.export.title", { name: app.name })}</h2>
        {bundle?.state === "ready" ? (
          <>
            <p className={own.said}>{t("apps.platform.export.ready", { date: displayDateTime(bundle.moment ?? "") })}<br />{holds(bundle)}</p>
            <ul className={own.parts}>
              {bundle.parts.map((part, at) => (
                <li key={at}>
                  <span>
                    {bundle.parts.length > 1 ? `${t("apps.platform.export.part", { part: at + 1, of: bundle.parts.length })} · ` : ""}{formatFileSize(part.bytes)}
                    {part.taken ? ` · ${t("apps.platform.export.downloaded")}` : ""}
                  </span>
                  <button type="button" className={part.taken ? styles.secondary : styles.primary} disabled={Boolean(busy)} data-platform-export-part={at + 1}
                    aria-label={bundle.parts.length > 1 ? t("apps.platform.export.downloadPart", { part: at + 1 }) : undefined}
                    onClick={() => void download(at + 1)}>{t("apps.platform.export.download")}</button>
                </li>
              ))}
            </ul>
            {bundle.parts.length > 1 ? <p className={styles.note}>{t("apps.platform.export.together")}</p> : null}
            {bundle.kept ? <p className={styles.note} data-platform-export-kept="">{t("apps.platform.export.kept", { count: bundle.kept, number: countText(bundle.kept) })}</p> : null}
            {bundle.missed ? <p className={styles.note} data-platform-export-missed="">{t("apps.platform.export.missed", { count: bundle.missed, number: countText(bundle.missed) })}</p> : null}
            {bundle.filesOff ? <p className={styles.note} data-platform-export-files-off="">{t("apps.platform.export.filesWereOff")}</p> : null}
            {read?.gone ? <p className={styles.note} data-platform-export-gone="">{t("apps.platform.export.gone")}</p> : null}
            <p className={styles.note}>{t("apps.platform.export.ends", { date: displayDateTime(bundle.ends ?? "") })}</p>
          </>
        ) : making ? (
          <div className={own.making}>
            <p className={own.said} role="status">{t(bundle.waits ? "apps.platform.export.waits" : "apps.platform.export.making")}</p>
            <UploadProgressBar className={own.progress} label={t("apps.platform.export.progress")} progress={{ phase: bundle.waits ? "preparing" : "uploading", percent: bundle.percent }} />
            <p className={styles.note}>{t("apps.platform.export.goesOn")}</p>
          </div>
        ) : read?.gone ? <p className={styles.note} data-platform-export-gone="">{t("apps.platform.export.goneAll")}</p> : read ? (
          <>
            {bundle?.state === "failed" && !(short && bundle.why === "disk_low") ? (
              <p className={styles.error} role="alert" data-platform-export-failed={bundle.why}>{t(bundle.why === "disk_low" ? "apps.platform.export.failedDisk" : "apps.platform.export.failed")}</p>
            ) : null}
            <p className={styles.note}>{t("apps.platform.export.intro")}</p>
            <ul className={own.holds}>
              <li>{t("apps.platform.export.holdsData")}</li>
              <li>{t("apps.platform.export.holdsPeople")}</li>
              {read.rooms ? <li>{t("apps.platform.export.holdsRooms")}</li> : null}
              {read.files ? <li>{t(read.filesOff ? "apps.platform.export.filesOff" : "apps.platform.export.holdsFiles")}</li> : null}
            </ul>
            <p className={styles.note}>{t("apps.platform.export.yours")}</p>
            {short ? <p className={styles.error} role="alert" data-platform-export-short="">{t("apps.platform.export.short", { needs: formatFileSize(read.needs ?? 0), room: formatFileSize(read.room ?? 0) })}</p> : null}
          </>
        ) : null}
        {unread ? <ReadFailed message={unread} onRetry={() => setTurn((value) => value + 1)} /> : null}
        {failed ? <p className={styles.error} role="alert">{failed}</p> : null}
        {read?.before.length ? (
          <details className={own.before}>
            <summary>{t("apps.platform.export.before")}</summary>
            <ul>
              {read.before.map((each, at) => (
                <li key={`${each.at}-${at}`}><span>{displayDateTime(each.at)} · <span {...ownWords()}>{each.by || t("apps.platform.export.someone")}</span></span><span>{line(each)}</span></li>
              ))}
            </ul>
          </details>
        ) : null}
        <div className={styles.dialogActions}>
          <button ref={closeRef} type="button" className={styles.secondary} onClick={onClose}>{t("common:actions.close")}</button>
          {making ? <button type="button" className={styles.secondary} disabled={Boolean(busy)} onClick={() => void change("drop")} data-platform-export-stop="">{t("apps.platform.export.stop")}</button>
            : bundle?.state === "ready" ? (
              <>
                <button type="button" className={styles.secondary} disabled={Boolean(busy)} onClick={() => void change("drop")} data-platform-export-drop="">{t("apps.platform.export.drop")}</button>
                {read?.gone ? null : <button type="button" className={styles.secondary} disabled={Boolean(busy) || short} onClick={() => void change("begin")} data-platform-export-begin="">{t("apps.platform.export.again")}</button>}
              </>
            ) : read && !read.gone ? begin(t(bundle?.state === "failed" ? "apps.platform.export.again" : "apps.platform.export.begin")) : null}
        </div>
      </section>
    </div>,
    document.body,
  );
}

/** Before an app's data is deleted for good: a way to export it first, over the question. */
export function PlatformExportFirst({ session, app, disabled }: { session: Session; app: { id: string; name: string }; disabled?: boolean }) {
  const { t } = useTranslation("serverConsole");
  const [open, setOpen] = useState(false);
  return (
    <>
      <button type="button" className={styles.inlineLink} disabled={disabled} onClick={() => setOpen(true)} data-platform-export-first="">{t("apps.platform.export.first")}</button>
      {open ? <PlatformAppExportDialog session={session} app={app} onClose={() => setOpen(false)} /> : null}
    </>
  );
}

/** Before an app's data is deleted for good: that a bundle of it wasn't downloaded yet, and until when it still can be. */
export function PlatformUntakenNote({ untaken }: { untaken?: PlatformUntaken }) {
  const { t } = useTranslation("serverConsole");
  if (!untaken) return null;
  return <span data-platform-untaken={untaken.yours ? "yours" : "others"}>{t(untaken.yours ? "apps.platform.export.untaken" : "apps.platform.export.untakenOthers", { date: displayDateTime(untaken.ends) })}{" "}</span>;
}
